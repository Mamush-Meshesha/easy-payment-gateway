package tests

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/google/uuid"

	"payment-gateway/payment-service/internal/domain"
	"payment-gateway/payment-service/internal/infrastructure/workers"
)

// KES 100000 at 0.95: fee 2930 + tax, FX margin ETB 5000 = KES 5263.15.
var xbCosts = map[string]int64{domain.LegCollection: 1000, domain.LegSettlement: 500, domain.LegPayout: 950}

func TestMargin_QuoteAndPaymentCarryCostAndTax(t *testing.T) {
	a := newXBApp(t, &mockProvider{status: "SUCCESS"}, true)
	a.merch.country, a.pricing.tax, a.pricing.costs = "ET", 435, xbCosts
	q, w := a.quote(t, xbQuote)
	if w.Code != http.StatusCreated || q.Fee != 3365 || q.Tax != 435 {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
	if a.pricing.last.TaxCountry != "ET" || a.pricing.last.CorridorID != "corridor-ke-et" {
		t.Errorf("price asked with %+v", a.pricing.last)
	}
	want := []domain.LegCost{
		{Leg: domain.LegCollection, Partner: "mpesa", Currency: "KES", Amount: 100000},
		{Leg: domain.LegSettlement, Currency: "KES", Amount: 96635},
		{Leg: domain.LegPayout, Partner: "telebirr", Currency: "ETB", Amount: 91803}, // 95000 × 96635 / 100000
	}
	for i := range want {
		if a.pricing.asked[i] != want[i] {
			t.Errorf("cost asked %+v, want %+v", a.pricing.asked[i], want[i])
		}
	}
	a.create(t, "with-quote", map[string]interface{}{"quoteId": q.QuoteID, "providerId": uuid.NewString()})
	a.create(t, "without", nil)
	var payments []domain.Payment
	a.db.Find(&payments)
	if len(payments) != 2 {
		t.Fatal(len(payments))
	}
	for _, p := range payments {
		// 2930 + 5263.15 - 1000 - 500 - 950/0.95 = 5693.15, rounded down; the tax is not ours
		if p.Status != domain.StateSucceeded || p.FeeAmount != 3365 || p.TaxAmount != 435 || p.TaxCountry != "ET" || p.Margin == nil || *p.Margin != 5693 || len(p.ExpectedCosts) != 3 {
			t.Errorf("%s fee %d tax %d %s margin %v costs %v", p.Status, p.FeeAmount, p.TaxAmount, p.TaxCountry, p.Margin, p.ExpectedCosts)
		}
	}
	if got := a.ledgr.crossBorder[0]; got.PlatformFee != 3365 || got.TaxAmount != 435 || got.TaxCountry != "ET" {
		t.Errorf("ledger %+v", got)
	}
}

func TestMargin_BelowCostIsRefusedUnlessAllowed(t *testing.T) {
	a := newXBApp(t, &mockProvider{status: "SUCCESS"}, true)
	a.pricing.costs = map[string]int64{domain.LegCollection: 9000, domain.LegSettlement: 0, domain.LegPayout: 0}
	if _, w := a.quote(t, xbQuote); w.Code != http.StatusUnprocessableEntity || errorCode(w) != "amount_too_small" {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
	a.create(t, "k1", nil)
	if p, _ := a.only(t); p.Status != domain.StateFailed || a.prov.lastProvID != uuid.Nil {
		t.Fatalf("status %s: the payer must not be asked for a payment that loses money", p.Status)
	}
	a.pricing.belowCost = true
	if _, w := a.quote(t, xbQuote); w.Code != http.StatusCreated {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
}

func TestMargin_UnknownCost(t *testing.T) {
	a := newXBApp(t, &mockProvider{status: "SUCCESS"}, true)
	a.pricing.costs = map[string]int64{domain.LegCollection: 1000}
	a.create(t, "k1", nil)
	if p, _ := a.only(t); p.Status != domain.StateSucceeded || p.Margin != nil || len(p.ExpectedCosts) != 1 {
		t.Fatalf("TEST: status %s margin %v", p.Status, p.Margin)
	}
	a.merch.env = "LIVE"
	if _, w := a.quote(t, xbQuote); w.Code != http.StatusUnprocessableEntity || errorCode(w) != "price_unavailable" {
		t.Fatalf("LIVE without a payout cost: %d %s", w.Code, w.Body.String())
	}
	a.pricing.costs = xbCosts
	if _, w := a.quote(t, xbQuote); w.Code != http.StatusCreated {
		t.Fatalf("LIVE: %d %s", w.Code, w.Body.String())
	}
}

// A leg carries the expected cost until its partner says what it charged.
func TestLegCost_ModelThenActual(t *testing.T) {
	a := newXBApp(t, &mockProvider{status: "SUCCESS"}, true)
	a.pricing.costs, a.pricing.shareBps = xbCosts, 2000
	a.create(t, "k1", nil)
	a.settle(t)
	p, legs := a.only(t)
	if l := legs[domain.LegCollection]; l.CostAmount != 1000 || l.CostCurrency != "KES" || l.CostSource != domain.CostModel {
		t.Errorf("collection %+v", l)
	}
	if l := legs[domain.LegSettlement]; l.CostAmount != 500 || l.CostCurrency != "KES" || l.CostSource != domain.CostModel {
		t.Errorf("settlement %+v", l)
	}
	x := newSettled(a, p.ID)
	if err := x.payout(t, 1, domain.LegPending); err != nil {
		t.Fatal(err)
	}
	if _, legs = a.only(t); legs[domain.LegPayout].CostAmount != 950 || legs[domain.LegPayout].CostSource != domain.CostModel {
		t.Errorf("payout started %+v", legs[domain.LegPayout])
	}

	ctx := context.Background()
	share := workers.NewRevenueWorker(x.repo.(domain.RevenueRepository), &a.pricing, a.ledgr)
	share.RunOnce(ctx)
	if len(a.ledgr.shared) != 0 {
		t.Fatal("shared before the merchant was paid")
	}
	if err := x.repo.RecordPayout(ctx, domain.PayoutUpdate{PaymentID: p.ID, Attempt: 1, Status: domain.LegCompleted, Fee: 77}); err != nil {
		t.Fatal(err)
	}
	p, legs = a.only(t)
	if l := legs[domain.LegPayout]; l.CostAmount != 77 || l.CostCurrency != "ETB" || l.CostSource != domain.CostActual {
		t.Errorf("payout done %+v", l)
	}
	all := make([]domain.PaymentLeg, 0, len(legs))
	for _, l := range legs {
		all = append(all, l)
	}
	if m, ok := domain.MeasureCorridorPayment(&p, all); !ok || m.CostBasis != domain.BasisModel || m.Margin == nil {
		t.Errorf("measured %+v", m)
	}

	a.ledgr.err = errors.New("ledger down")
	share.RunOnce(ctx)
	a.ledgr.err = nil
	for range 2 {
		share.RunOnce(ctx)
	}
	if len(a.ledgr.shared) != 1 || a.ledgr.shared[0] != (domain.PartnerShare{Party: "LICENSEE", Amount: 586}) { // 20% of 2930
		t.Errorf("shared %+v, want it once", a.ledgr.shared)
	}
}

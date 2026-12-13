package tests

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"payment-gateway/go-money"
	"payment-gateway/payment-service/internal/domain"
	"payment-gateway/payment-service/internal/infrastructure/workers"
	"payment-gateway/payment-service/internal/repository"

	"github.com/google/uuid"
)

// settle does what liquidity-service does once the money for the payments is there.
func (a *xbApp) settle(t *testing.T) {
	t.Helper()
	repo, ctx := repository.NewSettlementRepository(a.db), context.Background()
	var envs []string
	a.db.Model(&domain.Payment{}).Distinct().Pluck("environment", &envs)
	for _, env := range envs {
		due, err := repo.ListSettlementsDue(ctx, env, uuid.Nil, 100)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range due {
			if err := repo.CompleteSettlement(ctx, d.PaymentID, "telebirr", "pool-1"); err != nil {
				t.Fatal(err)
			}
		}
	}
}

func TestSettlement_FourLegsToPaidOut(t *testing.T) {
	a := newXBApp(t, &mockProvider{status: "SUCCESS"}, true)
	repo, ctx := repository.NewSettlementRepository(a.db), context.Background()
	a.create(t, "k1", nil)
	p, _ := a.only(t)
	waiting, err := repo.ListSettlementsDue(ctx, p.Environment, uuid.Nil, 10)
	want := domain.SettlementDue{PaymentID: p.ID, CorridorID: "corridor-ke-et", SourceCurrency: "KES", SourceAmount: p.Amount - p.FeeAmount, TargetCurrency: "ETB", TargetAmount: 95000}
	if err != nil || len(waiting) != 1 || waiting[0] != want {
		t.Fatalf("waiting for money %+v %v", waiting, err)
	}
	if due, _ := repo.ListPayoutsDue(ctx, p.Environment, uuid.Nil, 10); len(due) != 0 {
		t.Fatal("paid out before the money is there")
	}
	next := time.Date(2026, 12, 14, 5, 0, 0, 0, time.UTC)
	if err := repo.ExpectSettlement(ctx, p.ID, next); err != nil {
		t.Fatal(err)
	}
	a.settle(t)
	a.settle(t)
	if err := repo.ExpectSettlement(ctx, p.ID, next.Add(time.Hour)); err != nil {
		t.Fatalf("harmless once it is settled: %v", err)
	}
	if err := repo.CompleteSettlement(ctx, p.ID, "telebirr", "pool-1"); err != nil {
		t.Fatalf("repeating is harmless: %v", err)
	}
	p, legs := a.only(t)
	s := legs[domain.LegSettlement]
	if s.ExpectedAt == nil || !s.ExpectedAt.Equal(next) {
		t.Fatalf("next settlement %v", s.ExpectedAt)
	}
	if p.SettlementStatus != domain.SettlementSettled || s.Status != domain.LegCompleted || s.CompletedAt == nil || s.Amount != 95000 || s.Currency != "ETB" || s.ProviderCode != "telebirr" {
		t.Fatalf("payment %s, leg %+v", p.SettlementStatus, s)
	}

	due, err := repo.ListPayoutsDue(ctx, p.Environment, uuid.Nil, 10)
	if err != nil || len(due) != 1 || due[0] != (domain.PayoutDue{PaymentID: p.ID, MerchantID: p.MerchantID, Amount: 95000, Currency: "ETB", Attempt: 1, TimeoutMin: 60}) {
		t.Fatalf("due %+v %v", due, err)
	}
	if other, _ := repo.ListPayoutsDue(ctx, "LIVE", uuid.Nil, 10); len(other) != 0 {
		t.Fatal("another environment's payment is due")
	}
	if n, err := repo.UnpaidAmount(ctx, p.MerchantID, p.Environment, "ETB"); err != nil || n != 95000 {
		t.Fatalf("unpaid %d %v", n, err)
	}

	record := func(status string) error {
		return repo.RecordPayout(ctx, domain.PayoutUpdate{PaymentID: p.ID, Attempt: 1, Status: status, ProviderCode: "telebirr", ExternalRef: "r1", Fee: 50})
	}
	if err := record(domain.LegPending); err != nil {
		t.Fatal(err)
	}
	if due, _ := repo.ListPayoutsDue(ctx, p.Environment, uuid.Nil, 10); len(due) != 0 {
		t.Fatal("due again while its payout is under way")
	}
	for i := 0; i < 2; i++ { // repeated reports are harmless
		if err := record(domain.LegCompleted); err != nil {
			t.Fatal(err)
		}
	}
	if err := record(domain.LegFailed); !errors.Is(err, domain.ErrInvalidState) {
		t.Fatalf("a completed payout changed: %v", err)
	}
	p, legs = a.only(t)
	out := legs[domain.LegPayout]
	if p.SettlementStatus != domain.SettlementPaidOut || out.Status != domain.LegCompleted || out.CompletedAt == nil ||
		out.Amount != 95000 || out.CostAmount != 50 || out.CostCurrency != "ETB" || out.ProviderCode != "telebirr" {
		t.Fatalf("payment %s, leg %+v", p.SettlementStatus, out)
	}
	if n, _ := repo.UnpaidAmount(ctx, p.MerchantID, p.Environment, "ETB"); n != 0 {
		t.Fatalf("unpaid %d after the payout", n)
	}
	if o, err := repo.PayoutOutcomes(ctx, []uuid.UUID{p.ID}); err != nil || len(o) != 1 || o[0].SettlementStatus != domain.SettlementPaidOut || o[0].PaidAt == nil {
		t.Fatalf("outcome %+v %v", o, err)
	}
}

// Until the money is confirmed in the merchant's country there is no payout.
func TestSettlement_UnsettledPaymentIsNotPaidOut(t *testing.T) {
	a := newXBApp(t, &mockProvider{status: "SUCCESS"}, true)
	repo, ctx := repository.NewSettlementRepository(a.db), context.Background()
	a.ledgr.err = errors.New("ledger down") // collected, not completed
	a.create(t, "k1", nil)
	p, _ := a.only(t)
	a.db.Model(&domain.Payment{}).Where("id = ?", p.ID).UpdateColumn("environment", "LIVE")
	a.ledgr.err = nil
	if err := a.orch.RetryCompletion(ctx, p.ID); err != nil {
		t.Fatal(err)
	}
	p, legs := a.only(t)
	if p.SettlementStatus != domain.SettlementPending || legs[domain.LegSettlement].Status != domain.LegPending {
		t.Fatalf("payment %s, leg %+v", p.SettlementStatus, legs[domain.LegSettlement])
	}
	if due, _ := repo.ListPayoutsDue(ctx, "LIVE", uuid.Nil, 10); len(due) != 0 {
		t.Fatal("an unsettled payment is due")
	}
	if err := repo.RecordPayout(ctx, domain.PayoutUpdate{PaymentID: p.ID, Attempt: 1, Status: domain.LegPending}); !errors.Is(err, domain.ErrInvalidState) {
		t.Fatalf("got %v", err)
	}
	if n, _ := repo.UnpaidAmount(ctx, p.MerchantID, "LIVE", "ETB"); n != 95000 {
		t.Fatalf("unpaid %d: the credit must stay out of manual withdrawals", n)
	}
}

// xbReturn is a settled payment on a corridor with one retry, returned after two hours.
type xbReturn struct {
	*xbApp
	repo domain.SettlementRepository
	id   uuid.UUID
}

func newXBReturn(t *testing.T) *xbReturn {
	a := newXBApp(t, &mockProvider{status: "SUCCESS", externalRef: "col-1"}, true)
	a.create(t, "k1", nil)
	a.settle(t)
	p, _ := a.only(t)
	return newSettled(a, p.ID)
}

func newSettled(a *xbApp, id uuid.UUID) *xbReturn {
	return &xbReturn{xbApp: a, repo: repository.NewSettlementRepository(a.db), id: id}
}

func (x *xbReturn) payout(t *testing.T, attempt int32, status string) error {
	t.Helper()
	return x.repo.RecordPayout(context.Background(), domain.PayoutUpdate{PaymentID: x.id, Attempt: attempt, Status: status, ProviderCode: "telebirr", ExternalRef: "out-1"})
}

func (x *xbReturn) failPayout(t *testing.T, attempt int32) {
	t.Helper()
	for _, s := range []string{domain.LegPending, domain.LegFailed} {
		if err := x.payout(t, attempt, s); err != nil {
			t.Fatal(err)
		}
	}
}

// passTime makes the return due now.
func (x *xbReturn) passTime(t *testing.T) {
	t.Helper()
	x.db.Model(&domain.Payment{}).Where("id = ?", x.id).UpdateColumn("return_at", time.Now().Add(-time.Second))
}

func (x *xbReturn) run() { workers.NewReturnWorker(x.repo, x.orch).RunOnce(context.Background()) }

func (x *xbReturn) events(t *testing.T, eventType string) int {
	t.Helper()
	var n int64
	x.db.Model(&domain.OutboxEvent{}).Where("event_type = ?", eventType).Count(&n)
	return int(n)
}

func TestPayoutFailure_RetriesThenWaitsForANewDestination(t *testing.T) {
	x := newXBReturn(t)
	x.failPayout(t, 1)
	p, _ := x.only(t)
	if p.SettlementStatus != domain.SettlementFailed || p.RetryAt == nil || p.ReturnAt == nil ||
		p.RetryAt.Sub(time.Now()).Round(time.Minute) != time.Hour || p.ReturnAt.Sub(time.Now()).Round(time.Minute) != 2*time.Hour {
		t.Fatalf("after the first failure: %s retry %v return %v", p.SettlementStatus, p.RetryAt, p.ReturnAt)
	}
	returnAt := *p.ReturnAt
	due, _ := x.repo.ListPayoutsDue(context.Background(), p.Environment, uuid.Nil, 10)
	if len(due) != 1 || due[0].Attempt != 2 || due[0].RetryAt == nil {
		t.Fatalf("due %+v", due)
	}
	if err := x.payout(t, 3, domain.LegPending); !errors.Is(err, domain.ErrInvalidState) {
		t.Fatalf("skipped an attempt: %v", err)
	}
	if err := x.payout(t, 2, domain.LegPending); err != nil {
		t.Fatal(err)
	}
	if _, legs := x.only(t); legs[domain.LegPayout].CompletedAt != nil {
		t.Fatal("the new attempt kept the end of the failed one")
	}
	if err := x.payout(t, 2, domain.LegFailed); err != nil {
		t.Fatal(err)
	}
	p, _ = x.only(t)
	if p.RetryAt != nil || !p.ReturnAt.Equal(returnAt) { // no retries left; the return counts from the first failure
		t.Fatalf("after the last failure: retry %v return %v want %v", p.RetryAt, p.ReturnAt, returnAt)
	}
	// Until the return the merchant can still be paid, e.g. to a new destination.
	if due, _ = x.repo.ListPayoutsDue(context.Background(), p.Environment, uuid.Nil, 10); len(due) != 1 || due[0].Attempt != 3 || due[0].RetryAt != nil {
		t.Fatalf("due %+v", due)
	}
	if x.events(t, domain.EventPayoutFailed) != 2 {
		t.Fatal("the merchant is told about each failure")
	}
}

func TestReturn_PaysThePayerBackOnce(t *testing.T) {
	x := newXBReturn(t)
	x.failPayout(t, 1)
	x.run()
	if x.prov.refunds != 0 {
		t.Fatal("returned before its time")
	}
	x.passTime(t)
	x.prov.err = errors.New("timeout") // sent, no answer
	x.run()
	p, legs := x.only(t)
	if p.SettlementStatus != domain.SettlementReturnPending || legs[domain.LegReturn].Status != domain.LegPending {
		t.Fatalf("%s %+v", p.SettlementStatus, legs[domain.LegReturn])
	}
	if err := x.payout(t, 2, domain.LegPending); !errors.Is(err, domain.ErrInvalidState) {
		t.Fatalf("a payout started during the return: %v", err)
	}
	x.prov.err, x.prov.queryStatus = nil, "UNKNOWN"
	x.run()
	x.prov.queryStatus = "SUCCESS"
	x.run()
	x.run()
	p, legs = x.only(t)
	r := legs[domain.LegReturn]
	if p.SettlementStatus != domain.SettlementReturned || p.RefundedAmount != p.Amount || r.Status != domain.LegCompleted || r.Amount != 100000 || r.Currency != "KES" {
		t.Fatalf("%s refunded %d %+v", p.SettlementStatus, p.RefundedAmount, r)
	}
	if x.prov.refunds != 1 || x.prov.lastOrigRef != "col-1" || x.events(t, domain.EventReturned) != 1 {
		t.Fatalf("%d refunds of %q", x.prov.refunds, x.prov.lastOrigRef)
	}
	if n, _ := x.repo.UnpaidAmount(context.Background(), p.MerchantID, p.Environment, "ETB"); n != 0 {
		t.Fatalf("still owed to the merchant: %d", n)
	}
}

// Nothing is sent to the payer before the merchant's credit is taken back.
func TestReturn_WaitsForTheLedger(t *testing.T) {
	x := newXBReturn(t)
	x.failPayout(t, 1)
	x.passTime(t)
	x.ledgr.err = errors.New("ledger down")
	x.run()
	if p, _ := x.only(t); x.prov.refunds != 0 || p.SettlementStatus != domain.SettlementReturnPending {
		t.Fatalf("%d refunds, %s", x.prov.refunds, p.SettlementStatus)
	}
	x.ledgr.err = nil
	x.run()
	if p, _ := x.only(t); x.prov.refunds != 1 || p.SettlementStatus != domain.SettlementReturned {
		t.Fatalf("%d refunds, %s", x.prov.refunds, p.SettlementStatus)
	}
}

func TestReturn_RefusedRefundIsRetriedThenLeftToAPerson(t *testing.T) {
	x := newXBReturn(t)
	x.failPayout(t, 1)
	x.prov.status = "FAILED"
	for i := 1; i <= 2; i++ {
		x.passTime(t)
		x.run()
		x.run() // not again before its time
		if x.prov.refunds != i {
			t.Fatalf("%d refunds after round %d", x.prov.refunds, i)
		}
	}
	if p, legs := x.only(t); p.SettlementStatus != domain.SettlementReturnFailed || p.RefundedAmount != 0 || legs[domain.LegReturn].Status != domain.LegFailed {
		t.Fatalf("%s %+v", p.SettlementStatus, legs[domain.LegReturn])
	}

	// A person asks the provider once more; refused again, it waits for a person again.
	if _, err := x.orch.ResolveReturn(context.Background(), x.id, "LIVE-other", ""); err == nil {
		t.Error("another environment must not be reached")
	}
	p, _ := x.only(t)
	if _, err := x.orch.ResolveReturn(context.Background(), x.id, p.Environment, ""); err != nil {
		t.Fatal(err)
	}
	x.run()
	if p, _ := x.only(t); x.prov.refunds != 3 || p.SettlementStatus != domain.SettlementReturnFailed {
		t.Fatalf("%d refunds, %s", x.prov.refunds, p.SettlementStatus)
	}
	// Paid back at a bank: closed with its reference, once.
	if _, err := x.orch.ResolveReturn(context.Background(), x.id, p.Environment, "BANK-77"); err != nil {
		t.Fatal(err)
	}
	p, legs := x.only(t)
	if r := legs[domain.LegReturn]; p.SettlementStatus != domain.SettlementReturned || p.RefundedAmount != p.Amount || r.Status != domain.LegCompleted || r.ExternalRef != "BANK-77" || r.ProviderCode != "BANK" {
		t.Fatalf("%s %+v", p.SettlementStatus, r)
	}
	if _, err := x.orch.ResolveReturn(context.Background(), x.id, p.Environment, "BANK-78"); !errors.Is(err, domain.ErrInvalidState) || x.prov.refunds != 3 || x.events(t, domain.EventReturned) != 1 {
		t.Errorf("%v", err)
	}
}

// Each step of a cross-border payment is one webhook event.
func TestSettlementEvents(t *testing.T) {
	x := newXBReturn(t)
	for _, s := range []string{domain.LegPending, domain.LegCompleted, domain.LegCompleted} {
		if err := x.payout(t, 1, s); err != nil {
			t.Fatal(err)
		}
	}
	p, _ := x.only(t)
	for event, status := range map[string]string{
		domain.EventCollected: domain.SettlementPending, domain.EventFXBooked: domain.SettlementPending,
		domain.EventSettled: domain.SettlementSettled, domain.EventPaidOut: domain.SettlementPaidOut,
	} {
		var evs []domain.OutboxEvent
		x.db.Where("event_type = ?", event).Find(&evs)
		if len(evs) != 1 {
			t.Fatalf("%d %s events", len(evs), event)
		}
		var b map[string]interface{}
		json.Unmarshal([]byte(evs[0].Payload), &b)
		if b["eventType"] != event || b["settlementStatus"] != status || b["status"] != "SUCCEEDED" || b["paymentId"] != p.ID.String() ||
			b["environment"] != p.Environment || b["merchantAmount"] != float64(money.AfterFee(95000, 100000, p.FeeAmount)) {
			t.Errorf("%s: %v", event, b)
		}
	}
}

func TestQuoteExpired_AnnouncedOnceWhenUnused(t *testing.T) {
	a := newXBApp(t, &mockProvider{status: "SUCCESS"}, true)
	unused, _ := a.quote(t, xbQuote)
	used, _ := a.quote(t, xbQuote)
	old, _ := a.quote(t, xbQuote)
	a.create(t, "k1", map[string]interface{}{"quoteId": used.QuoteID, "providerId": uuid.NewString()})
	w := workers.NewQuoteExpiryWorker(repository.NewQuoteRepository(a.db))
	count := func() (n int64, last domain.OutboxEvent) {
		w.RunOnce(context.Background())
		a.db.Model(&domain.OutboxEvent{}).Where("event_type = ?", domain.EventQuoteExpired).Count(&n)
		a.db.Where("event_type = ?", domain.EventQuoteExpired).Take(&last)
		return
	}
	if n, _ := count(); n != 0 {
		t.Fatal("announced before it expired")
	}
	a.db.Model(&domain.Quote{}).Where("1 = 1").Update("expires_at", time.Now().Add(-time.Minute))
	a.db.Model(&domain.Quote{}).Where("id = ?", old.QuoteID).Update("expires_at", time.Now().Add(-48*time.Hour))
	count()
	n, e := count()
	if n != 1 || e.AggregateID != unused.QuoteID.String() {
		t.Fatalf("%d events, last about %s", n, e.AggregateID)
	}
}

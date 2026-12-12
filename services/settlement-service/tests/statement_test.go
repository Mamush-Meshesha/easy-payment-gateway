package tests

import (
	"context"
	"errors"
	"testing"
	"time"

	"payment-gateway/settlement-service/internal/domain"
	"payment-gateway/settlement-service/internal/service"

	"github.com/google/uuid"
)

var ledgerFigures = domain.LedgerStatement{Opening: 9680, Closing: 11305, PaymentsNet: 4825, PaymentsCount: 1, Fees: 175,
	Refunds: 1000, Reserved: 5000, Released: 3000, PaidOut: 2000, Other: -200}

// The calculation is the ledger's figures, nothing estimated, and it adds up.
func TestCalculateSettlement_FromLedger(t *testing.T) {
	ledger := &mockLedger{statement: ledgerFigures}
	svc := service.NewSettlementService(&mockPayoutRepo{}, ledger, &mockMerchant{}, &mockProvider{}, "LIVE")
	end := time.Now()
	c, err := svc.CalculateSettlement(context.Background(), uuid.New(), "etb", end.Add(-24*time.Hour), end)
	if err != nil {
		t.Fatal(err)
	}
	if c.Currency != "ETB" || c.Environment != "LIVE" || c.PaymentsNet != 4825 || c.Fees != 175 || c.GrossPayments != 5000 ||
		c.Refunds != 1000 || c.Reserved != 5000 || c.Released != 3000 || c.Other != -200 || c.PaidOut != 2000 ||
		c.OpeningBalance != 9680 || c.ClosingBalance != 11305 || c.AvailableToPay != 11305 {
		t.Fatalf("calculation %+v", c)
	}
	if c.OpeningBalance+c.PaymentsNet-c.Refunds-c.Reserved+c.Released+c.Other != c.ClosingBalance {
		t.Fatal("calculation does not add up")
	}
	if len(ledger.envs) != 1 || ledger.envs[0] != "LIVE" {
		t.Fatalf("ledger asked for %v, want LIVE", ledger.envs)
	}
	if _, err := svc.CalculateSettlement(context.Background(), uuid.New(), "ETB", end, end); !errors.Is(err, service.ErrInvalidPeriod) {
		t.Fatalf("empty period: err = %v", err)
	}
}

// VAT comes from the table for the merchant's country in force at period end;
// fees are VAT-inclusive.
func TestGenerateStatement_VATFromTable(t *testing.T) {
	day := func(s string) time.Time { d, _ := time.Parse("2006-01-02", s); return d }
	repo := &mockPayoutRepo{taxRates: []domain.TaxRate{
		{Country: "ET", EffectiveFrom: day("2020-01-01"), RateBps: 1500},
		{Country: "ET", EffectiveFrom: day("2030-01-01"), RateBps: 1800}, // not yet in force
		{Country: "KE", EffectiveFrom: day("2020-01-01"), RateBps: 1600},
	}}
	figures := ledgerFigures
	figures.Fees = 1150 // VAT-inclusive at 15%: 1150 × 1500 / 11500 = 150
	svc := service.NewSettlementService(repo, &mockLedger{statement: figures}, &mockMerchant{country: "ET"}, &mockProvider{}, "LIVE")

	end := day("2026-12-01")
	st, err := svc.GenerateStatement(context.Background(), uuid.New(), "ETB", end.AddDate(0, -1, 0), end)
	if err != nil {
		t.Fatal(err)
	}
	if st.Country != "ET" || st.VATRateBps != 1500 || st.VATInFees != 150 || st.FeesExVAT != 1000 || st.Fees != 1150 {
		t.Fatalf("statement %+v", st)
	}
	if st.ClosingBalance != 11305 || st.StatementID == "" {
		t.Fatalf("statement %+v", st)
	}
}

func TestGenerateStatement_RefusesWithoutTaxRateOrCountry(t *testing.T) {
	end := time.Now()
	noRate := service.NewSettlementService(&mockPayoutRepo{}, &mockLedger{}, &mockMerchant{country: "NG"}, &mockProvider{}, "LIVE")
	if _, err := noRate.GenerateStatement(context.Background(), uuid.New(), "NGN", end.Add(-time.Hour), end); !errors.Is(err, domain.ErrNoTaxRate) {
		t.Fatalf("no tax row: err = %v, want ErrNoTaxRate", err)
	}
	noCountry := service.NewSettlementService(&mockPayoutRepo{}, &mockLedger{}, &mockMerchant{}, &mockProvider{}, "LIVE")
	if _, err := noCountry.GenerateStatement(context.Background(), uuid.New(), "ETB", end.Add(-time.Hour), end); !errors.Is(err, domain.ErrNoMerchantCountry) {
		t.Fatalf("no country: err = %v, want ErrNoMerchantCountry", err)
	}
}

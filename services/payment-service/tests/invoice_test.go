package tests

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"payment-gateway/payment-service/internal/domain"
	"payment-gateway/payment-service/internal/infrastructure/workers"
	"payment-gateway/payment-service/internal/repository"
)

func TestInvoice_OnePerMerchantAndMonth(t *testing.T) {
	a := newXBApp(t, &mockProvider{}, false)
	if err := a.db.AutoMigrate(&domain.Invoice{}); err != nil {
		t.Fatal(err)
	}
	a.merch.country = "ET"
	at := func(month time.Month, day int) time.Time { return time.Date(2026, month, day, 12, 0, 0, 0, time.UTC) }
	one, other := uuid.New(), uuid.New()
	paid := func(merchant uuid.UUID, env, currency string, fee, tax int64, succeeded time.Time) uuid.UUID {
		t.Helper()
		p := domain.Payment{ID: uuid.Must(uuid.NewV7()), MerchantID: merchant, Environment: env, Currency: currency, Amount: 10000,
			FeeAmount: fee + tax, TaxAmount: tax, Status: domain.StateSucceeded}
		if tax > 0 {
			p.TaxCountry = "ET"
		}
		h := domain.PaymentStateHistory{ID: uuid.New(), PaymentID: p.ID, ToStatus: domain.StateSucceeded, CreatedAt: succeeded}
		if err := a.db.Create(&p).Error; err != nil {
			t.Fatal(err)
		}
		if err := a.db.Create(&h).Error; err != nil {
			t.Fatal(err)
		}
		return p.ID
	}
	october := paid(one, "LIVE", "ETB", 300, 45, at(time.October, 31))
	paid(one, "LIVE", "ETB", 300, 45, at(time.November, 1))
	paid(one, "LIVE", "ETB", 100, 15, at(time.November, 30))
	paid(one, "LIVE", "KES", 70, 0, at(time.November, 2))
	paid(one, "TEST", "ETB", 1, 0, at(time.November, 2))
	paid(other, "LIVE", "ETB", 50, 7, at(time.November, 2))
	paid(one, "LIVE", "ETB", 999, 0, at(time.December, 1)) // the month is not over
	// Returned in November, so its fee was given back then.
	if err := a.db.Create(&domain.PaymentLeg{ID: uuid.New(), PaymentID: october, Leg: domain.LegReturn, Status: domain.LegPending, StartedAt: at(time.November, 9)}).Error; err != nil {
		t.Fatal(err)
	}

	repo, ctx := repository.NewInvoiceRepository(a.db), context.Background()
	seller := domain.InvoiceParty{Name: "EasyPay Ltd", TaxID: "ET-1"}
	run := func(s domain.InvoiceParty) {
		workers.NewInvoiceWorker(repo, a.merch, s).RunOnce(ctx, at(time.December, 12))
	}
	list := func(m uuid.UUID, env string) []domain.Invoice {
		t.Helper()
		out, err := repo.ListInvoices(ctx, m, env, 10)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}

	run(domain.InvoiceParty{}) // the seller is not configured
	if len(list(one, "LIVE")) != 0 || len(list(one, "TEST")) != 1 {
		t.Fatal("without a seller only TEST invoices are issued")
	}
	run(seller)
	run(seller)
	got := list(one, "LIVE")
	if len(got) != 2 || got[0].Period != "2026-11" || got[1].Period != "2026-10" || got[1].Number() != "INV-2026-000001" {
		t.Fatalf("invoices %+v", got)
	}
	want := []domain.InvoiceLine{
		{Currency: "ETB", TaxCountry: "ET", Payments: 2, Returned: 1, Volume: 10000, Fee: 100, Tax: 15},
		{Currency: "KES", Payments: 1, Volume: 10000, Fee: 70},
	}
	if len(got[0].Lines) != 2 || got[0].Lines[0] != want[0] || got[0].Lines[1] != want[1] {
		t.Errorf("lines %+v, want %+v", got[0].Lines, want)
	}
	if got[0].Buyer.Name != "Mock Merchant" || got[0].Buyer.Country != "ET" || got[0].Seller != seller {
		t.Errorf("parties %+v %+v", got[0].Buyer, got[0].Seller)
	}
	seen := map[int64]bool{}
	for _, i := range append(list(other, "LIVE"), got...) {
		seen[i.Sequence] = true
	}
	if len(seen) != 3 || !seen[1] || !seen[2] || !seen[3] {
		t.Errorf("numbers %v, want 1 to 3 without gaps", seen)
	}
}

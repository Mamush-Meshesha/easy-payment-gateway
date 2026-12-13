package repository

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/google/uuid"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"

	"payment-gateway/ledger-service/internal/domain"
	"payment-gateway/ledger-service/internal/service"
)

// A cross-border payment whose fee carries tax, its return, a partner's share of
// the fee, and the bank payments that clear those debts. Rolled back (currency ZZZ).
func TestTaxAndRevenueShare_Integration(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		dsn = "host=localhost user=postgres password=postgres dbname=payment_gateway port=5433 sslmode=disable"
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Skipf("Skipping integration test due to missing database connection: %v", err)
	}
	tx := db.Begin()
	defer tx.Rollback()
	svc := service.NewLedgerService(NewLedgerRepository(tx))
	ctx := context.Background()
	owed := func() map[string]int64 {
		t.Helper()
		accounts, err := svc.Payables(ctx, "TEST")
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]int64{}
		for _, a := range accounts {
			if a.Currency == "ZZZ" {
				out[a.AccountGroup+"/"+a.Name] = a.Balance
			}
		}
		return out
	}
	pay := func(amount int64, id string) error {
		return svc.PayPayable(ctx, domain.PayablePayment{ID: id, Environment: "TEST", Group: domain.GroupTax, Holder: "ET", Currency: "ZZZ", Amount: amount, BankReference: "B-1"})
	}
	post := func(id string) {
		t.Helper()
		if _, err := svc.RecordCrossBorder(ctx, &domain.CrossBorderRequest{
			PaymentID: id, MerchantID: uuid.New(), Environment: "TEST", SourceCurrency: "ZZZ", SourceAmount: 10000,
			PlatformFee: 345, TaxAmount: 45, TaxCountry: "ET", TargetCurrency: "ZZY", TargetAmount: 20000,
		}); err != nil {
			t.Fatal(err)
		}
	}

	first, second := uuid.NewString(), uuid.NewString()
	post(first)
	post(second)
	if got := owed(); got["TAX_PAYABLE/ET"] != 90 {
		t.Fatalf("after two payments: %v, want 90 tax", got)
	}
	if err := svc.RecordReturnOwed(ctx, second); err != nil {
		t.Fatal(err)
	}
	if got := owed(); got["TAX_PAYABLE/ET"] != 45 {
		t.Fatalf("after a return: %v, want its tax taken back", got)
	}

	share := &domain.RecordEntryRequest{ReferenceType: "REVENUE_SHARE", ReferenceID: first, Currency: "ZZZ", Environment: "TEST", Lines: []domain.RecordLineRequest{
		{AccountGroup: domain.GroupPlatformRevenue, Direction: domain.DirectionDebit, Amount: 60},
		{AccountGroup: domain.GroupRevenueShare, Holder: "LICENSEE", Direction: domain.DirectionCredit, Amount: 60},
	}}
	for range 2 { // a repeat posts nothing
		if _, err := svc.RecordTransaction(ctx, share); err != nil {
			t.Fatal(err)
		}
	}
	if got := owed(); got["REVENUE_SHARE_PAYABLE/LICENSEE"] != 60 {
		t.Fatalf("after the share: %v", got)
	}

	tx.SavePoint("before")
	if err := pay(46, uuid.NewString()); !errors.Is(err, domain.ErrInsufficientFunds) {
		t.Fatalf("paying more than is owed: %v", err)
	}
	tx.RollbackTo("before")
	id := uuid.NewString()
	for range 2 {
		if err := pay(40, id); err != nil {
			t.Fatal(err)
		}
	}
	if err := pay(41, id); !errors.Is(err, domain.ErrDuplicatePosting) {
		t.Fatalf("same payment, other amount: %v", err)
	}
	if got := owed(); got["TAX_PAYABLE/ET"] != 5 {
		t.Fatalf("after the payment: %v, want 5 left", got)
	}
}

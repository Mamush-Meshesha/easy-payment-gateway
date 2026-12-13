package repository

import (
	"context"
	"os"
	"testing"
	"time"

	"payment-gateway/ledger-service/internal/domain"

	"github.com/google/uuid"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

// The statement adds up from opening to closing balance to the minor unit,
// and the closing balance equals the merchant's account balance. Runs in a
// transaction that is rolled back (currency ZZZ, nothing is kept).
func TestGetMerchantStatement_Integration(t *testing.T) {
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
	repo := NewLedgerRepository(tx)
	ctx := context.Background()
	const cur, env = "ZZZ", "TEST"
	now := time.Now().UTC()

	m, other := uuid.New(), uuid.New()
	payable := func(owner uuid.UUID) uuid.UUID {
		acc, err := repo.GetOrCreateAccount(ctx, &owner, domain.GroupMerchantPayable, cur, env)
		if err != nil {
			t.Fatal(err)
		}
		return acc.ID
	}
	mAcc, oAcc := payable(m), payable(other)

	post := func(refType string, at time.Time, lines ...domain.JournalLine) {
		for i := range lines {
			lines[i].ID, lines[i].CreatedAt = uuid.New(), at
		}
		e := &domain.JournalEntry{ID: uuid.New(), ReferenceType: refType, ReferenceID: uuid.NewString(),
			Environment: env, Currency: cur, CreatedAt: at, Lines: lines}
		if err := repo.RecordJournalEntry(ctx, e, nil); err != nil {
			t.Fatalf("%s: %v", refType, err)
		}
	}
	dr := func(acc uuid.UUID, group string, amt int64) domain.JournalLine {
		return domain.JournalLine{AccountID: acc, SystemGroup: group, Direction: domain.DirectionDebit, Amount: amt}
	}
	cr := func(acc uuid.UUID, group string, amt int64) domain.JournalLine {
		return domain.JournalLine{AccountID: acc, SystemGroup: group, Direction: domain.DirectionCredit, Amount: amt}
	}
	rec, rev := domain.GroupProviderReceivable, domain.GroupPlatformRevenue

	// Before the period: one payment (opening balance 9680).
	post("PAYMENT", now.Add(-48*time.Hour), dr(uuid.Nil, rec, 10000), cr(mAcc, "", 9680), cr(uuid.Nil, rev, 320))
	// In the period.
	post("PAYMENT", now.Add(-time.Hour), dr(uuid.Nil, rec, 5000), cr(mAcc, "", 4825), cr(uuid.Nil, rev, 175))
	post("REFUND", now.Add(-time.Hour), dr(mAcc, "", 1000), cr(uuid.Nil, rec, 1000))
	post("DISPUTE_DEBIT", now.Add(-time.Hour), dr(mAcc, "", 200), cr(uuid.Nil, rec, 200))
	post("PAYMENT", now.Add(-time.Hour), dr(uuid.Nil, rec, 7000), cr(oAcc, "", 6767), cr(uuid.Nil, rev, 233)) // another merchant
	// Payouts: one reserved then released, one reserved then completed.
	if err := repo.ReserveFunds(ctx, m, env, cur, 3000, "p1"); err != nil {
		t.Fatal(err)
	}
	if err := repo.ReleaseReservedFunds(ctx, m, env, cur, 3000, "p1"); err != nil {
		t.Fatal(err)
	}
	if err := repo.ReserveFunds(ctx, m, env, cur, 2000, "p2"); err != nil {
		t.Fatal(err)
	}
	if err := repo.CompleteSettlement(ctx, m, env, cur, 2000, "p2"); err != nil {
		t.Fatal(err)
	}

	st, err := repo.GetMerchantStatement(ctx, m, env, cur, now.Add(-24*time.Hour), now.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	want := domain.MerchantStatement{Opening: 9680, Closing: 11305, PaymentsNet: 4825, PaymentsCount: 1, Fees: 175,
		Refunds: 1000, Reserved: 5000, Released: 3000, PaidOut: 2000, Other: -200}
	if *st != want {
		t.Fatalf("statement\n got %+v\nwant %+v", *st, want)
	}
	if st.Opening+st.PaymentsNet-st.Refunds-st.Reserved+st.Released+st.Other != st.Closing {
		t.Fatal("statement does not add up")
	}
	var acc domain.Account
	tx.First(&acc, "id = ?", mAcc)
	if acc.Balance != st.Closing {
		t.Fatalf("closing %d != account balance %d", st.Closing, acc.Balance)
	}
}

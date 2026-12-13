package db

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"

	"payment-gateway/pricing-service/internal/domain"
)

// Integration test against a real Postgres, inside a transaction that is
// rolled back (currency ZZZ, nothing is kept).
func TestPriceAdminHistory_Integration(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		dsn = "host=localhost user=postgres password=postgres dbname=payment_gateway port=5433 sslmode=disable"
	}
	conn, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	if err == nil {
		err = conn.Exec("SELECT 1").Error
	}
	if err != nil {
		t.Skipf("Skipping integration test due to missing database connection: %v", err)
	}
	tx := conn.Begin()
	defer tx.Rollback()
	if err := tx.AutoMigrate(&domain.Price{}, &domain.PriceChange{}, &domain.Setting{}); err != nil {
		t.Fatal(err)
	}
	repo := &PricingRepository{db: tx}
	ctx := context.Background()

	p := &domain.Price{Currency: "ZZZ", PaymentMethod: "TELEBIRR", RateBps: 200, FixedFee: 5, UpdatedBy: "admin-1"}
	if err := repo.CreatePrice(ctx, p, "launch"); err != nil {
		t.Fatal(err)
	}
	dup := &domain.Price{Currency: "ZZZ", PaymentMethod: "TELEBIRR", RateBps: 1, UpdatedBy: "admin-2"}
	if err := repo.CreatePrice(ctx, dup, ""); !errors.Is(err, domain.ErrPriceExists) {
		t.Fatalf("duplicate scope: want ErrPriceExists, got %v", err)
	}

	// Methods are stored upper-case; a lower-case payment still matches.
	found, err := repo.FindPrice(ctx, "", "", "ZZZ", "telebirr", 0)
	if err != nil || found == nil || found.ID != p.ID {
		t.Fatalf("case-insensitive match: %+v %v", found, err)
	}

	updated, err := repo.UpdatePrice(ctx, p.ID, domain.Charges{RateBps: 250}, "admin-2", "review")
	if err != nil || updated.RateBps != 250 || updated.UpdatedBy != "admin-2" {
		t.Fatalf("update: %+v %v", updated, err)
	}
	if err := repo.DeletePrice(ctx, p.ID, "admin-3", "retired"); err != nil {
		t.Fatal(err)
	}
	if err := repo.DeletePrice(ctx, p.ID, "admin-3", ""); !errors.Is(err, domain.ErrPriceNotFound) {
		t.Fatalf("second delete: want ErrPriceNotFound, got %v", err)
	}
	if left, _ := repo.FindPrice(ctx, "", "", "ZZZ", "TELEBIRR", 0); left != nil {
		t.Fatal("deleted price still charged")
	}

	all, err := repo.ListPriceChanges(ctx, "ZZZ", 200)
	// Only this row's entries: the history is permanent, so a development
	// database may already hold others for the currency.
	var changes []domain.PriceChange
	for _, c := range all {
		if c.PriceID == p.ID {
			changes = append(changes, c)
		}
	}
	if err != nil || len(changes) != 3 {
		t.Fatalf("history: %d entries, %v", len(changes), err)
	}
	del, upd, cre := changes[0], changes[1], changes[2]
	if del.Action != domain.PriceDeleted || del.ActorID != "admin-3" || del.Before == nil || del.Before.RateBps != 250 || del.After != nil {
		t.Fatalf("delete entry: %+v", del)
	}
	if upd.Action != domain.PriceUpdated || upd.Before.RateBps != 200 || upd.After.RateBps != 250 || upd.Reason != "review" {
		t.Fatalf("update entry: %+v", upd)
	}
	if cre.Action != domain.PriceCreated || cre.Before != nil || cre.After.FixedFee != 5 || cre.ActorID != "admin-1" {
		t.Fatalf("create entry: %+v", cre)
	}
}

func testRepo(t *testing.T) *PricingRepository {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		dsn = "host=localhost user=postgres password=postgres dbname=payment_gateway port=5433 sslmode=disable"
	}
	conn, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	if err == nil {
		err = conn.Exec("SELECT 1").Error
	}
	if err != nil {
		t.Skipf("Skipping integration test due to missing database connection: %v", err)
	}
	tx := conn.Begin()
	t.Cleanup(func() { tx.Rollback() })
	if err := tx.AutoMigrate(&domain.Price{}, &domain.PriceChange{}, &domain.Setting{}); err != nil {
		t.Fatal(err)
	}
	return &PricingRepository{db: tx}
}

func TestFindPrice_MerchantThenCorridor_Integration(t *testing.T) {
	repo, ctx := testRepo(t), context.Background()
	const merchant, corridor = "0b5e4c5e-2a49-4c7e-9a52-6f2e2b8e1d11", "1b5e4c5e-2a49-4c7e-9a52-6f2e2b8e1d22"
	for rate, p := range []domain.Price{
		{},
		{PaymentMethod: "MPESA"},
		{CorridorID: corridor},
		{MerchantID: merchant},
		{MerchantID: merchant, CorridorID: corridor},
	} {
		p.Currency, p.RateBps = "ZZZ", int64(rate)
		if err := repo.CreatePrice(ctx, &p, ""); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		merchant, corridor string
		want               int64
	}{{"", "", 1}, {"", corridor, 2}, {merchant, "", 3}, {merchant, corridor, 4}, {merchant, "another", 3}} {
		got, err := repo.FindPrice(ctx, tc.merchant, tc.corridor, "ZZZ", "MPESA", 0)
		if err != nil || got == nil || got.RateBps != tc.want {
			t.Errorf("merchant %q corridor %q: got %+v %v, want row %d", tc.merchant, tc.corridor, got, err, tc.want)
		}
	}
}

func TestSettings_KeepEveryVersion_Integration(t *testing.T) {
	repo, ctx := testRepo(t), context.Background()
	const kind = "ZTEST"
	save := func(key string, bps int64, removed bool) {
		s := &domain.Setting{Kind: kind, Key: key, Value: domain.SettingValue{Tax: &domain.Tax{Country: "ZZ", RateBps: bps}}, Removed: removed, ActorID: "a", Reason: "r", ChangedAt: time.Now()}
		if err := repo.Save(ctx, s); err != nil {
			t.Fatal(err)
		}
	}
	save("one", 1500, false)
	save("two", 200, false)
	save("one", 1600, false)
	save("two", 200, true)
	current, err := repo.Current(ctx, kind)
	if err != nil || len(current) != 1 || current[0].Value.Tax.RateBps != 1600 {
		t.Fatalf("current = %+v %v, want only the newest version of one", current, err)
	}
	if history, err := repo.History(ctx, kind, 10); err != nil || len(history) != 4 || !history[0].Removed {
		t.Fatalf("history = %+v %v, want 4 versions, newest first", history, err)
	}
}

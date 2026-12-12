package db

import (
	"context"
	"errors"
	"os"
	"testing"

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
	if err := tx.AutoMigrate(&domain.Price{}, &domain.PriceChange{}); err != nil {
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
	found, err := repo.FindPrice(ctx, "", "ZZZ", "telebirr", 0)
	if err != nil || found == nil || found.ID != p.ID {
		t.Fatalf("case-insensitive match: %+v %v", found, err)
	}

	updated, err := repo.UpdatePrice(ctx, p.ID, 250, 0, "admin-2", "review")
	if err != nil || updated.RateBps != 250 || updated.UpdatedBy != "admin-2" {
		t.Fatalf("update: %+v %v", updated, err)
	}
	if err := repo.DeletePrice(ctx, p.ID, "admin-3", "retired"); err != nil {
		t.Fatal(err)
	}
	if err := repo.DeletePrice(ctx, p.ID, "admin-3", ""); !errors.Is(err, domain.ErrPriceNotFound) {
		t.Fatalf("second delete: want ErrPriceNotFound, got %v", err)
	}
	if left, _ := repo.FindPrice(ctx, "", "ZZZ", "TELEBIRR", 0); left != nil {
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

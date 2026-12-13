package tests

import (
	"context"
	"testing"
	"time"

	"payment-gateway/payment-service/internal/domain"
	"payment-gateway/payment-service/internal/repository"
	"payment-gateway/payment-service/internal/service"

	"github.com/google/uuid"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

// Pricing receives the merchant's rolling succeeded volume in the payment's
// currency and environment; other currencies, environments, merchants, failed
// payments and payments outside the window do not count.
func TestCompletion_SendsRollingVolumeToPricing(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:"+uuid.New().String()+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	db.AutoMigrate(&domain.Payment{}, &domain.PaymentStateHistory{}, &domain.IdempotencyKey{}, &domain.OutboxEvent{})

	pricing := &mockPricing{}
	orch := service.NewPaymentOrchestrator(repository.NewPaymentRepository(db), &mockMerchant{valid: true}, nil,
		&mockRisk{action: "ALLOW"}, &mockProvider{status: "PENDING"}, &recordingLedger{}, pricing,
		service.WithPricingVolumeWindow(30*24*time.Hour), cleared())

	now := time.Now()
	past := func(amount int64, currency, env string, st domain.PaymentState, merchant uuid.UUID, age time.Duration) {
		db.Create(&domain.Payment{ID: uuid.New(), MerchantID: merchant, Environment: env, Amount: amount,
			Currency: currency, Status: st, CreatedAt: now.Add(-age)})
	}
	past(70000, "ETB", "LIVE", domain.StateSucceeded, mockMerchantID, 24*time.Hour)     // counts
	past(30000, "ETB", "LIVE", domain.StateSucceeded, mockMerchantID, 10*24*time.Hour)  // counts
	past(500000, "ETB", "LIVE", domain.StateSucceeded, mockMerchantID, 40*24*time.Hour) // outside window
	past(900000, "KES", "LIVE", domain.StateSucceeded, mockMerchantID, time.Hour)       // other currency
	past(800000, "ETB", "TEST", domain.StateSucceeded, mockMerchantID, time.Hour)       // other environment
	past(600000, "ETB", "LIVE", domain.StateFailed, mockMerchantID, time.Hour)          // not succeeded
	past(400000, "ETB", "LIVE", domain.StateSucceeded, uuid.New(), time.Hour)           // other merchant

	provID := uuid.New()
	id := uuid.New()
	db.Create(&domain.Payment{ID: id, MerchantID: mockMerchantID, Environment: "LIVE", Amount: 10000,
		Currency: "ETB", Status: domain.StatePending, ProviderID: &provID, PaymentMethod: "telebirr"})

	if err := orch.ResolvePaymentStatus(context.Background(), id, "SUCCESS", "telebirr", "TB-V1"); err != nil {
		t.Fatal(err)
	}
	if pricing.lastVolume != 100000 {
		t.Fatalf("rolling volume = %d, want 100000", pricing.lastVolume)
	}
}

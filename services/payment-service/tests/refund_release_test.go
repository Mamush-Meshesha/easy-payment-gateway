package tests

import (
	"context"
	"testing"

	"payment-gateway/payment-service/internal/domain"
	"payment-gateway/payment-service/internal/repository"
	"payment-gateway/payment-service/internal/service"

	"github.com/google/uuid"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

// A refund the provider rejects moves no money, so the amount it reserved on
// the payment must be released and the merchant must be able to refund again.
func TestFailedRefundReleasesReservedAmount(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:"+uuid.New().String()+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	db.AutoMigrate(&domain.Payment{}, &domain.PaymentStateHistory{}, &domain.IdempotencyKey{}, &domain.OutboxEvent{},
		&domain.Refund{}, &domain.RefundStateHistory{})

	provID := uuid.New()
	pay := &domain.Payment{
		ID: uuid.New(), MerchantID: mockMerchantID, Environment: "test", Amount: 5000, Currency: "ETB",
		Status: domain.StateSucceeded, ProviderID: &provID, PaymentMethod: "telebirr",
	}
	db.Create(pay)

	prov := &mockProvider{status: "FAILED"}
	orch := service.NewPaymentOrchestrator(repository.NewPaymentRepository(db), &mockMerchant{valid: true}, nil,
		&mockRisk{action: "ALLOW"}, prov, &mockLedger{status: "COMMITTED"}, &mockPricing{}, cleared())

	res, err := orch.ProcessRefund(context.Background(), &domain.RefundRequest{
		IdempotencyKey: "r1", PaymentID: pay.ID, Amount: 5000, APIKey: "valid-key",
	}, "h1")
	if err != nil {
		t.Fatalf("refund: %v", err)
	}
	if res.Status != domain.RefundStateFailed {
		t.Fatalf("refund status = %s, want FAILED", res.Status)
	}

	var after domain.Payment
	db.First(&after, "id = ?", pay.ID)
	if after.RefundedAmount != 0 {
		t.Fatalf("refunded_amount = %d after failed refund, want 0", after.RefundedAmount)
	}

	// The full amount can be refunded again.
	prov.status = "SUCCESS"
	res, err = orch.ProcessRefund(context.Background(), &domain.RefundRequest{
		IdempotencyKey: "r2", PaymentID: pay.ID, Amount: 5000, APIKey: "valid-key",
	}, "h2")
	if err != nil || res.Status != domain.RefundStateRefunded {
		t.Fatalf("second refund: status=%v err=%v, want REFUNDED", res, err)
	}
}

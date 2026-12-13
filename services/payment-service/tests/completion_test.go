package tests

import (
	"context"
	"errors"
	"testing"

	"payment-gateway/payment-service/internal/domain"
	"payment-gateway/payment-service/internal/repository"
	"payment-gateway/payment-service/internal/service"

	"github.com/google/uuid"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

// recordingLedger captures what was posted.
type recordingLedger struct {
	mockLedger
	posts        int
	lastProvTxID string
	lastFee      int64
	shared       []domain.PartnerShare
	crossBorder  []domain.CrossBorderPosting
}

func (l *recordingLedger) ShareRevenue(_ context.Context, p *domain.Payment, parts []domain.PartnerShare) error {
	if l.err != nil {
		return l.err
	}
	l.shared = append(l.shared, parts...)
	return nil
}

func (l *recordingLedger) RecordCrossBorderEntry(ctx context.Context, p domain.CrossBorderPosting) (int64, error) {
	if l.err != nil {
		return 0, l.err
	}
	l.crossBorder = append(l.crossBorder, p)
	return p.TargetAmount, nil
}

func (l *recordingLedger) RecordJournalEntry(_ context.Context, p domain.DomesticPosting) (string, error) {
	if l.err != nil {
		return "TIMEOUT", l.err
	}
	l.posts++
	l.lastProvTxID = p.ProviderTxID
	l.lastFee = p.PlatformFee
	return "COMMITTED", nil
}

func completionFixture(t *testing.T) (*gorm.DB, *recordingLedger, *mockPricing, domain.PaymentOrchestrator, uuid.UUID) {
	db, err := gorm.Open(sqlite.Open("file:"+uuid.New().String()+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	db.AutoMigrate(&domain.Payment{}, &domain.PaymentStateHistory{}, &domain.IdempotencyKey{}, &domain.OutboxEvent{})

	led := &recordingLedger{}
	pricing := &mockPricing{}
	orch := service.NewPaymentOrchestrator(repository.NewPaymentRepository(db), &mockMerchant{valid: true}, nil,
		&mockRisk{action: "ALLOW"}, &mockProvider{status: "PENDING"}, led, pricing, cleared())

	provID := uuid.New()
	id := uuid.New()
	db.Create(&domain.Payment{ID: id, MerchantID: mockMerchantID, Environment: "LIVE", Amount: 10000,
		Currency: "ETB", Status: domain.StatePending, ProviderID: &provID, PaymentMethod: "telebirr"})
	return db, led, pricing, orch, id
}

func status(db *gorm.DB, id uuid.UUID) domain.Payment {
	var p domain.Payment
	db.First(&p, "id = ?", id)
	return p
}

// Pricing down: no fallback fee is charged; the payment waits and is completed
// with the real fee once pricing is back.
func TestCompletion_PricingDownThenRetry(t *testing.T) {
	db, led, pricing, orch, id := completionFixture(t)
	pricing.err = errors.New("pricing unavailable")

	if err := orch.ResolvePaymentStatus(context.Background(), id, "SUCCESS", "telebirr", "TB-42"); err != nil {
		t.Fatal(err)
	}
	if p := status(db, id); p.Status != domain.StateCompletionPending || p.ProviderTxID != "TB-42" {
		t.Fatalf("status=%s txid=%q, want COMPLETION_PENDING/TB-42", p.Status, p.ProviderTxID)
	}
	if led.posts != 0 {
		t.Fatalf("ledger posted %d times with pricing down", led.posts)
	}

	pricing.err = nil
	if err := orch.RetryCompletion(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	if p := status(db, id); p.Status != domain.StateSucceeded {
		t.Fatalf("status=%s after retry, want SUCCEEDED", p.Status)
	}
	if led.posts != 1 || led.lastProvTxID != "TB-42" || led.lastFee != 10000*29/1000+30 {
		t.Fatalf("ledger posts=%d txid=%q fee=%d", led.posts, led.lastProvTxID, led.lastFee)
	}

	// Retrying a completed payment is a no-op.
	if err := orch.RetryCompletion(context.Background(), id); err != nil || led.posts != 1 {
		t.Fatalf("second retry: err=%v posts=%d", err, led.posts)
	}
}

func TestCompletion_LedgerDownStaysRetryable(t *testing.T) {
	db, led, _, orch, id := completionFixture(t)
	led.err = errors.New("ledger down")

	if err := orch.ResolvePaymentStatus(context.Background(), id, "SUCCESS", "telebirr", "TB-7"); err != nil {
		t.Fatal(err)
	}
	if p := status(db, id); p.Status != domain.StateCompletionPending {
		t.Fatalf("status=%s, want COMPLETION_PENDING", p.Status)
	}
	if err := orch.RetryCompletion(context.Background(), id); err == nil {
		t.Fatal("retry should report still pending while ledger is down")
	}

	led.err = nil
	if err := orch.RetryCompletion(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	if p := status(db, id); p.Status != domain.StateSucceeded {
		t.Fatalf("status=%s, want SUCCEEDED", p.Status)
	}
}

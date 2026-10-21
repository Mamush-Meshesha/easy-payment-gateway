package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"payment-gateway/billing-service/internal/domain"
)

// Mock repository
type mockBillingRepo struct {
	dueSubs          []*domain.Subscription
	dueSubsErr       error
	createdInvs      []*domain.Invoice
	createInvErr     error
	subStatusUpdates map[uuid.UUID]domain.SubscriptionStatus
	invStatusUpdates map[uuid.UUID]domain.InvoiceStatus
	subPeriodUpdates []uuid.UUID
}

func (m *mockBillingRepo) CreatePlan(plan *domain.Plan) error                     { return nil }
func (m *mockBillingRepo) GetPlan(id uuid.UUID) (*domain.Plan, error)             { return nil, nil }
func (m *mockBillingRepo) ListPlans(merchantID uuid.UUID) ([]*domain.Plan, error) { return nil, nil }
func (m *mockBillingRepo) CreateSubscription(sub *domain.Subscription) error      { return nil }
func (m *mockBillingRepo) GetSubscription(id uuid.UUID) (*domain.Subscription, error) {
	for _, s := range m.dueSubs {
		if s.ID == id {
			return s, nil
		}
	}
	return nil, nil
}
func (m *mockBillingRepo) ListSubscriptions(merchantID uuid.UUID) ([]*domain.Subscription, error) {
	return nil, nil
}
func (m *mockBillingRepo) UpdateSubscriptionStatus(id uuid.UUID, status domain.SubscriptionStatus) error {
	m.subStatusUpdates[id] = status
	return nil
}
func (m *mockBillingRepo) GetDueSubscriptions(currentTime time.Time) ([]*domain.Subscription, error) {
	return m.dueSubs, m.dueSubsErr
}
func (m *mockBillingRepo) UpdateSubscriptionPeriod(id uuid.UUID, newStart, newEnd time.Time) error {
	m.subPeriodUpdates = append(m.subPeriodUpdates, id)
	return nil
}
func (m *mockBillingRepo) CreateInvoice(invoice *domain.Invoice) error {
	if m.createInvErr != nil {
		return m.createInvErr
	}
	// Assign ID simulating DB auto-gen
	invoice.ID = uuid.New()
	m.createdInvs = append(m.createdInvs, invoice)
	return nil
}
func (m *mockBillingRepo) UpdateInvoiceStatus(id uuid.UUID, status domain.InvoiceStatus, paymentID *uuid.UUID) error {
	m.invStatusUpdates[id] = status
	return nil
}
func (m *mockBillingRepo) GetInvoiceByPaymentID(paymentID uuid.UUID) (*domain.Invoice, error) {
	return nil, nil
}
func (m *mockBillingRepo) GetInvoice(id uuid.UUID) (*domain.Invoice, error) {
	for _, inv := range m.createdInvs {
		if inv.ID == id {
			return inv, nil
		}
	}
	return nil, errors.New("invoice not found")
}
func (m *mockBillingRepo) ListInvoices(merchantID uuid.UUID, limit, offset int) ([]*domain.Invoice, int64, error) {
	return m.createdInvs, int64(len(m.createdInvs)), nil
}
func (m *mockBillingRepo) RecordInvoiceAttempt(invoiceID uuid.UUID, attemptCount int, nextRetryAt *time.Time, status domain.InvoiceStatus) error {
	m.invStatusUpdates[invoiceID] = status
	for _, inv := range m.createdInvs {
		if inv.ID == invoiceID {
			inv.AttemptCount = attemptCount
			inv.NextRetryAt = nextRetryAt
			inv.Status = status
		}
	}
	return nil
}

// Mock payment client
type mockPaymentClient struct {
	err error
	pid *uuid.UUID
}

func (m *mockPaymentClient) ExecutePayment(merchantID, paymentMethodID uuid.UUID, amount int64, currency string, idempotencyKey string) (*uuid.UUID, error) {
	return m.pid, m.err
}

func TestProcessDueSubscriptions(t *testing.T) {
	merchantID := uuid.New()
	subID := uuid.New()
	planID := uuid.New()
	paymentID := uuid.New()

	plan := domain.Plan{
		ID:       planID,
		Amount:   1000,
		Currency: "USD",
		Interval: "MONTHLY",
	}

	sub := &domain.Subscription{
		ID:               subID,
		MerchantID:       merchantID,
		CustomerID:       "cust_123",
		Plan:             plan,
		CurrentPeriodEnd: time.Now().Add(-1 * time.Hour), // Past due
	}

	t.Run("successful processing", func(t *testing.T) {
		repo := &mockBillingRepo{
			dueSubs:          []*domain.Subscription{sub},
			subStatusUpdates: make(map[uuid.UUID]domain.SubscriptionStatus),
			invStatusUpdates: make(map[uuid.UUID]domain.InvoiceStatus),
			subPeriodUpdates: make([]uuid.UUID, 0),
		}

		pc := &mockPaymentClient{
			pid: &paymentID,
			err: nil,
		}

		orchestrator := NewBillingOrchestrator(repo, pc)
		orchestrator.ProcessDueSubscriptions()

		if len(repo.createdInvs) != 1 {
			t.Fatalf("expected 1 invoice to be created, got %d", len(repo.createdInvs))
		}

		inv := repo.createdInvs[0]
		if inv.Amount != 1000 || inv.Currency != "USD" {
			t.Errorf("invoice amount or currency mismatch")
		}

		if repo.invStatusUpdates[inv.ID] != domain.InvoiceStatusOpen {
			t.Errorf("expected invoice to be OPEN")
		}

		if len(repo.subPeriodUpdates) != 1 || repo.subPeriodUpdates[0] != subID {
			t.Errorf("expected subscription period to be updated")
		}
	})

	t.Run("payment failure processing", func(t *testing.T) {
		repo := &mockBillingRepo{
			dueSubs:          []*domain.Subscription{sub},
			subStatusUpdates: make(map[uuid.UUID]domain.SubscriptionStatus),
			invStatusUpdates: make(map[uuid.UUID]domain.InvoiceStatus),
			subPeriodUpdates: make([]uuid.UUID, 0),
		}

		pc := &mockPaymentClient{
			err: errors.New("insufficient funds"),
		}

		orchestrator := NewBillingOrchestrator(repo, pc)
		orchestrator.ProcessDueSubscriptions()

		if len(repo.createdInvs) != 1 {
			t.Fatalf("expected 1 invoice to be created, got %d", len(repo.createdInvs))
		}

		if repo.subStatusUpdates[subID] != domain.SubscriptionStatusPastDue {
			t.Errorf("expected subscription status to be PAST_DUE on payment failure")
		}

		if len(repo.subPeriodUpdates) != 0 {
			t.Errorf("expected subscription period not to be updated on payment failure")
		}
	})
}

func TestBilling_DunningRetrySchedule(t *testing.T) {
	// Formula: Attempt 1 = 24h, Attempt 2 = 48h, Attempt 3 = 72h, Attempt >= 4 = Cancel
	assertDelay := func(attempt int, expectedHours time.Duration) {
		delay := GetDunningRetryDelay(attempt)
		if delay != expectedHours*time.Hour {
			t.Errorf("attempt %d: expected %v, got %v", attempt, expectedHours*time.Hour, delay)
		}
	}

	assertDelay(1, 24)
	assertDelay(2, 48)
	assertDelay(3, 72)
	assertDelay(4, 0) // Exceeded
}

func TestBilling_ProrationCalculation(t *testing.T) {
	// 3,000 ETB monthly plan, 10 days used out of 30 -> 20 days remaining
	// Expected prorated = 3000 * 20 / 30 = 2000 ETB
	quote := CalculateProration(300000, 10, 30, "ETB")

	if quote.DaysRemaining != 20 {
		t.Errorf("expected 20 days remaining, got %d", quote.DaysRemaining)
	}
	if quote.ProratedAmount != 200000 {
		t.Errorf("expected ProratedAmount=200000, got %d", quote.ProratedAmount)
	}

	// 0 days used -> Full amount
	quoteFull := CalculateProration(300000, 0, 30, "ETB")
	if quoteFull.ProratedAmount != 300000 {
		t.Errorf("expected full amount, got %d", quoteFull.ProratedAmount)
	}

	// 30 days used -> 0 amount
	quoteZero := CalculateProration(300000, 30, 30, "ETB")
	if quoteZero.ProratedAmount != 0 {
		t.Errorf("expected 0 amount, got %d", quoteZero.ProratedAmount)
	}
}

func TestBilling_IntervalCalculation(t *testing.T) {
	baseTime := time.Date(2026, time.January, 15, 12, 0, 0, 0, time.UTC)

	// DAY: +3 days
	_, endDay := CalculateNextPeriod(baseTime, "DAY", 3)
	if endDay != time.Date(2026, time.January, 18, 12, 0, 0, 0, time.UTC) {
		t.Errorf("unexpected DAY end: %v", endDay)
	}

	// WEEK: +2 weeks = 14 days
	_, endWeek := CalculateNextPeriod(baseTime, "WEEK", 2)
	if endWeek != time.Date(2026, time.January, 29, 12, 0, 0, 0, time.UTC) {
		t.Errorf("unexpected WEEK end: %v", endWeek)
	}

	// MONTH: +1 month
	_, endMonth := CalculateNextPeriod(baseTime, "MONTH", 1)
	if endMonth != time.Date(2026, time.February, 15, 12, 0, 0, 0, time.UTC) {
		t.Errorf("unexpected MONTH end: %v", endMonth)
	}

	// YEAR: +1 year
	_, endYear := CalculateNextPeriod(baseTime, "YEAR", 1)
	if endYear != time.Date(2027, time.January, 15, 12, 0, 0, 0, time.UTC) {
		t.Errorf("unexpected YEAR end: %v", endYear)
	}
}

func TestBilling_TrialingSubscription(t *testing.T) {
	merchantID := uuid.New()
	subID := uuid.New()
	paymentID := uuid.New()

	plan := domain.Plan{
		ID:              uuid.New(),
		Amount:          5000,
		Currency:        "ETB",
		Interval:        "MONTH",
		IntervalCount:   1,
		TrialPeriodDays: 14,
	}

	trialEnd := time.Now().UTC().Add(-1 * time.Hour)
	sub := &domain.Subscription{
		ID:               subID,
		MerchantID:       merchantID,
		CustomerID:       "cust_trial",
		Plan:             plan,
		Status:           domain.SubscriptionStatusTrialing,
		CurrentPeriodEnd: trialEnd,
		TrialEndsAt:      &trialEnd,
	}

	repo := &mockBillingRepo{
		dueSubs:          []*domain.Subscription{sub},
		subStatusUpdates: make(map[uuid.UUID]domain.SubscriptionStatus),
		invStatusUpdates: make(map[uuid.UUID]domain.InvoiceStatus),
		subPeriodUpdates: make([]uuid.UUID, 0),
	}

	pc := &mockPaymentClient{
		pid: &paymentID,
		err: nil,
	}

	orchestrator := NewBillingOrchestrator(repo, pc)
	orchestrator.ProcessDueSubscriptions()

	// Must graduate to ACTIVE
	if repo.subStatusUpdates[subID] != domain.SubscriptionStatusActive {
		t.Errorf("expected subscription to graduate from TRIALING to ACTIVE")
	}

	if len(repo.createdInvs) != 1 {
		t.Fatalf("expected 1 invoice to be created after trial end")
	}

	// Invoice must include 15% VAT (750 minor units on 5000)
	inv := repo.createdInvs[0]
	if inv.TaxAmount != 750 {
		t.Errorf("expected 15%% TaxAmount=750, got %d", inv.TaxAmount)
	}
}

func TestBilling_RetryInvoice_DunningMaxAttempts(t *testing.T) {
	merchantID := uuid.New()
	subID := uuid.New()
	invID := uuid.New()

	sub := &domain.Subscription{
		ID:         subID,
		MerchantID: merchantID,
		Status:     domain.SubscriptionStatusPastDue,
	}

	invoice := &domain.Invoice{
		ID:             invID,
		SubscriptionID: subID,
		MerchantID:     merchantID,
		Amount:         2000,
		Currency:       "ETB",
		Status:         domain.InvoiceStatusOpen,
		AttemptCount:   3, // Already failed 3 times
	}

	repo := &mockBillingRepo{
		dueSubs:          []*domain.Subscription{sub},
		createdInvs:      []*domain.Invoice{invoice},
		subStatusUpdates: make(map[uuid.UUID]domain.SubscriptionStatus),
		invStatusUpdates: make(map[uuid.UUID]domain.InvoiceStatus),
	}

	pc := &mockPaymentClient{
		err: errors.New("insufficient balance"),
	}

	orchestrator := NewBillingOrchestrator(repo, pc)

	// Attempt 4 fails -> should mark UNCOLLECTIBLE and cancel subscription
	retriedInv, err := orchestrator.RetryInvoice(context.Background(), invID)
	if err == nil {
		t.Fatalf("expected error after max dunning attempts exceeded")
	}

	if retriedInv.Status != domain.InvoiceStatusUncollectible {
		t.Errorf("expected invoice status UNCOLLECTIBLE, got %s", retriedInv.Status)
	}

	if repo.subStatusUpdates[subID] != domain.SubscriptionStatusCanceled {
		t.Errorf("expected subscription status CANCELED, got %s", repo.subStatusUpdates[subID])
	}
}

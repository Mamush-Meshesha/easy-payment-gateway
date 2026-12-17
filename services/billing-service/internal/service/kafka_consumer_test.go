package service

import (
	"errors"
	"testing"

	"github.com/google/uuid"
	"payment-gateway/billing-service/internal/domain"
)

type consumerMockRepo struct {
	mockBillingRepo
	invoicesByPayment map[uuid.UUID]*domain.Invoice
}

func (m *consumerMockRepo) GetInvoiceByPaymentID(paymentID uuid.UUID) (*domain.Invoice, error) {
	inv, ok := m.invoicesByPayment[paymentID]
	if !ok {
		return nil, errors.New("not found")
	}
	return inv, nil
}

func TestBillingKafkaConsumer_HandlePaymentStatusUpdated(t *testing.T) {
	paySuccess := uuid.New()
	payFail := uuid.New()
	subPastDue := uuid.New()
	subActive := uuid.New()
	inv1 := &domain.Invoice{ID: uuid.New(), SubscriptionID: subPastDue, Status: domain.InvoiceStatusOpen}
	inv2 := &domain.Invoice{ID: uuid.New(), SubscriptionID: subActive, Status: domain.InvoiceStatusOpen}

	repo := &consumerMockRepo{
		mockBillingRepo: mockBillingRepo{
			dueSubs: []*domain.Subscription{
				{ID: subPastDue, Status: domain.SubscriptionStatusPastDue},
				{ID: subActive, Status: domain.SubscriptionStatusActive},
			},
			subStatusUpdates: map[uuid.UUID]domain.SubscriptionStatus{},
			invStatusUpdates: map[uuid.UUID]domain.InvoiceStatus{},
		},
		invoicesByPayment: map[uuid.UUID]*domain.Invoice{
			paySuccess: inv1,
			payFail:    inv2,
		},
	}

	consumer := &BillingKafkaConsumer{repo: repo}

	// 1. SUCCEEDED marks invoice PAID and reactivates PAST_DUE subscription
	consumer.handlePaymentStatusUpdated(PaymentEvent{PaymentID: paySuccess, Status: "SUCCEEDED"})
	if repo.invStatusUpdates[inv1.ID] != domain.InvoiceStatusPaid {
		t.Errorf("expected invoice %s PAID, got %s", inv1.ID, repo.invStatusUpdates[inv1.ID])
	}
	if repo.subStatusUpdates[subPastDue] != domain.SubscriptionStatusActive {
		t.Errorf("expected subscription %s reactivated to ACTIVE, got %s", subPastDue, repo.subStatusUpdates[subPastDue])
	}

	// 2. FAILED marks subscription PAST_DUE
	consumer.handlePaymentStatusUpdated(PaymentEvent{PaymentID: payFail, Status: "FAILED"})
	if repo.subStatusUpdates[subActive] != domain.SubscriptionStatusPastDue {
		t.Errorf("expected subscription %s marked PAST_DUE, got %s", subActive, repo.subStatusUpdates[subActive])
	}

	// 3. Unknown payment ID (non-billing checkout payment) is ignored cleanly
	consumer.handlePaymentStatusUpdated(PaymentEvent{PaymentID: uuid.New(), Status: "SUCCEEDED"})
	if len(repo.invStatusUpdates) != 1 || len(repo.subStatusUpdates) != 2 {
		t.Errorf("unexpected updates for unknown payment: inv=%v sub=%v", repo.invStatusUpdates, repo.subStatusUpdates)
	}
}


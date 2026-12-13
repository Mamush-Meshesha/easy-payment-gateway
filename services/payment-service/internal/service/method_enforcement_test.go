package service

import (
	"context"
	"errors"
	"testing"

	"payment-gateway/payment-service/internal/domain"

	"github.com/google/uuid"
)

// methodsMerchant is a merchant whose enabled payment methods the test sets.
type methodsMerchant struct {
	MockMerchantClient
	enabled []string
}

func (m *methodsMerchant) GetMerchantConfig(ctx context.Context, merchantID uuid.UUID) (domain.MerchantConfig, error) {
	return domain.MerchantConfig{EnabledPaymentMethods: m.enabled}, nil
}

func TestMethodEnabled_FoldsSpellingsAndFailsClosed(t *testing.T) {
	cases := []struct {
		enabled []string
		method  string
		want    bool
	}{
		{[]string{"CBE_BIRR"}, "cbebirr", true},
		{[]string{"MPESA"}, "m-pesa", true},
		{[]string{"TELEBIRR"}, "CARD", false},
		{nil, "TELEBIRR", false},
		{[]string{"TELEBIRR"}, "", false},
		{[]string{"TELEBIRR"}, "--", false},
	}
	for _, c := range cases {
		if got := domain.MethodEnabled(c.enabled, c.method); got != c.want {
			t.Errorf("MethodEnabled(%v, %q) = %v, want %v", c.enabled, c.method, got, c.want)
		}
	}
}

func TestPublicQR_NoMethodsEnabledIsRefused(t *testing.T) {
	orch := NewPaymentOrchestrator(&MockPaymentRepo{}, &methodsMerchant{}, &MockCache{}, &MockRiskClient{action: "ALLOW"}, &MockProvider{}, &MockLedger{}, &MockPricing{}, cleared())

	_, err := orch.CreatePublicMerchantPayment(context.Background(), &domain.PublicMerchantPaymentRequest{
		IdempotencyKey: "qr-none",
		MerchantID:     uuid.New(),
		Amount:         1000,
		Currency:       "ETB",
		PaymentMethod:  "TELEBIRR",
	}, "hash")
	if err == nil {
		t.Fatal("a merchant with every method switched off must not accept a payment")
	}
}

func TestPublicQR_DisabledMethodIsRefused(t *testing.T) {
	orch := NewPaymentOrchestrator(&MockPaymentRepo{}, &methodsMerchant{enabled: []string{"CARD"}}, &MockCache{}, &MockRiskClient{action: "ALLOW"}, &MockProvider{}, &MockLedger{}, &MockPricing{}, cleared())

	_, err := orch.CreatePublicMerchantPayment(context.Background(), &domain.PublicMerchantPaymentRequest{
		IdempotencyKey: "qr-off",
		MerchantID:     uuid.New(),
		Amount:         1000,
		Currency:       "ETB",
		PaymentMethod:  "TELEBIRR",
	}, "hash")
	if err == nil {
		t.Fatal("TELEBIRR is off for this merchant and must be refused")
	}
}

func TestProcessPublicPayment_NoMethodsEnabledIsRefused(t *testing.T) {
	repo := &MockPaymentRepo{payment: &domain.Payment{ID: uuid.New(), MerchantID: uuid.New(), Status: domain.StateInitiated, Amount: 1000, Currency: "ETB"}}
	orch := NewPaymentOrchestrator(repo, &methodsMerchant{}, &MockCache{}, &MockRiskClient{action: "ALLOW"}, &MockProvider{}, &MockLedger{}, &MockPricing{}, cleared())

	_, err := orch.ProcessPublicPayment(context.Background(), &domain.PublicPaymentRequest{PaymentID: repo.payment.ID, PaymentMethod: "telebirr"})
	if err == nil {
		t.Fatal("hosted checkout must refuse a method the merchant has not enabled")
	}
}

// countingProvider records how often a payment is sent to the provider.
type countingProvider struct {
	MockProvider
	calls int
}

func (p *countingProvider) InitiatePayment(ctx context.Context, paymentID, providerID uuid.UUID, amount int64, currency, env string, payer domain.Payer, scheme string) (domain.ProviderResult, error) {
	p.calls++
	return domain.ProviderResult{Status: "PENDING"}, nil
}

func TestProcessPublicPayment_OnlyUnstartedPaymentsReachTheProvider(t *testing.T) {
	for _, state := range []domain.PaymentState{domain.StatePending, domain.StateProcessing, domain.StateRequiresAction, domain.StateUnknown, domain.StateFailed, domain.StateCancelled, domain.StateExpired} {
		repo := &MockPaymentRepo{payment: &domain.Payment{ID: uuid.New(), MerchantID: uuid.New(), Status: state, Amount: 1000, Currency: "ETB"}}
		prov := &countingProvider{}
		orch := NewPaymentOrchestrator(repo, &methodsMerchant{enabled: []string{"TELEBIRR"}}, &MockCache{}, &MockRiskClient{action: "ALLOW"}, prov, &MockLedger{}, &MockPricing{}, cleared())

		_, err := orch.ProcessPublicPayment(context.Background(), &domain.PublicPaymentRequest{PaymentID: repo.payment.ID, PaymentMethod: "telebirr"})
		if !errors.Is(err, domain.ErrPaymentNotPayable) || prov.calls != 0 {
			t.Errorf("%s: err=%v provider calls=%d; want ErrPaymentNotPayable and no call", state, err, prov.calls)
		}
	}
}

// racingRepo loses the optimistic lock, as when a second request started the payment first.
type racingRepo struct{ MockPaymentRepo }

func (r *racingRepo) UpdatePaymentState(ctx context.Context, p *domain.Payment, h *domain.PaymentStateHistory, o *domain.OutboxEvent) error {
	return domain.ErrOptimisticLockFailed
}

func TestProcessPublicPayment_LostRaceDoesNotChargeTwice(t *testing.T) {
	repo := &racingRepo{MockPaymentRepo{payment: &domain.Payment{ID: uuid.New(), MerchantID: uuid.New(), Status: domain.StateInitiated, Amount: 1000, Currency: "ETB"}}}
	prov := &countingProvider{}
	orch := NewPaymentOrchestrator(repo, &methodsMerchant{enabled: []string{"TELEBIRR"}}, &MockCache{}, &MockRiskClient{action: "ALLOW"}, prov, &MockLedger{}, &MockPricing{}, cleared())

	_, err := orch.ProcessPublicPayment(context.Background(), &domain.PublicPaymentRequest{PaymentID: repo.payment.ID, PaymentMethod: "telebirr"})
	if !errors.Is(err, domain.ErrPaymentNotPayable) || prov.calls != 0 {
		t.Fatalf("err=%v provider calls=%d; want ErrPaymentNotPayable and no call", err, prov.calls)
	}
}

func TestProcessPublicPayment_CrossBorderUsesTheCorridorMethod(t *testing.T) {
	repo := &MockPaymentRepo{payment: &domain.Payment{ID: uuid.New(), MerchantID: uuid.New(), Status: domain.StateInitiated, Amount: 1000, Currency: "ETB", CorridorID: "c1", PaymentMethod: "telebirr"}}
	prov := &countingProvider{}
	orch := NewPaymentOrchestrator(repo, &methodsMerchant{enabled: []string{"TELEBIRR", "CBE_BIRR"}}, &MockCache{}, &MockRiskClient{action: "ALLOW"}, prov, &MockLedger{}, &MockPricing{}, cleared())

	if _, err := orch.ProcessPublicPayment(context.Background(), &domain.PublicPaymentRequest{PaymentID: repo.payment.ID, PaymentMethod: "cbebirr"}); err == nil || prov.calls != 0 {
		t.Fatalf("another method on a corridor payment: err=%v calls=%d; want refusal", err, prov.calls)
	}
	if _, err := orch.ProcessPublicPayment(context.Background(), &domain.PublicPaymentRequest{PaymentID: repo.payment.ID, PaymentMethod: "telebirr"}); err != nil || prov.calls != 1 {
		t.Fatalf("corridor method: err=%v calls=%d; want one provider call", err, prov.calls)
	}
}

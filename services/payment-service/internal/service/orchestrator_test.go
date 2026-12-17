package service

import (
	"context"
	"errors"
	"payment-gateway/payment-service/internal/domain"
	"testing"
	"time"

	"github.com/google/uuid"
)

// Mocks

type MockPaymentRepo struct {
	payment *domain.Payment
}

func (m *MockPaymentRepo) CreatePaymentWithIdempotency(ctx context.Context, p *domain.Payment, h *domain.PaymentStateHistory, i *domain.IdempotencyKey, payloadHash string) (*domain.Payment, error) {
	m.payment = p
	return p, nil
}
func (m *MockPaymentRepo) UpdatePaymentState(ctx context.Context, p *domain.Payment, h *domain.PaymentStateHistory, o *domain.OutboxEvent) error {
	m.payment = p
	return nil
}
func (m *MockPaymentRepo) GetPaymentLegs(ctx context.Context, paymentID uuid.UUID) ([]domain.PaymentLeg, error) {
	return nil, nil
}

func (m *MockPaymentRepo) GetPaymentByID(ctx context.Context, id uuid.UUID, env string) (*domain.Payment, error) {
	return m.payment, nil
}
func (m *MockPaymentRepo) ListPayments(ctx context.Context, q domain.PaymentQuery) ([]*domain.Payment, error) {
	return nil, nil
}
func (m *MockPaymentRepo) GetPaymentStats(ctx context.Context, merchantID uuid.UUID, environment string, from, to time.Time) (*domain.PaymentStats, error) {
	return &domain.PaymentStats{}, nil
}
func (m *MockPaymentRepo) SucceededVolume(ctx context.Context, merchantID uuid.UUID, environment, currency string, since time.Time) (int64, error) {
	return 0, nil
}
func (m *MockPaymentRepo) GetCorridorPayments(ctx context.Context, environment string, from, to time.Time, limit int) ([]domain.CorridorPayment, bool, error) {
	return nil, false, nil
}
func (m *MockPaymentRepo) GetPaymentStateHistory(ctx context.Context, paymentID uuid.UUID) ([]domain.PaymentStateHistory, error) {
	return nil, nil
}
func (m *MockPaymentRepo) GetPaymentStatuses(context.Context, []uuid.UUID) (map[uuid.UUID]domain.PaymentState, error) {
	return nil, nil
}

func (m *MockPaymentRepo) ForgetMsisdns(context.Context, time.Time) (int64, error) { return 0, nil }

func (m *MockPaymentRepo) GetIdempotencyKey(ctx context.Context, merchantID uuid.UUID, key string) (*domain.IdempotencyKey, error) {
	return nil, nil
}
func (m *MockPaymentRepo) PruneIdempotencyKeys(ctx context.Context, olderThan time.Time) (int64, error) {
	return 0, nil
}
func (m *MockPaymentRepo) GetRefundByKey(context.Context, uuid.UUID, string) (*domain.Refund, error) {
	return nil, nil
}

func (m *MockPaymentRepo) CreateRefundWithIdempotency(ctx context.Context, r *domain.Refund, h *domain.RefundStateHistory, i *domain.IdempotencyKey, payloadHash string, p *domain.Payment) (*domain.Refund, error) {
	return nil, nil
}
func (m *MockPaymentRepo) UpdateRefundState(ctx context.Context, r *domain.Refund, h *domain.RefundStateHistory, o *domain.OutboxEvent) error {
	return nil
}
func (m *MockPaymentRepo) GetRefundByID(ctx context.Context, id uuid.UUID, environment string) (*domain.Refund, error) {
	return nil, nil
}
func (m *MockPaymentRepo) GetRefundsPaginated(ctx context.Context, merchantID uuid.UUID, environment string, paymentID *uuid.UUID, limit int, offset int) ([]*domain.Refund, error) {
	return nil, nil
}
func (m *MockPaymentRepo) CountRefunds(ctx context.Context, merchantID uuid.UUID, environment string, paymentID *uuid.UUID) (int64, error) {
	return 0, nil
}

type MockMerchantClient struct {
	status string
	env    string
}

func (m *MockMerchantClient) ValidateApiKey(ctx context.Context, apiKey string) (bool, uuid.UUID, string, error) {
	env := m.env
	if env == "" {
		env = "sandbox"
	}
	return true, uuid.New(), env, nil
}
func (m *MockMerchantClient) GetMerchantConfig(ctx context.Context, merchantID uuid.UUID) (domain.MerchantConfig, error) {
	return domain.MerchantConfig{EnabledPaymentMethods: []string{"CARD"}}, nil
}
func (m *MockMerchantClient) GetMerchantName(ctx context.Context, merchantID uuid.UUID) (string, error) {
	return "Mock Merchant", nil
}
func (m *MockMerchantClient) GetMerchantProfile(ctx context.Context, merchantID uuid.UUID) (*domain.MerchantProfile, error) {
	st := m.status
	if st == "" {
		st = "ACTIVE"
	}
	return &domain.MerchantProfile{
		ID:        merchantID,
		LegalName: "Mock Merchant",
		Status:    st,
	}, nil
}

type MockCache struct{}

func (m *MockCache) Get(ctx context.Context, merchantID uuid.UUID) (*domain.MerchantConfig, error) {
	return nil, errors.New("miss")
}
func (m *MockCache) Set(ctx context.Context, merchantID uuid.UUID, config domain.MerchantConfig, ttl time.Duration) error {
	return nil
}
func (m *MockCache) Delete(ctx context.Context, merchantID uuid.UUID) error { return nil }

type MockProvider struct{}

func (m *MockProvider) InitiatePayment(ctx context.Context, paymentID, providerID uuid.UUID, amount int64, currency, env string, payer domain.Payer, scheme string) (domain.ProviderResult, error) {
	return domain.ProviderResult{Status: "SUCCESS"}, nil
}
func (m *MockProvider) InitiateRefund(ctx context.Context, refundID, providerID uuid.UUID, amount int64, currency string, originalRef string, env string) (domain.ProviderResult, error) {
	return domain.ProviderResult{Status: "SUCCESS"}, nil
}
func (m *MockProvider) QueryRefundStatus(ctx context.Context, refundID, providerID uuid.UUID, externalRef, env string) (domain.ProviderResult, error) {
	return domain.ProviderResult{Status: "UNKNOWN"}, nil
}

func (m *MockProvider) QueryPaymentStatus(ctx context.Context, paymentID, providerID uuid.UUID, externalRef, env string) (domain.ProviderResult, error) {
	return domain.ProviderResult{Status: "SUCCESS"}, nil
}

type MockLedger struct{}

func (m *MockLedger) RecordJournalEntry(_ context.Context, p domain.DomesticPosting) (string, error) {
	return "SUCCESS", nil
}
func (m *MockLedger) RecordRefundJournalEntry(ctx context.Context, merchantID, refundID, paymentID uuid.UUID, amount int64, currency, env string) (string, error) {
	return "SUCCESS", nil
}
func (m *MockLedger) HoldRefund(context.Context, *domain.Refund) error   { return nil }
func (m *MockLedger) PayRefund(context.Context, *domain.Refund) error    { return nil }
func (m *MockLedger) CancelRefund(context.Context, *domain.Refund) error { return nil }
func (m *MockLedger) ShareRevenue(context.Context, *domain.Payment, []domain.PartnerShare) error {
	return nil
}
func (m *MockLedger) RecordReturnOwed(context.Context, uuid.UUID) error { return nil }
func (m *MockLedger) RecordReturnPaid(context.Context, uuid.UUID) error { return nil }

func (m *MockLedger) RecordCrossBorderEntry(ctx context.Context, p domain.CrossBorderPosting) (int64, error) {
	return p.TargetAmount, nil
}
func (m *MockLedger) GetBalances(ctx context.Context, merchantID uuid.UUID, env string, currency string) ([]domain.AccountBalance, error) {
	return []domain.AccountBalance{
		{AccountGroup: "MERCHANT_PAYABLE", Currency: "ETB", BalanceMinorUnits: 500000},
	}, nil
}
func (m *MockLedger) GetTransactions(ctx context.Context, merchantID uuid.UUID, env string, currency string, limit int, afterCursor string) ([]domain.LedgerTransaction, string, bool, error) {
	return nil, "", false, nil
}

type MockPricing struct{}

func (m *MockPricing) CalculateFee(context.Context, domain.FeeRequest) (*domain.PricingResponse, error) {
	return &domain.PricingResponse{}, nil
}
func (m *MockPricing) EstimateCosts(_ context.Context, legs []domain.LegCost) ([]*domain.LegCost, error) {
	return make([]*domain.LegCost, len(legs)), nil
}
func (m *MockPricing) SplitRevenue(context.Context, string, int64) ([]domain.PartnerShare, error) {
	return nil, nil
}

// Risk Mock where we can control the response
type MockRiskClient struct {
	action      string
	reason      string
	requires3ds bool
	err         error
}

func (m *MockRiskClient) CheckRisk(ctx context.Context, payment *domain.Payment) (string, string, bool, error) {
	return m.action, m.reason, m.requires3ds, m.err
}

// Tests

func TestOrchestrator_Phase22_3DS2_Challenge(t *testing.T) {
	repo := &MockPaymentRepo{}
	risk := &MockRiskClient{
		action:      "CHALLENGE", // Simulating ML trigger
		reason:      "High ML Risk Score",
		requires3ds: true,
		err:         nil,
	}

	orch := NewPaymentOrchestrator(repo, &MockMerchantClient{}, &MockCache{}, risk, &MockProvider{}, &MockLedger{}, &MockPricing{}, cleared())

	req := &domain.PaymentRequest{
		APIKey:        "test-key",
		Amount:        50000, // 500.00
		Currency:      "ETB",
		PaymentMethod: "CARD",
	}

	res, err := orch.ProcessPayment(context.Background(), req, "hash")
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	if res.Status != domain.StateRequiresAction {
		t.Errorf("expected status %s, got %s", domain.StateRequiresAction, res.Status)
	}

	if res.CheckoutURL == "" {
		t.Error("expected CheckoutURL for 3DS2 challenge, got empty")
	}

	// Internal state should be updated
	if repo.payment.Status != domain.StateRequiresAction {
		t.Errorf("expected repo state %s, got %s", domain.StateRequiresAction, repo.payment.Status)
	}
}

func TestOrchestrator_Phase22_Risk_Block(t *testing.T) {
	repo := &MockPaymentRepo{}
	risk := &MockRiskClient{
		action:      "BLOCK",
		reason:      "Fraudulent IP",
		requires3ds: false,
		err:         nil,
	}

	orch := NewPaymentOrchestrator(repo, &MockMerchantClient{}, &MockCache{}, risk, &MockProvider{}, &MockLedger{}, &MockPricing{}, cleared())

	req := &domain.PaymentRequest{
		APIKey:        "test-key",
		Amount:        50000,
		Currency:      "ETB",
		PaymentMethod: "CARD",
	}

	res, err := orch.ProcessPayment(context.Background(), req, "hash")
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	if res.Status != domain.StateFailed {
		t.Errorf("expected status %s, got %s", domain.StateFailed, res.Status)
	}

	if res.Reason != "Risk Block: Fraudulent IP" {
		t.Errorf("unexpected reason: %s", res.Reason)
	}
}

func TestOrchestrator_Phase22_Risk_Allow(t *testing.T) {
	repo := &MockPaymentRepo{}
	risk := &MockRiskClient{
		action:      "ALLOW",
		reason:      "Low Risk",
		requires3ds: false,
		err:         nil,
	}

	orch := NewPaymentOrchestrator(repo, &MockMerchantClient{}, &MockCache{}, risk, &MockProvider{}, &MockLedger{}, &MockPricing{}, cleared())

	req := &domain.PaymentRequest{
		APIKey:        "test-key",
		Amount:        50000,
		Currency:      "ETB",
		PaymentMethod: "CARD",
	}

	res, err := orch.ProcessPayment(context.Background(), req, "hash")
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	if res.Status != domain.StateSucceeded {
		t.Errorf("expected status %s, got %s", domain.StateSucceeded, res.Status)
	}
}

func TestOrchestrator_StaticMerchantQR_CreatePayment(t *testing.T) {
	repo := &MockPaymentRepo{}
	risk := &MockRiskClient{action: "ALLOW", reason: "OK"}
	orch := NewPaymentOrchestrator(repo, &MockMerchantClient{}, &MockCache{}, risk, &MockProvider{}, &MockLedger{}, &MockPricing{}, cleared())

	merchantID := uuid.New()
	profile, err := orch.GetPublicMerchantProfile(context.Background(), merchantID)
	if err != nil {
		t.Fatalf("expected active merchant profile, got error: %v", err)
	}
	if profile.MerchantName != "Mock Merchant" || profile.QRMode != "STATIC_MERCHANT" {
		t.Fatalf("unexpected profile: %+v", profile)
	}

	res, err := orch.CreatePublicMerchantPayment(context.Background(), &domain.PublicMerchantPaymentRequest{
		IdempotencyKey: "qr-idem-1",
		MerchantID:     merchantID,
		Amount:         25000,
		Currency:       "ETB",
		PaymentMethod:  "CARD",
		CustomerNote:   "Table 4",
		IPAddress:      "127.0.0.1",
	}, "payload-hash-1")
	if err != nil {
		t.Fatalf("expected no error creating static QR payment, got %v", err)
	}
	if res.Status != domain.StateInitiated {
		t.Errorf("expected INITIATED status, got %s", res.Status)
	}
	if res.CheckoutURL != "/checkout/"+res.PaymentID.String() {
		t.Errorf("unexpected checkoutUrl: %s", res.CheckoutURL)
	}
}

func TestOrchestrator_StaticMerchantQR_RejectsSuspendedMerchant(t *testing.T) {
	repo := &MockPaymentRepo{}
	risk := &MockRiskClient{action: "ALLOW"}
	orch := NewPaymentOrchestrator(repo, &MockMerchantClient{status: "SUSPENDED"}, &MockCache{}, risk, &MockProvider{}, &MockLedger{}, &MockPricing{}, cleared())

	_, err := orch.GetPublicMerchantProfile(context.Background(), uuid.New())
	if !errors.Is(err, domain.ErrMerchantInactive) {
		t.Fatalf("expected ErrMerchantInactive for suspended merchant, got %v", err)
	}
}

func TestOrchestrator_S3_RefusesMock3DSInLive(t *testing.T) {
	repo := &MockPaymentRepo{}
	risk := &MockRiskClient{action: "CHALLENGE", reason: "High amount", requires3ds: true}
	orch := NewPaymentOrchestrator(repo, &MockMerchantClient{env: "LIVE"}, &MockCache{}, risk, &MockProvider{}, &MockLedger{}, &MockPricing{}, cleared())

	res, err := orch.ProcessPayment(context.Background(), &domain.PaymentRequest{
		APIKey:        "sk_live_test",
		Amount:        100000,
		Currency:      "ETB",
		PaymentMethod: "CARD",
	}, "hash-live-3ds")
	if err != nil {
		t.Fatalf("expected failPayment response without transport error, got %v", err)
	}
	if res.Status != domain.StateFailed {
		t.Errorf("expected LIVE 3DS challenge to fail closed (%s), got %s", domain.StateFailed, res.Status)
	}
	if res.CheckoutURL != "" {
		t.Errorf("LIVE payment must never return a mock-issuer URL, got %q", res.CheckoutURL)
	}
}

func TestOrchestrator_S3_AllowsMock3DSInTest(t *testing.T) {
	repo := &MockPaymentRepo{}
	risk := &MockRiskClient{action: "CHALLENGE", reason: "High amount", requires3ds: true}
	orch := NewPaymentOrchestrator(repo, &MockMerchantClient{env: "TEST"}, &MockCache{}, risk, &MockProvider{}, &MockLedger{}, &MockPricing{}, cleared())

	res, err := orch.ProcessPayment(context.Background(), &domain.PaymentRequest{
		APIKey:        "sk_test_123",
		Amount:        100000,
		Currency:      "ETB",
		PaymentMethod: "CARD",
	}, "hash-test-3ds")
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if res.Status != domain.StateRequiresAction {
		t.Errorf("expected TEST 3DS challenge to return %s, got %s", domain.StateRequiresAction, res.Status)
	}
	if res.CheckoutURL == "" {
		t.Errorf("expected simulated 3DS URL in TEST mode")
	}
}

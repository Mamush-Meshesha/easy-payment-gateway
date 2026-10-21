package tests

import (
	"context"
	"errors"
	"payment-gateway/settlement-service/internal/domain"
	"payment-gateway/settlement-service/internal/service"
	"testing"

	"github.com/google/uuid"
)

// Mock Repo
type mockPayoutRepo struct {
	payouts map[uuid.UUID]*domain.Payout
}

func (m *mockPayoutRepo) CreatePayout(ctx context.Context, payout *domain.Payout) error {
	m.payouts[payout.ID] = payout
	return nil
}

func (m *mockPayoutRepo) GetPayoutByID(ctx context.Context, id uuid.UUID) (*domain.Payout, error) {
	return m.payouts[id], nil
}

func (m *mockPayoutRepo) GetPayoutByIdempotencyKey(ctx context.Context, merchantID uuid.UUID, idempotencyKey string) (*domain.Payout, error) {
	for _, p := range m.payouts {
		if p.MerchantID == merchantID && p.IdempotencyKey == idempotencyKey {
			return p, nil
		}
	}
	return nil, nil
}

func (m *mockPayoutRepo) UpdatePayoutState(ctx context.Context, id uuid.UUID, expectedState domain.PayoutState, newState domain.PayoutState, providerRef *string) error {
	p := m.payouts[id]
	if p.Status != expectedState {
		return errors.New("optimistic lock failure")
	}
	p.Status = newState
	if providerRef != nil {
		p.ProviderReference = *providerRef
	}
	return nil
}

func (m *mockPayoutRepo) GetPayoutsPaginated(ctx context.Context, merchantID uuid.UUID, limit int, offset int) ([]*domain.Payout, error) {
	var res []*domain.Payout
	for _, p := range m.payouts {
		if p.MerchantID == merchantID {
			res = append(res, p)
		}
	}
	return res, nil
}

func (m *mockPayoutRepo) CountPayouts(ctx context.Context, merchantID uuid.UUID) (int64, error) {
	var count int64
	for _, p := range m.payouts {
		if p.MerchantID == merchantID {
			count++
		}
	}
	return count, nil
}

// Mock Ledger
type mockLedger struct {
	reserveError  error
	releaseError  error
	completeError error

	reserved  bool
	released  bool
	completed bool
}

func (m *mockLedger) ReserveFunds(ctx context.Context, merchantID uuid.UUID, currency string, amount int64, referenceID string) error {
	if m.reserveError != nil {
		return m.reserveError
	}
	m.reserved = true
	return nil
}

func (m *mockLedger) ReleaseReservedFunds(ctx context.Context, merchantID uuid.UUID, currency string, amount int64, referenceID string) error {
	if m.releaseError != nil {
		return m.releaseError
	}
	m.released = true
	return nil
}

func (m *mockLedger) CompleteSettlement(ctx context.Context, merchantID uuid.UUID, currency string, amount int64, referenceID string) error {
	if m.completeError != nil {
		return m.completeError
	}
	m.completed = true
	return nil
}

// Mock Merchant
type mockMerchant struct{}

func (m *mockMerchant) GetPayoutDestination(ctx context.Context, merchantID uuid.UUID, currency string) (string, string, error) {
	return "1234567890", "TEST_BANK", nil
}

// Mock Provider
type mockProvider struct {
	result domain.PayoutResult
	err    error
}

func (m *mockProvider) InitiatePayout(ctx context.Context, req domain.PayoutRequest) (domain.PayoutResult, error) {
	return m.result, m.err
}

func (m *mockProvider) GetPayoutStatus(ctx context.Context, reference string) (domain.PayoutResult, error) {
	return m.result, m.err
}

func TestProcessSettlement_Success(t *testing.T) {
	repo := &mockPayoutRepo{payouts: make(map[uuid.UUID]*domain.Payout)}
	ledger := &mockLedger{}
	merchant := &mockMerchant{}
	provider := &mockProvider{
		result: domain.PayoutResult{Status: domain.ProviderStatusSuccess, ProviderReference: "ref-123"},
	}

	svc := service.NewSettlementService(repo, ledger, merchant, provider)

	merchantID := uuid.New()
	payout, err := svc.CreateSettlement(context.Background(), merchantID, "ETB", 1000, "idem-1")
	if err != nil {
		t.Fatal(err)
	}

	err = svc.ProcessSettlement(context.Background(), payout.ID)
	if err != nil {
		t.Fatal(err)
	}

	// Verify Status
	if payout.Status != domain.StateCompleted {
		t.Fatalf("expected COMPLETED, got %s", payout.Status)
	}
	if !ledger.reserved || !ledger.completed || ledger.released {
		t.Fatalf("invalid ledger state: res=%v comp=%v rel=%v", ledger.reserved, ledger.completed, ledger.released)
	}
}

func TestProcessSettlement_Timeout(t *testing.T) {
	repo := &mockPayoutRepo{payouts: make(map[uuid.UUID]*domain.Payout)}
	ledger := &mockLedger{}
	merchant := &mockMerchant{}

	// Timeout Scenario (Network Error)
	provider := &mockProvider{
		err: errors.New("i/o timeout"),
	}

	svc := service.NewSettlementService(repo, ledger, merchant, provider)

	merchantID := uuid.New()
	payout, _ := svc.CreateSettlement(context.Background(), merchantID, "ETB", 1000, "idem-2")

	err := svc.ProcessSettlement(context.Background(), payout.ID)
	if err == nil {
		t.Fatal("expected error on timeout")
	}

	// Strict Rule Check: MUST be UNKNOWN.
	if payout.Status != domain.StateUnknown {
		t.Fatalf("expected UNKNOWN on timeout, got %s", payout.Status)
	}
	// Strict Rule Check: MUST NOT be released!
	if ledger.released {
		t.Fatalf("Ledger funds were released on a timeout! This violates the rules.")
	}
}

func TestProcessSettlement_DefinitiveFailure(t *testing.T) {
	repo := &mockPayoutRepo{payouts: make(map[uuid.UUID]*domain.Payout)}
	ledger := &mockLedger{}
	merchant := &mockMerchant{}

	provider := &mockProvider{
		result: domain.PayoutResult{Status: domain.ProviderStatusFailed, ProviderReference: "ref-fail"},
	}

	svc := service.NewSettlementService(repo, ledger, merchant, provider)

	merchantID := uuid.New()
	payout, _ := svc.CreateSettlement(context.Background(), merchantID, "ETB", 1000, "idem-3")

	err := svc.ProcessSettlement(context.Background(), payout.ID)
	if err != nil {
		t.Fatal(err)
	}

	// Must be RELEASED, and Ledger must have been called to release
	if payout.Status != domain.StateReleased {
		t.Fatalf("expected RELEASED, got %s", payout.Status)
	}
	if !ledger.released {
		t.Fatalf("Ledger funds were not released on definitive failure!")
	}
}

func TestCalculateSettlement_NetPayoutFormula(t *testing.T) {
	repo := &mockPayoutRepo{payouts: make(map[uuid.UUID]*domain.Payout)}
	ledger := &mockLedger{}
	merchant := &mockMerchant{}
	provider := &mockProvider{
		result: domain.PayoutResult{Status: domain.ProviderStatusSuccess, ProviderReference: "ref-calc"},
	}

	svc := service.NewSettlementService(repo, ledger, merchant, provider)
	merchantID := uuid.New()

	// Create 2 completed payouts
	p1, _ := svc.CreateSettlement(context.Background(), merchantID, "ETB", 5000000, "idem-calc-1") // 50,000.00 ETB
	_ = svc.ProcessSettlement(context.Background(), p1.ID)

	p2, _ := svc.CreateSettlement(context.Background(), merchantID, "ETB", 5000000, "idem-calc-2") // 50,000.00 ETB
	_ = svc.ProcessSettlement(context.Background(), p2.ID)

	calc, err := svc.CalculateSettlement(context.Background(), merchantID, "ETB", p1.CreatedAt, p2.CreatedAt, 0.05)
	if err != nil {
		t.Fatalf("CalculateSettlement failed: %v", err)
	}

	// Gross = 100,000.00 ETB (10,000,000 minor units)
	if calc.GrossAmount != 10000000 {
		t.Errorf("expected GrossAmount=10000000, got %d", calc.GrossAmount)
	}

	// 1.5% fee = 150,000 minor units (1,500.00 ETB)
	if calc.GatewayFees != 150000 {
		t.Errorf("expected GatewayFees=150000, got %d", calc.GatewayFees)
	}

	// 5% rolling reserve = 500,000 minor units (5,000.00 ETB)
	if calc.RollingReserve != 500000 {
		t.Errorf("expected RollingReserve=500000, got %d", calc.RollingReserve)
	}

	// Net payout must match: Gross - Fees - Refunds - Disputes - Reserve + Released
	expectedNet := calc.GrossAmount - calc.GatewayFees - calc.Refunds - calc.DisputeHolds - calc.RollingReserve + calc.ReleasedReserves
	if calc.NetPayout != expectedNet {
		t.Errorf("expected NetPayout=%d, got %d", expectedNet, calc.NetPayout)
	}
}

func TestGetAndListPayouts(t *testing.T) {
	repo := &mockPayoutRepo{payouts: make(map[uuid.UUID]*domain.Payout)}
	ledger := &mockLedger{}
	merchant := &mockMerchant{}
	provider := &mockProvider{
		result: domain.PayoutResult{Status: domain.ProviderStatusSuccess, ProviderReference: "ref-get"},
	}

	svc := service.NewSettlementService(repo, ledger, merchant, provider)
	merchantID := uuid.New()

	payout, _ := svc.CreateSettlement(context.Background(), merchantID, "ETB", 75000, "idem-get-1")

	// Get payout
	found, err := svc.GetPayout(context.Background(), payout.ID)
	if err != nil {
		t.Fatalf("GetPayout failed: %v", err)
	}
	if found.ID != payout.ID || found.Amount != 75000 {
		t.Errorf("unexpected payout returned: %+v", found)
	}

	// List payouts
	list, total, err := svc.ListPayouts(context.Background(), merchantID, 10, 0)
	if err != nil {
		t.Fatalf("ListPayouts failed: %v", err)
	}
	if total != 1 || len(list) != 1 {
		t.Errorf("expected 1 payout in list, got count=%d len=%d", total, len(list))
	}
}

func TestGenerateStatement(t *testing.T) {
	repo := &mockPayoutRepo{payouts: make(map[uuid.UUID]*domain.Payout)}
	ledger := &mockLedger{}
	merchant := &mockMerchant{}
	provider := &mockProvider{
		result: domain.PayoutResult{Status: domain.ProviderStatusSuccess, ProviderReference: "ref-stmt"},
	}

	svc := service.NewSettlementService(repo, ledger, merchant, provider)
	merchantID := uuid.New()

	payout, _ := svc.CreateSettlement(context.Background(), merchantID, "ETB", 100000, "idem-stmt-1")
	_ = svc.ProcessSettlement(context.Background(), payout.ID)

	stmt, err := svc.GenerateStatement(context.Background(), payout.ID)
	if err != nil {
		t.Fatalf("GenerateStatement failed: %v", err)
	}

	if stmt.PayoutID != payout.ID {
		t.Errorf("expected PayoutID=%s, got %s", payout.ID, stmt.PayoutID)
	}
	if stmt.GrossAmount != 100000 {
		t.Errorf("expected GrossAmount=100000, got %d", stmt.GrossAmount)
	}
	// Fee = 1.5% of 100000 = 1500
	if stmt.FeeAmount != 1500 {
		t.Errorf("expected FeeAmount=1500, got %d", stmt.FeeAmount)
	}
	// VAT = 15% of 1500 = 225
	if stmt.TaxAmount != 225 {
		t.Errorf("expected TaxAmount=225, got %d", stmt.TaxAmount)
	}
	// Net = 100000 - 1500 - 225 = 98275
	if stmt.NetAmount != 98275 {
		t.Errorf("expected NetAmount=98275, got %d", stmt.NetAmount)
	}
	if stmt.DownloadURL == "" {
		t.Errorf("expected non-empty DownloadURL")
	}
}

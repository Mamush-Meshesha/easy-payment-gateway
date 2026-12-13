package tests

import (
	"context"
	"errors"
	"payment-gateway/settlement-service/internal/domain"
	"payment-gateway/settlement-service/internal/service"
	"sort"
	"testing"
	"time"

	"github.com/google/uuid"
)

// Mock Repo
func (m *mockPayoutRepo) ListEndedPayouts(context.Context, string, time.Time, string, time.Time, int) ([]*domain.Payout, error) {
	return nil, nil
}

type mockPayoutRepo struct {
	payouts  map[uuid.UUID]*domain.Payout
	taxRates []domain.TaxRate
}

func (m *mockPayoutRepo) TaxRateFor(ctx context.Context, country string, on time.Time) (*domain.TaxRate, error) {
	var best *domain.TaxRate
	for i, t := range m.taxRates {
		if t.Country == country && !t.EffectiveFrom.After(on) && (best == nil || t.EffectiveFrom.After(best.EffectiveFrom)) {
			best = &m.taxRates[i]
		}
	}
	return best, nil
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

func (m *mockPayoutRepo) SetPayoutFee(ctx context.Context, id uuid.UUID, fee int64) error {
	m.payouts[id].Fee = fee
	return nil
}

func (m *mockPayoutRepo) HeldForPayments(ctx context.Context, merchantID uuid.UUID, environment, currency string) (int64, error) {
	var total int64
	for _, p := range m.payouts {
		if p.PaymentID != nil && p.Status == domain.StateProcessing {
			total += p.Amount
		}
	}
	return total, nil
}

func (m *mockPayoutRepo) GetPaymentPayout(ctx context.Context, paymentID uuid.UUID, attempt int32) (*domain.Payout, error) {
	for _, p := range m.payouts {
		if p.PaymentID != nil && *p.PaymentID == paymentID && p.PaymentAttempt == attempt {
			return p, nil
		}
	}
	return nil, nil
}

func (m *mockPayoutRepo) ListNewPaymentPayouts(ctx context.Context, after uuid.UUID, limit int) ([]*domain.Payout, error) {
	var out []*domain.Payout
	for _, p := range m.payouts {
		if p.PaymentID != nil && p.Status == domain.StateCreated && p.ID.String() > after.String() {
			out = append(out, p)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID.String() < out[j].ID.String() })
	return out[:min(len(out), limit)], nil
}

func (m *mockPayoutRepo) ListUnreportedPayouts(ctx context.Context, after uuid.UUID, limit int) ([]*domain.Payout, error) {
	var out []*domain.Payout
	for _, p := range m.payouts {
		if p.PaymentID != nil && p.Status != domain.StateCreated && p.ReportedState != p.Status && p.ID.String() > after.String() {
			out = append(out, p)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID.String() < out[j].ID.String() })
	return out[:min(len(out), limit)], nil
}

func (m *mockPayoutRepo) SetReportedState(ctx context.Context, id uuid.UUID, state domain.PayoutState) error {
	m.payouts[id].ReportedState = state
	return nil
}

func (m *mockPayoutRepo) SetPayoutRail(ctx context.Context, id uuid.UUID, rail string) error {
	p, ok := m.payouts[id]
	if !ok || p.Status != domain.StateSubmitting {
		return errors.New("payout is not being submitted")
	}
	p.Rail = rail
	return nil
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
	statement domain.LedgerStatement
	envs      []string // environment of every ledger call
}

func (m *mockLedger) ReserveFunds(ctx context.Context, merchantID uuid.UUID, environment, currency string, amount int64, referenceID string) error {
	m.envs = append(m.envs, environment)
	if m.reserveError != nil {
		return m.reserveError
	}
	m.reserved = true
	return nil
}

func (m *mockLedger) ReleaseReservedFunds(ctx context.Context, merchantID uuid.UUID, environment, currency string, amount int64, referenceID string) error {
	m.envs = append(m.envs, environment)
	if m.releaseError != nil {
		return m.releaseError
	}
	m.released = true
	return nil
}

func (m *mockLedger) CompleteSettlement(ctx context.Context, merchantID uuid.UUID, environment, currency string, amount int64, referenceID string) error {
	m.envs = append(m.envs, environment)
	if m.completeError != nil {
		return m.completeError
	}
	m.completed = true
	return nil
}

func (m *mockPayoutRepo) ListPayoutsToResolve(ctx context.Context, states []domain.PayoutState, notBefore, notAfter time.Time, after uuid.UUID, limit int) ([]*domain.Payout, error) {
	var res []*domain.Payout
	for _, p := range m.payouts {
		for _, s := range states {
			if p.Status == s {
				res = append(res, p)
			}
		}
	}
	return res, nil
}

func (m *mockPayoutRepo) ListMerchantPayouts(ctx context.Context, merchantID uuid.UUID, environment string, limit, offset int) ([]*domain.Payout, int64, error) {
	var res []*domain.Payout
	for _, p := range m.payouts {
		if p.MerchantID == merchantID && p.Environment == environment {
			res = append(res, p)
		}
	}
	return res, int64(len(res)), nil
}

// Mock Merchant: a mobile money destination unless dest/err is set; keys maps
// API keys to their merchant and environment.
type mockMerchant struct {
	dest    *domain.PayoutDestination
	err     error
	keys    map[string]apiKey
	country string
}

func (m *mockMerchant) GetMerchantCountry(ctx context.Context, merchantID uuid.UUID) (string, error) {
	return m.country, nil
}

func (m *mockLedger) GetMerchantStatement(ctx context.Context, merchantID uuid.UUID, environment, currency string, from, to time.Time) (*domain.LedgerStatement, error) {
	m.envs = append(m.envs, environment)
	st := m.statement
	return &st, nil
}

type apiKey struct {
	merchant uuid.UUID
	env      string
}

func (m *mockMerchant) ValidateApiKey(ctx context.Context, apiKey string) (uuid.UUID, string, bool, error) {
	if m.err != nil {
		return uuid.Nil, "", false, m.err
	}
	k, ok := m.keys[apiKey]
	return k.merchant, k.env, ok, nil
}

func (m *mockMerchant) GetPayoutDestination(ctx context.Context, merchantID uuid.UUID, currency string) (*domain.PayoutDestination, error) {
	if m.err != nil || m.dest != nil {
		return m.dest, m.err
	}
	return &domain.PayoutDestination{Method: domain.MethodMobileMoney, Country: "KE", ProviderCode: "mpesa", Account: "254711223344"}, nil
}

// Mock Provider: result/err answer the payout; query/queryErr answer status queries.
type mockProvider struct {
	result   domain.PayoutResult
	err      error
	query    domain.PayoutResult
	queryErr error
	lastReq  domain.PayoutRequest
	lastQ    domain.PayoutQuery
}

func (m *mockProvider) InitiatePayout(ctx context.Context, req domain.PayoutRequest) (domain.PayoutResult, error) {
	m.lastReq = req
	return m.result, m.err
}

func (m *mockProvider) GetPayoutStatus(ctx context.Context, q domain.PayoutQuery) (domain.PayoutResult, error) {
	m.lastQ = q
	return m.query, m.queryErr
}

func TestProcessSettlement_Success(t *testing.T) {
	repo := &mockPayoutRepo{payouts: make(map[uuid.UUID]*domain.Payout)}
	ledger := &mockLedger{}
	merchant := &mockMerchant{}
	provider := &mockProvider{
		result: domain.PayoutResult{Status: domain.ProviderStatusSuccess, ProviderReference: "ref-123"},
	}

	svc := service.NewSettlementService(repo, ledger, merchant, provider, "TEST")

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
	// The ledger must move the payout's environment's money (TEST here), not LIVE.
	for _, env := range ledger.envs {
		if env != "TEST" {
			t.Fatalf("ledger called with environment %q, want TEST: %v", env, ledger.envs)
		}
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

	svc := service.NewSettlementService(repo, ledger, merchant, provider, "TEST")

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

	svc := service.NewSettlementService(repo, ledger, merchant, provider, "TEST")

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

func TestGetAndListPayouts(t *testing.T) {
	repo := &mockPayoutRepo{payouts: make(map[uuid.UUID]*domain.Payout)}
	ledger := &mockLedger{}
	merchant := &mockMerchant{}
	provider := &mockProvider{
		result: domain.PayoutResult{Status: domain.ProviderStatusSuccess, ProviderReference: "ref-get"},
	}

	svc := service.NewSettlementService(repo, ledger, merchant, provider, "TEST")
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

// A payout goes to the merchant's destination, and a pending payout is
// completed only when the provider confirms it.
func TestPayout_PendingResolvedByStatusQuery(t *testing.T) {
	repo := &mockPayoutRepo{payouts: make(map[uuid.UUID]*domain.Payout)}
	ledger := &mockLedger{}
	provider := &mockProvider{result: domain.PayoutResult{Status: domain.ProviderStatusPending, ProviderReference: "AG_1"}}
	svc := service.NewSettlementService(repo, ledger, &mockMerchant{}, provider, "LIVE")
	worker := service.NewPayoutStatusWorker(repo, svc)

	payout, err := svc.CreateSettlement(context.Background(), uuid.New(), "KES", 50000, "idem-p1")
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.ProcessSettlement(context.Background(), payout.ID); err != nil {
		t.Fatal(err)
	}
	r := provider.lastReq
	if r.Rail != "mpesa" || r.Account != "254711223344" || r.Country != "KE" || r.Environment != "LIVE" || r.Amount != 50000 {
		t.Fatalf("payout request %+v", r)
	}
	if payout.Status != domain.StateProcessing || payout.ProviderReference != "AG_1" || ledger.completed || ledger.released {
		t.Fatalf("after submit: status=%s ref=%s ledger=%+v", payout.Status, payout.ProviderReference, ledger)
	}

	provider.query = domain.PayoutResult{Status: domain.ProviderStatusPending}
	worker.RunOnce(context.Background())
	if payout.Status != domain.StateProcessing {
		t.Fatalf("still pending: %s", payout.Status)
	}
	if q := provider.lastQ; q.ExternalRef != "AG_1" || q.Rail != "mpesa" || q.ReferenceID != payout.ID.String() {
		t.Fatalf("query %+v", q)
	}

	provider.query = domain.PayoutResult{Status: domain.ProviderStatusSuccess, ProviderReference: "RCPT1"}
	worker.RunOnce(context.Background())
	if payout.Status != domain.StateCompleted || payout.ProviderReference != "RCPT1" || !ledger.completed || ledger.released {
		t.Fatalf("after success: status=%s ref=%s ledger=%+v", payout.Status, payout.ProviderReference, ledger)
	}
}

func TestPayout_FailedResultReleasesFunds(t *testing.T) {
	repo := &mockPayoutRepo{payouts: make(map[uuid.UUID]*domain.Payout)}
	ledger := &mockLedger{}
	provider := &mockProvider{result: domain.PayoutResult{Status: domain.ProviderStatusPending, ProviderReference: "AG_2"}}
	svc := service.NewSettlementService(repo, ledger, &mockMerchant{}, provider, "TEST")
	payout, _ := svc.CreateSettlement(context.Background(), uuid.New(), "KES", 100, "idem-p2")
	svc.ProcessSettlement(context.Background(), payout.ID)

	provider.query = domain.PayoutResult{Status: domain.ProviderStatusFailed}
	if err := svc.ResolvePayout(context.Background(), payout.ID); err != nil {
		t.Fatal(err)
	}
	if payout.Status != domain.StateReleased || !ledger.released || ledger.completed {
		t.Fatalf("status=%s ledger=%+v", payout.Status, ledger)
	}
}

// The provider never got the payout: the money is released, but only when the
// request cannot be on its way any more, or the merchant could be paid twice.
func TestPayout_ThatNeverArrivedIsReleasedLater(t *testing.T) {
	repo := &mockPayoutRepo{payouts: make(map[uuid.UUID]*domain.Payout)}
	ledger := &mockLedger{}
	provider := &mockProvider{err: errors.New("deadline exceeded"), result: domain.PayoutResult{Status: domain.ProviderStatusUnknown}, query: domain.PayoutResult{Status: domain.ProviderStatusNotFound}}
	svc := service.NewSettlementService(repo, ledger, &mockMerchant{}, provider, "TEST")
	payout, _ := svc.CreateSettlement(context.Background(), uuid.New(), "KES", 100, "idem-lost")
	svc.ProcessSettlement(context.Background(), payout.ID)

	payout.UpdatedAt = time.Now().Add(-time.Minute)
	if err := svc.ResolvePayout(context.Background(), payout.ID); err != nil || payout.Status != domain.StateUnknown || ledger.released {
		t.Fatalf("too early: err=%v status=%s", err, payout.Status)
	}
	payout.UpdatedAt = time.Now().Add(-10 * time.Minute)
	if err := svc.ResolvePayout(context.Background(), payout.ID); err != nil || !ledger.released {
		t.Fatalf("err=%v status=%s", err, payout.Status)
	}
}

// A timeout leaves the payout UNKNOWN; a failing status query changes nothing;
// only the provider's answer settles it.
func TestPayout_UnknownStaysReservedUntilProviderAnswers(t *testing.T) {
	repo := &mockPayoutRepo{payouts: make(map[uuid.UUID]*domain.Payout)}
	ledger := &mockLedger{}
	provider := &mockProvider{err: errors.New("deadline exceeded"), result: domain.PayoutResult{Status: domain.ProviderStatusUnknown}}
	svc := service.NewSettlementService(repo, ledger, &mockMerchant{}, provider, "TEST")
	payout, _ := svc.CreateSettlement(context.Background(), uuid.New(), "KES", 100, "idem-p3")
	svc.ProcessSettlement(context.Background(), payout.ID)
	if payout.Status != domain.StateUnknown {
		t.Fatalf("got %s", payout.Status)
	}

	provider.queryErr, provider.query = errors.New("provider-service down"), domain.PayoutResult{Status: domain.ProviderStatusUnknown}
	if err := svc.ResolvePayout(context.Background(), payout.ID); err == nil || payout.Status != domain.StateUnknown || ledger.released {
		t.Fatalf("query error must change nothing: err=%v status=%s", err, payout.Status)
	}

	provider.queryErr, provider.query = nil, domain.PayoutResult{Status: domain.ProviderStatusSuccess, ProviderReference: "RCPT9"}
	if err := svc.ResolvePayout(context.Background(), payout.ID); err != nil || payout.Status != domain.StateCompleted || !ledger.completed {
		t.Fatalf("err=%v status=%s", err, payout.Status)
	}
}

// Without a usable destination nothing is created or reserved.
func TestCreateSettlement_NeedsUsableDestination(t *testing.T) {
	for name, m := range map[string]*mockMerchant{
		"none":       {err: errors.New("NOT_FOUND")},
		"bank LIVE":  {dest: &domain.PayoutDestination{Method: domain.MethodBank, Country: "KE", ProviderCode: "bank_ke", Account: "0110123451", Bank: "KCB"}},
		"incomplete": {dest: &domain.PayoutDestination{Method: domain.MethodMobileMoney, Country: "KE", Account: "254711223344"}},
	} {
		repo := &mockPayoutRepo{payouts: make(map[uuid.UUID]*domain.Payout)}
		ledger := &mockLedger{}
		svc := service.NewSettlementService(repo, ledger, m, &mockProvider{}, "LIVE")
		_, err := svc.CreateSettlement(context.Background(), uuid.New(), "KES", 100, "idem-"+name)
		if !errors.Is(err, service.ErrNoPayoutDestination) || len(repo.payouts) != 0 || ledger.reserved {
			t.Errorf("%s: err=%v payouts=%d", name, err, len(repo.payouts))
		}
	}
}

// Paid but the ledger could not close the reservation: the payout stays
// COMPLETED (the money left) and the error is surfaced.
func TestPayout_LedgerCompletionFailureIsReported(t *testing.T) {
	repo := &mockPayoutRepo{payouts: make(map[uuid.UUID]*domain.Payout)}
	ledger := &mockLedger{completeError: errors.New("ledger down")}
	provider := &mockProvider{result: domain.PayoutResult{Status: domain.ProviderStatusSuccess, ProviderReference: "R"}}
	svc := service.NewSettlementService(repo, ledger, &mockMerchant{}, provider, "TEST")
	payout, _ := svc.CreateSettlement(context.Background(), uuid.New(), "KES", 100, "idem-p5")
	if err := svc.ProcessSettlement(context.Background(), payout.ID); err == nil || payout.Status != domain.StateProcessing {
		t.Fatalf("err=%v status=%s", err, payout.Status)
	}
	// The status worker asks again and closes it once the ledger answers.
	ledger.completeError, provider.query = nil, provider.result
	if err := svc.ResolvePayout(context.Background(), payout.ID); err != nil || payout.Status != domain.StateCompleted || !ledger.completed {
		t.Fatalf("err=%v status=%s", err, payout.Status)
	}
}

func TestCreateSettlement_BankInTest(t *testing.T) {
	repo := &mockPayoutRepo{payouts: make(map[uuid.UUID]*domain.Payout)}
	m := &mockMerchant{dest: &domain.PayoutDestination{Method: domain.MethodBank, Country: "KE", ProviderCode: "bank_ke", Account: "0110123451", Bank: "KCB", AccountName: "Duka Ltd"}}
	provider := &mockProvider{result: domain.PayoutResult{Status: domain.ProviderStatusPending, ProviderReference: "r"}}
	svc := service.NewSettlementService(repo, &mockLedger{}, m, provider, "TEST")
	p, err := svc.CreateSettlement(context.Background(), uuid.New(), "KES", 100, "idem")
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.ProcessSettlement(context.Background(), p.ID); err != nil {
		t.Fatal(err)
	}
	if r := provider.lastReq; r.Method != domain.MethodBank || r.Scheme != "bank_ke" || r.Rail != "" || r.Account != "0110123451" || r.BankCode != "KCB" || r.AccountName != "Duka Ltd" {
		t.Errorf("sent %+v", r)
	}
}

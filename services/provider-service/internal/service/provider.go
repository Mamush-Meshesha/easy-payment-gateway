package service

import (
	"context"
	"errors"
	"fmt"
	"payment-gateway/provider-service/internal/domain"
	"payment-gateway/provider-service/internal/integration"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
)

const (
	minStatusReason = 5
	maxStatusReason = 500
)

type providerServiceImpl struct {
	repo     domain.ProviderRepository
	adapters *integration.Registry
}

// NewProviderService wires the repository and the adapter registry. A nil
// registry means no provider is enabled for LIVE payments (TEST still works).
func NewProviderService(repo domain.ProviderRepository, adapters *integration.Registry) domain.ProviderService {
	if adapters == nil {
		adapters = integration.NewRegistry(nil)
	}
	return &providerServiceImpl{repo: repo, adapters: adapters}
}

func (s *providerServiceImpl) CreateProvider(ctx context.Context, code, name string, capabilities []domain.ProviderCapability) (*domain.Provider, error) {
	if code == "" || name == "" {
		return nil, domain.ErrInvalidInput
	}

	// Check uniqueness
	existing, err := s.repo.GetProviderByCode(ctx, code)
	if err != nil && !errors.Is(err, domain.ErrProviderNotFound) {
		return nil, err
	}
	if existing != nil {
		return nil, domain.ErrProviderAlreadyExists
	}

	providerID := uuid.New()

	// Assign ID to provider and capabilities
	for i := range capabilities {
		capabilities[i].ID = uuid.New()
		capabilities[i].ProviderID = providerID
	}

	provider := &domain.Provider{
		ID:           providerID,
		Code:         code,
		Name:         name,
		Status:       domain.ProviderStatusActive,
		Capabilities: capabilities,
	}

	err = s.repo.CreateProvider(ctx, provider)
	if err != nil {
		return nil, err
	}

	return provider, nil
}

// GetProvider looks a provider up by ID or by code. The database is the only
// source: unknown providers are not found (no hard-coded fallback list).
func (s *providerServiceImpl) GetProvider(ctx context.Context, id string) (*domain.Provider, error) {
	if parsedID, err := uuid.Parse(id); err == nil {
		return s.repo.GetProviderByID(ctx, parsedID)
	}
	return s.repo.GetProviderByCode(ctx, strings.ToLower(id))
}

func (s *providerServiceImpl) ListProviders(ctx context.Context) ([]domain.Provider, error) {
	return s.repo.ListProviders(ctx)
}

// adapterFor resolves a provider and its adapter for the environment. New money
// movement (payments, payouts) needs an ACTIVE provider. Refunds and status
// queries do not: pausing a provider must not strand pending payments or block
// money owed back to payers.
func (s *providerServiceImpl) adapterFor(ctx context.Context, providerID, environment string, needActive bool) (domain.ProviderAdapter, error) {
	if providerID == "" && strings.EqualFold(environment, "TEST") {
		// No rail chosen: the sandbox hub plays the scheme. LIVE money always
		// needs a provider.
		providerID = integration.SandboxHub
	}
	provider, err := s.GetProvider(ctx, providerID)
	if err != nil {
		return nil, err
	}
	if needActive && provider.Status != domain.ProviderStatusActive {
		return nil, domain.ErrProviderInactive
	}
	return s.adapters.For(provider.Code, environment)
}

func (s *providerServiceImpl) Serving(code string) (live, sandbox bool) {
	return s.adapters.Serving(code)
}

// SetStatus pauses or resumes a provider, recording why and by whom.
func (s *providerServiceImpl) SetStatus(ctx context.Context, providerID string, to domain.ProviderStatus, reason, actorID string) (*domain.Provider, error) {
	if to != domain.ProviderStatusActive && to != domain.ProviderStatusInactive {
		return nil, domain.ErrInvalidInput
	}
	reason = strings.TrimSpace(reason)
	if n := utf8.RuneCountInString(reason); n < minStatusReason || n > maxStatusReason || actorID == "" {
		return nil, domain.ErrInvalidInput
	}
	provider, err := s.GetProvider(ctx, providerID)
	if err != nil {
		return nil, err
	}
	if provider.Status == to {
		return nil, domain.ErrStatusConflict
	}
	ok, err := s.repo.SetStatus(ctx, provider.ID, domain.StatusChange{From: provider.Status, To: to, Reason: reason, ActorID: actorID, At: time.Now().UTC()})
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, domain.ErrStatusConflict
	}
	return s.repo.GetProviderByID(ctx, provider.ID)
}

// refusal marks a FAILED initiation that another rail may carry out. FAILED means
// the rail moved nothing. Another rail must not be tried when the payee is
// somebody else: it may not check the name, and would pay them.
func refusal(r domain.Result, err error) (domain.Result, error) {
	r.TryAnotherRail = r.Status == domain.StatusFailed &&
		!errors.Is(err, domain.ErrPayeeNameMismatch) && !errors.Is(err, domain.ErrInvalidInput)
	return r, err
}

func (s *providerServiceImpl) Collect(ctx context.Context, providerID string, req domain.CollectRequest) (domain.Result, error) {
	adapter, err := s.adapterFor(ctx, providerID, req.Environment, true)
	if err == nil && !adapter.Capabilities().Supports(domain.OpCollect, req.Currency) {
		err = domain.ErrNotSupported
	}
	if err != nil {
		return refusal(domain.Result{Status: domain.StatusFailed}, err)
	}
	return refusal(adapter.Collect(ctx, req))
}

func (s *providerServiceImpl) Payout(ctx context.Context, providerID string, req domain.PayoutRequest) (domain.Result, error) {
	adapter, err := s.adapterFor(ctx, providerID, req.Environment, true)
	if err == nil && !adapter.Capabilities().Supports(domain.OpPayout, req.Currency) {
		err = domain.ErrNotSupported
	}
	if err == nil {
		err = checkPayee(ctx, adapter, req)
	}
	if err != nil { // nothing was sent
		return refusal(domain.Result{Status: domain.StatusFailed}, err)
	}
	return refusal(adapter.Payout(ctx, req))
}

// checkPayee asks the provider who owns the account, when it can tell and the
// caller named the payee. A failed or negative check stops the payout.
func checkPayee(ctx context.Context, adapter domain.ProviderAdapter, req domain.PayoutRequest) error {
	checker, ok := adapter.(domain.NameChecker)
	if !ok || req.PayeeName == "" || !adapter.Capabilities().Can(domain.OpNameCheck) {
		return nil
	}
	r, err := checker.NameCheck(ctx, domain.NameCheckRequest{
		Destination: req.Payee, Scheme: req.Scheme, Account: req.Account, BankCode: req.BankCode, Name: req.PayeeName,
	})
	if err != nil {
		return fmt.Errorf("name check: %w", err)
	}
	if r.Match != domain.NameMatches && r.Match != domain.NameClose {
		return domain.ErrPayeeNameMismatch
	}
	return nil
}

// VerifyCallback works for a paused provider too: its pending payments must
// still complete. Only LIVE adapters receive callbacks.
func (s *providerServiceImpl) VerifyCallback(ctx context.Context, providerID string, req domain.CallbackRequest) (domain.CallbackEvent, domain.CallbackAck, error) {
	provider, err := s.GetProvider(ctx, providerID)
	if err != nil {
		return domain.CallbackEvent{}, domain.CallbackAck{}, err
	}
	adapter, err := s.adapters.For(provider.Code, "LIVE")
	if err != nil {
		return domain.CallbackEvent{}, domain.CallbackAck{}, err
	}
	ev, err := adapter.VerifyCallback(ctx, req)
	if err != nil {
		return domain.CallbackEvent{}, adapter.CallbackAck(), err
	}
	ev.ProviderID = provider.ID.String()
	return ev, adapter.CallbackAck(), nil
}

func (s *providerServiceImpl) Capabilities(code string) domain.Capabilities {
	return s.adapters.Capabilities(code)
}

func (s *providerServiceImpl) Refund(ctx context.Context, providerID string, req domain.RefundRequest) (domain.Result, error) {
	adapter, err := s.adapterFor(ctx, providerID, req.Environment, false)
	if err != nil {
		return domain.Result{Status: domain.StatusFailed}, err
	}
	return adapter.Refund(ctx, req)
}

func (s *providerServiceImpl) Balance(ctx context.Context, providerID, environment string) ([]domain.Balance, error) {
	adapter, err := s.adapterFor(ctx, providerID, environment, false)
	if err != nil {
		return nil, err
	}
	r, ok := adapter.(domain.BalanceReporter)
	if !ok || !adapter.Capabilities().Can(domain.OpBalance) {
		return nil, fmt.Errorf("%w: balance", domain.ErrNotSupported)
	}
	return r.Balance(ctx)
}

func (s *providerServiceImpl) Statement(ctx context.Context, providerID, environment, currency string, from, to time.Time) (domain.Statement, error) {
	adapter, err := s.adapterFor(ctx, providerID, environment, false)
	if err != nil {
		return domain.Statement{}, err
	}
	r, ok := adapter.(domain.StatementReporter)
	if !ok {
		return domain.Statement{}, fmt.Errorf("%w: statement", domain.ErrNotSupported)
	}
	return r.Statement(ctx, currency, from, to)
}

// QueryStatus never reports FAILED because the provider could not be resolved:
// the original operation may have happened, so that is UNKNOWN.
func (s *providerServiceImpl) QueryStatus(ctx context.Context, providerID string, req domain.QueryRequest) (domain.Result, error) {
	adapter, err := s.adapterFor(ctx, providerID, req.Environment, false)
	if err != nil {
		return domain.Result{Status: domain.StatusUnknown}, err
	}
	return adapter.QueryStatus(ctx, req)
}

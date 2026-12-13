package service

import (
	"context"
	"errors"
	"fmt"
	"log"
	"payment-gateway/settlement-service/internal/domain"
	"strings"
	"time"

	"github.com/google/uuid"
)

type SettlementService interface {
	CreateSettlement(ctx context.Context, merchantID uuid.UUID, currency string, amount int64, idempotencyKey string) (*domain.Payout, error)
	// CreatePaymentPayout and StartPaymentPayout pay a merchant out for a settled cross-border payment.
	CreatePaymentPayout(ctx context.Context, due domain.PayoutDue) error
	StartPaymentPayout(ctx context.Context, p *domain.Payout) error
	ProcessSettlement(ctx context.Context, payoutID uuid.UUID) error
	// ResolvePayout asks the provider about a payout whose outcome is not known
	// yet (PROCESSING, UNKNOWN or stuck in SUBMITTING) and applies a final answer.
	ResolvePayout(ctx context.Context, payoutID uuid.UUID) error
	GetPayout(ctx context.Context, payoutID uuid.UUID) (*domain.Payout, error)
	ListPayouts(ctx context.Context, merchantID uuid.UUID, limit, offset int) ([]*domain.Payout, int64, error)
	// CalculateSettlement reads the merchant's ledger for [periodStart, periodEnd).
	CalculateSettlement(ctx context.Context, merchantID uuid.UUID, currency string, periodStart, periodEnd time.Time) (*domain.SettlementCalculation, error)
	// GenerateStatement is the calculation plus the VAT contained in the fees.
	GenerateStatement(ctx context.Context, merchantID uuid.UUID, currency string, periodStart, periodEnd time.Time) (*domain.SettlementStatement, error)
}

const environmentTest = "TEST"

type SettlementServiceImpl struct {
	repo           domain.PayoutRepository
	ledgerClient   domain.LedgerClient
	merchantClient domain.MerchantClient
	provider       domain.PayoutProvider
	environment    string               // LIVE or TEST: which provider adapters pay out
	rails          domain.RailRouter    // nil: every payout goes to the provider its destination names
	payments       domain.PaymentClient // nil: no cross-border payouts
}

// Option configures optional dependencies.
type Option func(*SettlementServiceImpl)

// WithRails lets routing-service pick the rail of each payout.
func WithRails(r domain.RailRouter) Option {
	return func(s *SettlementServiceImpl) { s.rails = r }
}

// ErrNoPayoutDestination: the merchant has no usable destination for the currency.
var ErrNoPayoutDestination = errors.New("no usable payout destination")

// ErrInvalidPeriod: a settlement period whose start is not before its end.
var ErrInvalidPeriod = errors.New("invalid period")

func NewSettlementService(
	repo domain.PayoutRepository,
	ledger domain.LedgerClient,
	merchant domain.MerchantClient,
	provider domain.PayoutProvider,
	environment string,
	opts ...Option,
) SettlementService {
	s := &SettlementServiceImpl{
		repo:           repo,
		ledgerClient:   ledger,
		merchantClient: merchant,
		provider:       provider,
		environment:    environment,
	}
	for _, opt := range opts {
		opt(s)
	}
	return s
}

// CreateSettlement makes a withdrawal of the merchant's balance, triggered from
// the admin console. Cross-border payments are paid out by the PaymentPayoutWorker instead.
func (s *SettlementServiceImpl) CreateSettlement(ctx context.Context, merchantID uuid.UUID, currency string, amount int64, idempotencyKey string) (*domain.Payout, error) {
	existing, err := s.repo.GetPayoutByIdempotencyKey(ctx, merchantID, idempotencyKey)
	if err != nil {
		return nil, fmt.Errorf("idempotency check failed: %w", err)
	}
	if existing != nil {
		return existing, nil
	}
	if err := s.checkFreeBalance(ctx, merchantID, currency, amount); err != nil {
		return nil, err
	}
	dest, err := s.destination(ctx, merchantID, currency)
	if err != nil {
		return nil, err
	}
	return s.store(ctx, s.newPayout(merchantID, currency, amount, idempotencyKey, dest))
}

// destination returns where the merchant is paid in the currency. Nothing is
// reserved without a complete one.
func (s *SettlementServiceImpl) destination(ctx context.Context, merchantID uuid.UUID, currency string) (*domain.PayoutDestination, error) {
	dest, err := s.merchantClient.GetPayoutDestination(ctx, merchantID, currency)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrNoPayoutDestination, err)
	}
	switch {
	case dest == nil || dest.Account == "" || dest.ProviderCode == "" || dest.Country == "":
		return nil, fmt.Errorf("%w: merchant %s has no complete destination for %s", ErrNoPayoutDestination, merchantID, currency)
	case dest.Method == domain.MethodBank && s.environment != environmentTest && s.rails == nil:
		return nil, fmt.Errorf("%w: LIVE bank payouts need routing-service", ErrNoPayoutDestination)
	case dest.Method != domain.MethodMobileMoney && dest.Method != domain.MethodBank:
		return nil, fmt.Errorf("%w: unsupported method %q", ErrNoPayoutDestination, dest.Method)
	}
	return dest, nil
}

func (s *SettlementServiceImpl) newPayout(merchantID uuid.UUID, currency string, amount int64, idempotencyKey string, dest *domain.PayoutDestination) *domain.Payout {
	return &domain.Payout{
		ID:                 uuid.New(),
		MerchantID:         merchantID,
		Currency:           currency,
		Amount:             amount,
		Status:             domain.StateCreated,
		IdempotencyKey:     idempotencyKey,
		DestinationToken:   dest.Account,
		DestinationName:    dest.AccountName,
		DestinationBank:    dest.Bank,
		DestinationMethod:  dest.Method,
		DestinationCountry: dest.Country,
		ProviderCode:       dest.ProviderCode,
		Environment:        s.environment,
	}
}

// store saves a new payout, or returns the one already saved under its key.
func (s *SettlementServiceImpl) store(ctx context.Context, p *domain.Payout) (*domain.Payout, error) {
	existing, err := s.repo.GetPayoutByIdempotencyKey(ctx, p.MerchantID, p.IdempotencyKey)
	if err != nil {
		return nil, fmt.Errorf("idempotency check failed: %w", err)
	}
	if existing != nil {
		return existing, nil
	}
	if err := s.repo.CreatePayout(ctx, p); err != nil {
		return nil, fmt.Errorf("failed to create payout record: %w", err)
	}
	return p, nil
}

// ProcessSettlement orchestrates the reservation and payout flow safely.
// It ensures "No Silent Fallbacks" and respects Provider timeouts as UNKNOWN.
func (s *SettlementServiceImpl) ProcessSettlement(ctx context.Context, payoutID uuid.UUID) error {
	payout, err := s.repo.GetPayoutByID(ctx, payoutID)
	if err != nil {
		return fmt.Errorf("get payout: %w", err)
	}
	if payout == nil {
		return fmt.Errorf("payout %s not found", payoutID)
	}

	// State Machine execution
	switch payout.Status {
	case domain.StateCreated:
		return s.reserveFunds(ctx, payout)
	case domain.StateFundsReserved:
		return s.submitPayout(ctx, payout)
	case domain.StateReserving, domain.StateReserveUnknown:
		return s.retryReserve(ctx, payout)
	case domain.StateCompleted, domain.StateFailed, domain.StateReleased:
		// Terminal states, do nothing
		return nil
	default:
		return fmt.Errorf("payout %s is in state %s which cannot be processed synchronously", payoutID, payout.Status)
	}
}

func (s *SettlementServiceImpl) reserveFunds(ctx context.Context, payout *domain.Payout) error {
	// Move to RESERVING
	if err := s.repo.UpdatePayoutState(ctx, payout.ID, domain.StateCreated, domain.StateReserving, nil); err != nil {
		return err
	}

	return s.reserveFrom(ctx, payout, domain.StateReserving)
}

// retryReserve settles a payout whose reservation outcome is not known
// (RESERVE_UNKNOWN, or RESERVING left by a crash). The ledger reserve is
// idempotent by payout id, so asking again tells us: reserved (continue),
// refused (nothing held, FAILED) or still unknown (try again later).
func (s *SettlementServiceImpl) retryReserve(ctx context.Context, payout *domain.Payout) error {
	return s.reserveFrom(ctx, payout, payout.Status)
}

func (s *SettlementServiceImpl) reserveFrom(ctx context.Context, payout *domain.Payout, from domain.PayoutState) error {
	err := s.ledgerClient.ReserveFunds(ctx, payout.MerchantID, payout.Environment, payout.Currency, payout.Amount, payout.ID.String())
	switch {
	case errors.Is(err, domain.ErrLedgerRefused):
		// The ledger answered no: nothing is reserved, so failing holds no money.
		if uerr := s.repo.UpdatePayoutState(ctx, payout.ID, from, domain.StateFailed, nil); uerr != nil {
			return fmt.Errorf("ledger refused reservation (%v) and state update failed: %w", err, uerr)
		}
		return fmt.Errorf("ledger reservation refused: %w", err)
	case err != nil:
		// No definite answer: the funds may or may not be held. Never FAILED
		// here; the status worker asks the ledger again.
		if from != domain.StateReserveUnknown {
			if uerr := s.repo.UpdatePayoutState(ctx, payout.ID, from, domain.StateReserveUnknown, nil); uerr != nil {
				return fmt.Errorf("ledger reservation unknown (%v) and state update failed: %w", err, uerr)
			}
		}
		return fmt.Errorf("ledger reservation outcome unknown: %w", err)
	}

	if err := s.repo.UpdatePayoutState(ctx, payout.ID, from, domain.StateFundsReserved, nil); err != nil {
		return err // Funds are reserved; the worker finds the payout in its old state and retries idempotently.
	}
	payout.Status = domain.StateFundsReserved
	return s.submitPayout(ctx, payout)
}

func (s *SettlementServiceImpl) submitPayout(ctx context.Context, payout *domain.Payout) error {
	// Pick the rails first: without an answer the payout waits in FUNDS_RESERVED
	// and the status worker tries again.
	rails, refusal := s.payoutRails(ctx, payout)
	if refusal != nil && !errors.Is(refusal, domain.ErrRailRefused) {
		return fmt.Errorf("payout %s waits for a rail: %w", payout.ID, refusal)
	}

	// Move to SUBMITTING
	if err := s.repo.UpdatePayoutState(ctx, payout.ID, domain.StateFundsReserved, domain.StateSubmitting, nil); err != nil {
		return err
	}
	if refusal != nil {
		log.Printf("[SETTLEMENT] payout %s: %v", payout.ID, refusal)
		return s.applyResult(ctx, payout, domain.StateSubmitting, domain.PayoutResult{Status: domain.ProviderStatusFailed})
	}

	result, err := s.pay(ctx, payout, rails)
	if err != nil && result.Status != domain.ProviderStatusFailed {
		// Strict Rule: A timeout or unknown error from the provider must result in UNKNOWN, NOT FAILED.
		// We do NOT release funds yet; the status worker asks the provider later.
		if uerr := s.repo.UpdatePayoutState(ctx, payout.ID, domain.StateSubmitting, domain.StateUnknown, nil); uerr != nil {
			return fmt.Errorf("provider outcome unknown (%v) and state update failed: %w", err, uerr)
		}
		return fmt.Errorf("provider initiation failed/timed out: %w", err)
	}
	if err != nil {
		log.Printf("[SETTLEMENT] payout %s refused by provider: %v", payout.ID, err)
	}
	return s.applyResult(ctx, payout, domain.StateSubmitting, result)
}

// applyResult moves a payout according to the provider's answer. Only a
// definitive FAILED releases the reserved funds; SUCCESS completes them.
func (s *SettlementServiceImpl) applyResult(ctx context.Context, payout *domain.Payout, from domain.PayoutState, result domain.PayoutResult) error {
	var ref *string
	if result.ProviderReference != "" {
		ref = &result.ProviderReference
	}
	switch result.Status {
	case domain.ProviderStatusSuccess:
		if result.Fee > 0 {
			if err := s.repo.SetPayoutFee(ctx, payout.ID, result.Fee); err != nil {
				return fmt.Errorf("store payout fee: %w", err) // not completed: the status worker asks again
			}
		}
		if err := s.ledgerClient.CompleteSettlement(ctx, payout.MerchantID, payout.Environment, payout.Currency, payout.Amount, payout.ID.String()); err != nil {
			// The money left, so the reservation must be closed. The payout stays
			// open: the status worker asks the provider and books it again.
			log.Printf("[SETTLEMENT] CRITICAL payout %s paid but ledger completion failed: %v", payout.ID, err)
			if from == domain.StateSubmitting {
				if uerr := s.repo.UpdatePayoutState(ctx, payout.ID, from, domain.StateProcessing, ref); uerr != nil {
					log.Printf("[SETTLEMENT] payout %s: %v", payout.ID, uerr)
				}
			}
			return fmt.Errorf("ledger completion failed: %w", err)
		}
		return s.repo.UpdatePayoutState(ctx, payout.ID, from, domain.StateCompleted, ref)

	case domain.ProviderStatusFailed:
		// Definitive Failure - ONLY here can we release funds
		if err := s.repo.UpdatePayoutState(ctx, payout.ID, from, domain.StateReleasing, ref); err != nil {
			return err
		}
		return s.release(ctx, payout)

	default: // PENDING or UNKNOWN: keep waiting for a final answer
		if from == domain.StateSubmitting {
			return s.repo.UpdatePayoutState(ctx, payout.ID, from, domain.StateProcessing, ref)
		}
		return nil
	}
}

// release gives a failed payout's money back to the merchant's balance.
func (s *SettlementServiceImpl) release(ctx context.Context, payout *domain.Payout) error {
	if err := s.ledgerClient.ReleaseReservedFunds(ctx, payout.MerchantID, payout.Environment, payout.Currency, payout.Amount, payout.ID.String()); err != nil {
		return fmt.Errorf("failed to release ledger funds: %w", err) // stays RELEASING: the status worker tries again
	}
	return s.repo.UpdatePayoutState(ctx, payout.ID, domain.StateReleasing, domain.StateReleased, nil)
}

// arriveWithin is longer than any request to a provider lives.
const arriveWithin = 5 * time.Minute

func (s *SettlementServiceImpl) ResolvePayout(ctx context.Context, payoutID uuid.UUID) error {
	payout, err := s.repo.GetPayoutByID(ctx, payoutID)
	if err != nil {
		return fmt.Errorf("get payout: %w", err)
	}
	if payout == nil {
		return fmt.Errorf("payout %s not found", payoutID)
	}
	switch payout.Status {
	case domain.StateReserving, domain.StateReserveUnknown:
		return s.retryReserve(ctx, payout)
	case domain.StateFundsReserved: // interrupted, or no rail could be picked
		return s.submitPayout(ctx, payout)
	case domain.StateReleasing:
		return s.release(ctx, payout)
	case domain.StateProcessing, domain.StateUnknown, domain.StateSubmitting:
	default:
		return nil // nothing to resolve
	}
	result, err := s.provider.GetPayoutStatus(ctx, domain.PayoutQuery{
		ReferenceID: payout.ID.String(), Rail: payout.SentTo(),
		ExternalRef: payout.ProviderReference, Environment: payout.Environment,
	})
	if err != nil && result.Status != domain.ProviderStatusFailed {
		return fmt.Errorf("payout %s status query: %w", payout.ID, err) // still unknown
	}
	// The request was lost on its way. While it may still arrive, that says nothing;
	// afterwards nothing was paid, and the money can be released.
	if result.Status == domain.ProviderStatusNotFound {
		if payout.ProviderReference != "" || time.Since(payout.UpdatedAt) < arriveWithin {
			return nil
		}
		result.Status = domain.ProviderStatusFailed
	}
	if result.Status == domain.ProviderStatusPending || result.Status == domain.ProviderStatusUnknown {
		return nil
	}
	return s.applyResult(ctx, payout, payout.Status, result)
}

func (s *SettlementServiceImpl) GetPayout(ctx context.Context, payoutID uuid.UUID) (*domain.Payout, error) {
	return s.repo.GetPayoutByID(ctx, payoutID)
}

func (s *SettlementServiceImpl) ListPayouts(ctx context.Context, merchantID uuid.UUID, limit, offset int) ([]*domain.Payout, int64, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	if offset < 0 {
		offset = 0
	}
	payouts, err := s.repo.GetPayoutsPaginated(ctx, merchantID, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	count, err := s.repo.CountPayouts(ctx, merchantID)
	if err != nil {
		return nil, 0, err
	}
	return payouts, count, nil
}

// CalculateSettlement reads the merchant's ledger for [periodStart, periodEnd)
// in this service's environment. Every figure comes from posted journal lines;
// nothing is estimated.
func (s *SettlementServiceImpl) CalculateSettlement(ctx context.Context, merchantID uuid.UUID, currency string, periodStart, periodEnd time.Time) (*domain.SettlementCalculation, error) {
	currency = strings.ToUpper(strings.TrimSpace(currency))
	if !periodStart.Before(periodEnd) {
		return nil, fmt.Errorf("%w: period start must be before period end", ErrInvalidPeriod)
	}
	st, err := s.ledgerClient.GetMerchantStatement(ctx, merchantID, s.environment, currency, periodStart, periodEnd)
	if err != nil {
		return nil, err
	}
	return &domain.SettlementCalculation{
		MerchantID: merchantID, Environment: s.environment, Currency: currency,
		PeriodStart: periodStart, PeriodEnd: periodEnd,
		OpeningBalance: st.Opening, PaymentsNet: st.PaymentsNet, PaymentsCount: st.PaymentsCount,
		Fees: st.Fees, GrossPayments: st.PaymentsNet + st.Fees, Refunds: st.Refunds,
		Reserved: st.Reserved, Released: st.Released, Other: st.Other,
		ClosingBalance: st.Closing, PaidOut: st.PaidOut, AvailableToPay: st.Closing,
	}, nil
}

// GenerateStatement adds the VAT contained in the fees, from the tax table for
// the merchant's country on the period's last day. No country or no tax row:
// no statement, never a guessed rate.
func (s *SettlementServiceImpl) GenerateStatement(ctx context.Context, merchantID uuid.UUID, currency string, periodStart, periodEnd time.Time) (*domain.SettlementStatement, error) {
	calc, err := s.CalculateSettlement(ctx, merchantID, currency, periodStart, periodEnd)
	if err != nil {
		return nil, err
	}
	country, err := s.merchantClient.GetMerchantCountry(ctx, merchantID)
	if err != nil {
		return nil, err
	}
	if country == "" {
		return nil, fmt.Errorf("%w: %s", domain.ErrNoMerchantCountry, merchantID)
	}
	lastDay := periodEnd.Add(-time.Nanosecond)
	rate, err := s.repo.TaxRateFor(ctx, country, lastDay)
	if err != nil {
		return nil, fmt.Errorf("tax rate: %w", err)
	}
	if rate == nil {
		return nil, fmt.Errorf("%w for %s on %s", domain.ErrNoTaxRate, country, lastDay.Format("2006-01-02"))
	}
	vat := vatIncluded(calc.Fees, rate.RateBps)
	return &domain.SettlementStatement{
		StatementID: fmt.Sprintf("stmt_%s_%s_%s_%s_%s", merchantID.String()[:8], calc.Currency, calc.Environment,
			periodStart.UTC().Format("20060102T150405Z"), periodEnd.UTC().Format("20060102T150405Z")),
		SettlementCalculation: *calc,
		Country:               country,
		VATRateBps:            rate.RateBps,
		VATInFees:             vat,
		FeesExVAT:             calc.Fees - vat,
		GeneratedAt:           time.Now().UTC(),
	}, nil
}

// vatIncluded is the VAT inside a VAT-inclusive amount, rounded half up:
// amount × bps / (10000 + bps), in integers.
func vatIncluded(amount, bps int64) int64 {
	if amount <= 0 || bps <= 0 {
		return 0
	}
	den := 10000 + bps
	return (amount*bps + den/2) / den
}

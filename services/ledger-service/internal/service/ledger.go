package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"payment-gateway/go-money"
	"payment-gateway/ledger-service/internal/domain"
	"time"

	"github.com/google/uuid"
)

type LedgerServiceImpl struct {
	repo domain.LedgerRepository
}

func NewLedgerService(repo domain.LedgerRepository) domain.LedgerService {
	return &LedgerServiceImpl{repo: repo}
}

func (s *LedgerServiceImpl) RecordTransaction(ctx context.Context, req *domain.RecordEntryRequest) (*domain.JournalEntry, error) {
	// First check idempotency at the service level (repo also checks it in a transaction to prevent race conditions)
	existing, err := s.repo.GetJournalEntryByReference(ctx, req.ReferenceType, req.ReferenceID)
	if err != nil {
		return nil, err
	}
	if existing != nil {
		return existing, nil // Idempotent return
	}

	entryID := uuid.New()

	lines := make([]domain.JournalLine, len(req.Lines))
	for i, lineReq := range req.Lines {
		lines[i] = domain.JournalLine{
			ID:             uuid.New(),
			JournalEntryID: entryID,
			AccountID:      lineReq.AccountID,
			SystemGroup:    lineReq.AccountGroup,
			Holder:         lineReq.Holder,
			Direction:      lineReq.Direction,
			Amount:         lineReq.Amount,
			NoOverdraft:    lineReq.NoOverdraft,
			CreatedAt:      time.Now(),
		}
	}

	entry := &domain.JournalEntry{
		ID:            entryID,
		ReferenceType: req.ReferenceType,
		ReferenceID:   req.ReferenceID,
		Currency:      req.Currency,
		Environment:   req.Environment,
		Lines:         lines,
	}

	if req.ProviderID != nil {
		pid, err := uuid.Parse(*req.ProviderID)
		if err == nil {
			entry.ProviderID = &pid
		}
	}
	if req.ProviderTransactionID != nil {
		entry.ProviderTransactionID = req.ProviderTransactionID
	}

	payload, err := json.Marshal(entry)
	if err != nil {
		return nil, err
	}

	outboxEvent := &domain.OutboxEvent{
		EventID:       uuid.New(),
		EventType:     "ledger.journal.posted",
		AggregateType: "JournalEntry",
		AggregateID:   entryID.String(),
		Payload:       payload,
		Status:        domain.OutboxStatusPending,
	}

	if err := s.repo.RecordJournalEntry(ctx, entry, outboxEvent); err != nil {
		// If error is duplicate posting, try to fetch it again
		if err == domain.ErrDuplicatePosting {
			return s.repo.GetJournalEntryByReference(ctx, req.ReferenceType, req.ReferenceID)
		}
		return nil, err
	}

	return entry, nil
}

func (s *LedgerServiceImpl) GetAccountBalance(ctx context.Context, accountID string) (*domain.Account, error) {
	parsedID, err := uuid.Parse(accountID)
	if err != nil {
		return nil, err
	}
	return s.repo.GetAccountByID(ctx, parsedID)
}

func (s *LedgerServiceImpl) GetJournalEntry(ctx context.Context, refType, refID string) (*domain.JournalEntry, error) {
	return s.repo.GetJournalEntryByReference(ctx, refType, refID)
}

func (s *LedgerServiceImpl) GetJournalEntriesByProviderReferences(ctx context.Context, providerID string, providerTxIDs []string) ([]domain.JournalEntry, error) {
	return s.repo.GetJournalEntriesByProviderReferences(ctx, providerID, providerTxIDs)
}

func (s *LedgerServiceImpl) ReserveFunds(ctx context.Context, merchantID uuid.UUID, environment string, currency string, amount int64, referenceID string) error {
	return s.repo.ReserveFunds(ctx, merchantID, environment, currency, amount, referenceID)
}

func (s *LedgerServiceImpl) ReleaseReservedFunds(ctx context.Context, merchantID uuid.UUID, environment string, currency string, amount int64, originalReferenceID string) error {
	return s.repo.ReleaseReservedFunds(ctx, merchantID, environment, currency, amount, originalReferenceID)
}

func (s *LedgerServiceImpl) CompleteSettlement(ctx context.Context, merchantID uuid.UUID, environment string, currency string, amount int64, originalReferenceID string) error {
	return s.repo.CompleteSettlement(ctx, merchantID, environment, currency, amount, originalReferenceID)
}

func (s *LedgerServiceImpl) GetMerchantStatement(ctx context.Context, merchantID uuid.UUID, environment, currency string, from, to time.Time) (*domain.MerchantStatement, error) {
	if merchantID == uuid.Nil || environment == "" || len(currency) != 3 || !from.Before(to) {
		return nil, domain.ErrInvalidEntry
	}
	return s.repo.GetMerchantStatement(ctx, merchantID, environment, currency, from, to)
}

func (s *LedgerServiceImpl) GetAccountsByMerchant(ctx context.Context, merchantID uuid.UUID, environment string, currency *string) ([]domain.Account, error) {
	return s.repo.GetAccountsByMerchant(ctx, merchantID, environment, currency)
}

func (s *LedgerServiceImpl) GetOrCreateAccount(ctx context.Context, ownerID *uuid.UUID, group string, currency string, environment string) (*domain.Account, error) {
	return s.repo.GetOrCreateAccount(ctx, ownerID, group, currency, environment)
}

func (s *LedgerServiceImpl) GetLedgerEntriesPaginated(ctx context.Context, merchantID uuid.UUID, environment string, currency *string, limit int, after *domain.EntryCursor) ([]domain.JournalEntry, error) {
	return s.repo.GetLedgerEntriesPaginated(ctx, merchantID, environment, currency, limit, after)
}

func (s *LedgerServiceImpl) FreezeAccounts(ctx context.Context, merchantID uuid.UUID) error {
	return s.repo.FreezeAccounts(ctx, merchantID)
}

func (s *LedgerServiceImpl) UnfreezeAccounts(ctx context.Context, merchantID uuid.UUID) error {
	return s.repo.UnfreezeAccounts(ctx, merchantID)
}

// Reference types of the two entries of a cross-border payment (same reference ID).
const (
	RefPayment   = "PAYMENT"    // source currency: provider receivable → fee + FX position
	RefPaymentFX = "PAYMENT_FX" // target currency: FX position → merchant payable
)

// RecordCrossBorder posts a collected cross-border payment as two entries in
// one transaction, each balanced in its own currency:
//
//	source: DR PROVIDER_RECEIVABLE amount / CR PLATFORM_REVENUE fee-tax / CR TAX_PAYABLE tax / CR FX_POSITION amount-fee
//	target: DR FX_POSITION credit / CR merchant MERCHANT_PAYABLE credit
//
// The merchant is credited the locked conversion of what remains after the fee,
// rounded down: credit = floor(targetAmount × (amount − fee) / amount). FX_POSITION
// holds the platform's open position per currency (the FX margin stays there).
// Idempotent on the payment ID.
func (s *LedgerServiceImpl) RecordCrossBorder(ctx context.Context, req *domain.CrossBorderRequest) (*domain.CrossBorderResult, error) {
	if err := validateCrossBorder(req); err != nil {
		return nil, err
	}
	credit := money.AfterFee(req.TargetAmount, req.SourceAmount, req.PlatformFee)
	if credit <= 0 {
		return nil, fmt.Errorf("%w: converted amount after fee is zero", domain.ErrInvalidEntry)
	}

	if done, err := s.existingCrossBorder(ctx, req.PaymentID, credit); done != nil || err != nil {
		return done, err
	}

	merchantAcc, err := s.repo.GetOrCreateAccount(ctx, &req.MerchantID, domain.GroupMerchantPayable, req.TargetCurrency, req.Environment)
	if err != nil {
		return nil, fmt.Errorf("merchant account: %w", err)
	}

	tax := groupLine(domain.GroupTax, domain.DirectionCredit, req.TaxAmount)
	tax.Holder = req.TaxCountry
	source := newEntry(RefPayment, req.PaymentID, req.SourceCurrency, req.Environment, req.ProviderID, req.ProviderTransactionID,
		groupLine(domain.GroupProviderReceivable, domain.DirectionDebit, req.SourceAmount),
		groupLine(domain.GroupPlatformRevenue, domain.DirectionCredit, req.PlatformFee-req.TaxAmount),
		tax,
		groupLine(domain.GroupFXPosition, domain.DirectionCredit, req.SourceAmount-req.PlatformFee),
	)
	target := newEntry(RefPaymentFX, req.PaymentID, req.TargetCurrency, req.Environment, nil, nil,
		groupLine(domain.GroupFXPosition, domain.DirectionDebit, credit),
		domain.JournalLine{AccountID: merchantAcc.ID, Direction: domain.DirectionCredit, Amount: credit},
	)
	sourceEvent, err := postedEvent(source)
	if err != nil {
		return nil, err
	}
	targetEvent, err := postedEvent(target)
	if err != nil {
		return nil, err
	}

	if err := s.repo.RecordJournalEntries(ctx, []*domain.JournalEntry{source, target}, []*domain.OutboxEvent{sourceEvent, targetEvent}); err != nil {
		if errors.Is(err, domain.ErrDuplicatePosting) {
			// A concurrent retry posted it first.
			if done, derr := s.existingCrossBorder(ctx, req.PaymentID, credit); done != nil || derr != nil {
				return done, derr
			}
		}
		return nil, err
	}
	return &domain.CrossBorderResult{Source: source, Target: target, MerchantCredit: credit}, nil
}

func validateCrossBorder(req *domain.CrossBorderRequest) error {
	switch {
	case req.PaymentID == "" || req.MerchantID == uuid.Nil || req.Environment == "":
		return fmt.Errorf("%w: payment, merchant and environment are required", domain.ErrInvalidEntry)
	case len(req.SourceCurrency) != 3 || len(req.TargetCurrency) != 3 || req.SourceCurrency == req.TargetCurrency:
		return fmt.Errorf("%w: two different ISO 4217 currencies are required", domain.ErrInvalidEntry)
	case req.SourceAmount <= 0 || req.TargetAmount <= 0:
		return fmt.Errorf("%w: amounts must be positive", domain.ErrInvalidAmount)
	case req.PlatformFee < 0 || req.PlatformFee >= req.SourceAmount:
		return fmt.Errorf("%w: fee must be at least zero and below the amount", domain.ErrInvalidEntry)
	case req.TaxAmount < 0 || req.TaxAmount > req.PlatformFee || (req.TaxAmount > 0 && req.TaxCountry == ""):
		return fmt.Errorf("%w: tax must be part of the fee and have a country", domain.ErrInvalidEntry)
	}
	return nil
}

// existingCrossBorder returns the earlier posting for a payment, if any. A
// payment posted with different amounts is an error, never a second posting.
func (s *LedgerServiceImpl) existingCrossBorder(ctx context.Context, paymentID string, credit int64) (*domain.CrossBorderResult, error) {
	src, err := s.repo.GetJournalEntryByReference(ctx, RefPayment, paymentID)
	if err != nil || src == nil {
		return nil, err
	}
	tgt, err := s.repo.GetJournalEntryByReference(ctx, RefPaymentFX, paymentID)
	if err != nil {
		return nil, err
	}
	if tgt == nil {
		return nil, fmt.Errorf("%w: payment %s is already posted as a domestic payment", domain.ErrDuplicatePosting, paymentID)
	}
	var posted int64
	for _, l := range tgt.Lines {
		if l.Direction == domain.DirectionCredit {
			posted += l.Amount
		}
	}
	if posted != credit {
		return nil, fmt.Errorf("%w: payment %s was posted with a different amount", domain.ErrDuplicatePosting, paymentID)
	}
	return &domain.CrossBorderResult{Source: src, Target: tgt, MerchantCredit: posted}, nil
}

func groupLine(group string, dir domain.JournalDirection, amount int64) domain.JournalLine {
	return domain.JournalLine{SystemGroup: group, Direction: dir, Amount: amount}
}

func newEntry(refType, refID, currency, env string, providerID, providerTxID *string, lines ...domain.JournalLine) *domain.JournalEntry {
	e := &domain.JournalEntry{ID: uuid.New(), ReferenceType: refType, ReferenceID: refID, Currency: currency, Environment: env,
		ProviderTransactionID: providerTxID}
	if providerID != nil {
		if pid, err := uuid.Parse(*providerID); err == nil {
			e.ProviderID = &pid
		}
	}
	for _, l := range lines {
		if l.Amount == 0 {
			continue // e.g. no platform fee
		}
		e.Lines = append(e.Lines, line(e, l))
	}
	return e
}

// line makes l a new line of entry e.
func line(e *domain.JournalEntry, l domain.JournalLine) domain.JournalLine {
	l.ID, l.JournalEntryID, l.CreatedAt = uuid.New(), e.ID, time.Now()
	return l
}

func postedEvent(e *domain.JournalEntry) (*domain.OutboxEvent, error) {
	payload, err := json.Marshal(e)
	if err != nil {
		return nil, err
	}
	return &domain.OutboxEvent{
		EventID: uuid.New(), EventType: "ledger.journal.posted", AggregateType: "JournalEntry",
		AggregateID: e.ID.String(), Payload: payload, Status: domain.OutboxStatusPending,
	}, nil
}

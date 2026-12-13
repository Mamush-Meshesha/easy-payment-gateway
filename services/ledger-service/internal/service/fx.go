package service

import (
	"context"
	"fmt"
	"strings"

	"payment-gateway/go-money"
	"payment-gateway/ledger-service/internal/domain"

	"github.com/google/uuid"
)

// Reference types of a treasury trade; the reference ID is the trade's.
const (
	RefTradeSold   = "FX_TRADE_SOLD"
	RefTradeBought = "FX_TRADE_BOUGHT"
)

func (s *LedgerServiceImpl) FXPositions(ctx context.Context, environment string) ([]domain.Account, error) {
	return s.repo.GetSystemAccounts(ctx, domain.GroupFXPosition, environment)
}

// RecordFXTrade books an exchange made at a bank, one entry per currency:
//
//	sold:   DR FX_POSITION amount / CR TREASURY_FLOAT amount
//	bought: DR TREASURY_FLOAT amount / CR FX_POSITION amount
//
// That is the opposite of what payments do to FX_POSITION, so the trade closes
// the position they opened.
func (s *LedgerServiceImpl) RecordFXTrade(ctx context.Context, t domain.FXTrade) error {
	t.SoldCurrency, t.BoughtCurrency = strings.ToUpper(strings.TrimSpace(t.SoldCurrency)), strings.ToUpper(strings.TrimSpace(t.BoughtCurrency))
	t.BankReference = strings.TrimSpace(t.BankReference)
	id, err := uuid.Parse(t.ID)
	switch {
	case err != nil:
		return fmt.Errorf("%w: the trade needs a UUID", domain.ErrInvalidEntry)
	case t.Environment != "TEST" && t.Environment != "LIVE":
		return fmt.Errorf("%w: environment must be TEST or LIVE", domain.ErrInvalidEntry)
	case !money.IsSupported(t.SoldCurrency) || !money.IsSupported(t.BoughtCurrency) || t.SoldCurrency == t.BoughtCurrency:
		return fmt.Errorf("%w: two different currencies are required", domain.ErrInvalidEntry)
	case t.SoldAmount <= 0 || t.BoughtAmount <= 0:
		return fmt.Errorf("%w: amounts must be positive", domain.ErrInvalidEntry)
	case t.BankReference == "":
		return fmt.Errorf("%w: the bank's reference is required", domain.ErrInvalidEntry)
	}
	if done, err := s.bookedTrade(ctx, id.String(), t); done || err != nil {
		return err
	}
	return s.postOnce(ctx,
		newEntry(RefTradeSold, id.String(), t.SoldCurrency, t.Environment, nil, &t.BankReference,
			groupLine(domain.GroupFXPosition, domain.DirectionDebit, t.SoldAmount),
			groupLine(domain.GroupTreasuryFloat, domain.DirectionCredit, t.SoldAmount)),
		newEntry(RefTradeBought, id.String(), t.BoughtCurrency, t.Environment, nil, &t.BankReference,
			groupLine(domain.GroupTreasuryFloat, domain.DirectionDebit, t.BoughtAmount),
			groupLine(domain.GroupFXPosition, domain.DirectionCredit, t.BoughtAmount)))
}

// bookedTrade reports whether the trade is booked; with other figures it is an error.
func (s *LedgerServiceImpl) bookedTrade(ctx context.Context, id string, t domain.FXTrade) (bool, error) {
	for refType, want := range map[string]struct {
		currency string
		amount   int64
	}{RefTradeSold: {t.SoldCurrency, t.SoldAmount}, RefTradeBought: {t.BoughtCurrency, t.BoughtAmount}} {
		e, err := s.repo.GetJournalEntryByReference(ctx, refType, id)
		if err != nil || e == nil {
			return false, err
		}
		if e.Currency != want.currency || e.Environment != t.Environment || len(e.Lines) == 0 || e.Lines[0].Amount != want.amount {
			return false, fmt.Errorf("%w: trade %s was booked with other figures", domain.ErrDuplicatePosting, id)
		}
	}
	return true, nil
}

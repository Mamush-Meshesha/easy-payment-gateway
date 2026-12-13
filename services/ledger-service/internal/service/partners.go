package service

import (
	"context"
	"fmt"

	"payment-gateway/go-money"
	"payment-gateway/ledger-service/internal/domain"
)

// RefPartnerStatement is an entry of reconciliation-service; the reference ID is its own.
const RefPartnerStatement = "PARTNER_STATEMENT"

func (s *LedgerServiceImpl) PartnerBalance(ctx context.Context, environment, partner, currency string) (int64, error) {
	return s.repo.GetHolderBalance(ctx, domain.GroupPartnerBalance, partner, currency, environment)
}

// RecordPartnerEntry books one line of a partner's statement, or what was
// decided about one. Repeating it changes nothing.
func (s *LedgerServiceImpl) RecordPartnerEntry(ctx context.Context, p domain.PartnerEntry) error {
	switch {
	case p.ReferenceID == "" || p.Partner == "":
		return fmt.Errorf("%w: the reference and the partner are required", domain.ErrInvalidEntry)
	case p.Environment != "TEST" && p.Environment != "LIVE":
		return fmt.Errorf("%w: environment must be TEST or LIVE", domain.ErrInvalidEntry)
	case !money.IsSupported(p.Currency) || p.Amount <= 0:
		return fmt.Errorf("%w: an amount above 0 and its currency are required", domain.ErrInvalidEntry)
	case !domain.OnStatements(p.Debit) || !domain.OnStatements(p.Credit) || p.Debit == p.Credit:
		return fmt.Errorf("%w: %s to %s cannot be booked from a statement", domain.ErrInvalidEntry, p.Credit, p.Debit)
	}
	debit, credit := groupLine(p.Debit, domain.DirectionDebit, p.Amount), groupLine(p.Credit, domain.DirectionCredit, p.Amount)
	for _, l := range []*domain.JournalLine{&debit, &credit} {
		if l.SystemGroup == domain.GroupPartnerBalance {
			l.Holder = p.Partner
		}
	}
	booked, err := s.repo.GetJournalEntryByReference(ctx, RefPartnerStatement, p.ReferenceID)
	if err != nil {
		return err
	}
	if booked != nil {
		if booked.Currency != p.Currency || booked.Environment != p.Environment || len(booked.Lines) == 0 || booked.Lines[0].Amount != p.Amount {
			return fmt.Errorf("%w: %s was booked with other figures", domain.ErrDuplicatePosting, p.ReferenceID)
		}
		return nil
	}
	return s.postOnce(ctx, newEntry(RefPartnerStatement, p.ReferenceID, p.Currency, p.Environment, nil, nil, debit, credit))
}

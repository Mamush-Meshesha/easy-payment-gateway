package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/google/uuid"

	"payment-gateway/ledger-service/internal/domain"
)

// RefPayablePaid is a bank payment to a partner or a tax office; the reference ID
// is the payment's.
const RefPayablePaid = "PAYABLE_PAID"

func (s *LedgerServiceImpl) Payables(ctx context.Context, environment string) ([]domain.Account, error) {
	return s.repo.GetPayables(ctx, environment)
}

// PayPayable books what was paid from the platform's bank account:
// DR the holder's payable / CR TREASURY_FLOAT. No more than is owed can be paid.
func (s *LedgerServiceImpl) PayPayable(ctx context.Context, p domain.PayablePayment) error {
	p.Currency, p.BankReference = strings.ToUpper(strings.TrimSpace(p.Currency)), strings.TrimSpace(p.BankReference)
	id, err := uuid.Parse(p.ID)
	switch {
	case err != nil:
		return fmt.Errorf("%w: the payment needs a UUID", domain.ErrInvalidEntry)
	case p.Environment != "TEST" && p.Environment != "LIVE":
		return fmt.Errorf("%w: environment must be TEST or LIVE", domain.ErrInvalidEntry)
	case !domain.IsPayable(p.Group) || p.Holder == "":
		return fmt.Errorf("%w: a partner or a tax office is required", domain.ErrInvalidEntry)
	case p.Amount <= 0 || len(p.Currency) != 3:
		return fmt.Errorf("%w: an amount above 0 and its currency are required", domain.ErrInvalidEntry)
	case p.BankReference == "":
		return fmt.Errorf("%w: the bank's reference is required", domain.ErrInvalidEntry)
	}
	booked, err := s.repo.GetJournalEntryByReference(ctx, RefPayablePaid, id.String())
	if err != nil {
		return err
	}
	debit := groupLine(p.Group, domain.DirectionDebit, p.Amount)
	debit.Holder, debit.NoOverdraft = p.Holder, true
	if booked != nil {
		if booked.Currency != p.Currency || booked.Environment != p.Environment || len(booked.Lines) == 0 || booked.Lines[0].Amount != p.Amount {
			return fmt.Errorf("%w: payment %s was booked with other figures", domain.ErrDuplicatePosting, id)
		}
		return nil
	}
	return s.postOnce(ctx, newEntry(RefPayablePaid, id.String(), p.Currency, p.Environment, nil, &p.BankReference,
		debit, groupLine(domain.GroupTreasuryFloat, domain.DirectionCredit, p.Amount)))
}

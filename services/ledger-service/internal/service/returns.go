package service

import (
	"context"
	"errors"
	"fmt"

	"payment-gateway/ledger-service/internal/domain"
)

// Reference types of a payment returned to its payer; the reference ID is the payment's.
const (
	RefReturn     = "RETURN"      // source currency: what the platform now owes the payer
	RefReturnFX   = "RETURN_FX"   // target currency: the merchant's credit taken back
	RefReturnPaid = "RETURN_PAID" // the provider paid the payer
)

// RecordReturnOwed mirrors the payment's two entries, so fee, FX position and
// merchant balance are back where they were. What the collecting provider was
// debited is owed to the payer:
//
//	source: DR FX_POSITION amount-fee / DR PLATFORM_REVENUE fee / CR PAYER_RETURN_PAYABLE amount
//	target: DR merchant MERCHANT_PAYABLE credit / CR FX_POSITION credit
//
// domain.ErrInsufficientFunds: the merchant no longer holds the credit.
func (s *LedgerServiceImpl) RecordReturnOwed(ctx context.Context, paymentID string) error {
	source, err := s.posted(ctx, RefPayment, paymentID)
	if err != nil {
		return err
	}
	target, err := s.posted(ctx, RefPaymentFX, paymentID)
	if err != nil {
		return err
	}
	back := mirror(source, RefReturn)
	for i, l := range source.Lines {
		if l.Direction == domain.DirectionDebit { // the provider's receivable
			back.Lines[i] = line(back, groupLine(domain.GroupPayerReturnPayable, domain.DirectionCredit, l.Amount))
		}
	}
	backFX := mirror(target, RefReturnFX)
	for i := range backFX.Lines {
		backFX.Lines[i].NoOverdraft = backFX.Lines[i].Direction == domain.DirectionDebit
	}
	return s.postOnce(ctx, back, backFX)
}

// RecordReturnPaid clears the debt to the payer once the provider paid it:
// DR PAYER_RETURN_PAYABLE / CR PROVIDER_RECEIVABLE.
func (s *LedgerServiceImpl) RecordReturnPaid(ctx context.Context, paymentID string) error {
	owed, err := s.posted(ctx, RefReturn, paymentID)
	if err != nil {
		return err
	}
	var amount int64
	for _, l := range owed.Lines {
		if l.Direction == domain.DirectionCredit {
			amount += l.Amount
		}
	}
	return s.postOnce(ctx, newEntry(RefReturnPaid, paymentID, owed.Currency, owed.Environment, nil, nil,
		groupLine(domain.GroupPayerReturnPayable, domain.DirectionDebit, amount),
		groupLine(domain.GroupProviderReceivable, domain.DirectionCredit, amount)))
}

func (s *LedgerServiceImpl) posted(ctx context.Context, refType, paymentID string) (*domain.JournalEntry, error) {
	e, err := s.repo.GetJournalEntryByReference(ctx, refType, paymentID)
	if err != nil {
		return nil, err
	}
	if e == nil {
		return nil, fmt.Errorf("%w: %s %s", domain.ErrEntryNotFound, refType, paymentID)
	}
	return e, nil
}

// mirror is the entry with every line the other way round, on the same accounts.
func mirror(e *domain.JournalEntry, refType string) *domain.JournalEntry {
	out := newEntry(refType, e.ReferenceID, e.Currency, e.Environment, nil, nil)
	for _, l := range e.Lines {
		dir := domain.DirectionDebit
		if l.Direction == domain.DirectionDebit {
			dir = domain.DirectionCredit
		}
		out.Lines = append(out.Lines, line(out, domain.JournalLine{AccountID: l.AccountID, Direction: dir, Amount: l.Amount}))
	}
	return out
}

// postOnce posts the entries together; an earlier posting of them counts as done.
func (s *LedgerServiceImpl) postOnce(ctx context.Context, entries ...*domain.JournalEntry) error {
	events := make([]*domain.OutboxEvent, 0, len(entries))
	for _, e := range entries {
		ev, err := postedEvent(e)
		if err != nil {
			return err
		}
		events = append(events, ev)
	}
	err := s.repo.RecordJournalEntries(ctx, entries, events)
	if errors.Is(err, domain.ErrDuplicatePosting) {
		return nil
	}
	return err
}

package domain

import "errors"

var (
	ErrAccountNotFound  = errors.New("account not found")
	ErrAccountInactive  = errors.New("account is inactive")
	ErrCurrencyMismatch = errors.New("currency mismatch between entry and account")
	ErrUnbalancedEntry  = errors.New("journal entry debits must equal credits")
	ErrInvalidAmount    = errors.New("amount must be greater than zero")
	ErrMissingLines     = errors.New("journal entry must have at least one debit and one credit")
	ErrDuplicatePosting = errors.New("journal entry with this reference already exists")
	ErrUnknownGroup     = errors.New("unknown system account group")
	ErrEntryNotFound    = errors.New("journal entry not found")
	ErrInvalidEntry     = errors.New("invalid ledger entry")
	// ErrInsufficientFunds: the source account cannot cover a settlement transfer.
	ErrInsufficientFunds = errors.New("insufficient funds")
	// ErrMissingAccounts: the merchant has no account to move settlement funds from.
	ErrMissingAccounts = errors.New("missing required accounts for transfer")
)

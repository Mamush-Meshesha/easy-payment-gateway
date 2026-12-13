package domain

import (
	"context"
	"time"

	"github.com/google/uuid"
)

type RecordEntryRequest struct {
	ReferenceType         string
	ReferenceID           string
	ProviderID            *string
	ProviderTransactionID *string
	Currency              string
	Environment           string
	Lines                 []RecordLineRequest
}

type RecordLineRequest struct {
	AccountID    uuid.UUID // or AccountGroup
	AccountGroup string    // a system group, resolved per currency
	Holder       string    // for a group with holders
	Direction    JournalDirection
	Amount       int64
	NoOverdraft  bool // see JournalLine
}

// CrossBorderRequest is a collected cross-border payment to post.
type CrossBorderRequest struct {
	PaymentID             string
	MerchantID            uuid.UUID
	Environment           string
	ProviderID            *string
	ProviderTransactionID *string
	SourceCurrency        string
	SourceAmount          int64
	PlatformFee           int64  // with tax
	TaxAmount             int64  // the part of PlatformFee that is tax
	TaxCountry            string // whose tax
	TargetCurrency        string
	TargetAmount          int64 // SourceAmount at the locked rate
	FxLockID              string
}

// PayablePayment is a bank payment to a partner or a tax office.
type PayablePayment struct {
	ID            string
	Environment   string
	Group         string
	Holder        string
	Currency      string
	Amount        int64
	BankReference string
}

// FXTrade is an exchange treasury made at a bank.
type FXTrade struct {
	ID             string
	Environment    string
	SoldCurrency   string
	SoldAmount     int64
	BoughtCurrency string
	BoughtAmount   int64
	BankReference  string
}

// CrossBorderResult is the posting: the source-currency and target-currency entries.
type CrossBorderResult struct {
	Source         *JournalEntry
	Target         *JournalEntry
	MerchantCredit int64
}

// Repository Interface
type LedgerRepository interface {
	RecordJournalEntry(ctx context.Context, entry *JournalEntry, outboxEvent *OutboxEvent) error
	// RecordJournalEntries posts several entries in one transaction: all or none.
	RecordJournalEntries(ctx context.Context, entries []*JournalEntry, outboxEvents []*OutboxEvent) error
	GetJournalEntryByReference(ctx context.Context, refType, refID string) (*JournalEntry, error)
	GetAccountByID(ctx context.Context, id uuid.UUID) (*Account, error)
	GetJournalEntriesByProviderReferences(ctx context.Context, providerID string, providerTxIDs []string) ([]JournalEntry, error)

	ReserveFunds(ctx context.Context, merchantID uuid.UUID, environment string, currency string, amount int64, referenceID string) error
	ReleaseReservedFunds(ctx context.Context, merchantID uuid.UUID, environment string, currency string, amount int64, originalReferenceID string) error
	CompleteSettlement(ctx context.Context, merchantID uuid.UUID, environment string, currency string, amount int64, originalReferenceID string) error

	GetAccountsByMerchant(ctx context.Context, merchantID uuid.UUID, environment string, currency *string) ([]Account, error)
	// GetSystemAccounts returns a platform group's account in every currency.
	GetSystemAccounts(ctx context.Context, group, environment string) ([]Account, error)
	// GetHolderBalance is 0 when the holder has no account yet.
	GetHolderBalance(ctx context.Context, group, holder, currency, environment string) (int64, error)
	// GetPayables returns the accounts of partners and tax offices.
	GetPayables(ctx context.Context, environment string) ([]Account, error)
	GetOrCreateAccount(ctx context.Context, ownerID *uuid.UUID, group string, currency string, environment string) (*Account, error)
	GetLedgerEntriesPaginated(ctx context.Context, merchantID uuid.UUID, environment string, currency *string, limit int, after *EntryCursor) ([]JournalEntry, error)
	FreezeAccounts(ctx context.Context, merchantID uuid.UUID) error
	UnfreezeAccounts(ctx context.Context, merchantID uuid.UUID) error
	// GetMerchantStatement sums the merchant's journal lines in one currency
	// and environment for [from, to).
	GetMerchantStatement(ctx context.Context, merchantID uuid.UUID, environment, currency string, from, to time.Time) (*MerchantStatement, error)
}

// Service Interface
type LedgerService interface {
	RecordTransaction(ctx context.Context, req *RecordEntryRequest) (*JournalEntry, error)
	RecordCrossBorder(ctx context.Context, req *CrossBorderRequest) (*CrossBorderResult, error)
	// FXPositions returns the FX_POSITION account of every currency.
	FXPositions(ctx context.Context, environment string) ([]Account, error)
	RecordFXTrade(ctx context.Context, t FXTrade) error
	// Payables is what is owed to partners and tax offices; PayPayable books
	// a bank payment of it.
	Payables(ctx context.Context, environment string) ([]Account, error)
	PayPayable(ctx context.Context, p PayablePayment) error
	// RecordPartnerEntry books what a partner's statement says; PartnerBalance
	// is our money there.
	RecordPartnerEntry(ctx context.Context, p PartnerEntry) error
	PartnerBalance(ctx context.Context, environment, partner, currency string) (int64, error)
	// RecordReturnOwed and RecordReturnPaid book a payment going back to its payer.
	RecordReturnOwed(ctx context.Context, paymentID string) error
	RecordReturnPaid(ctx context.Context, paymentID string) error
	GetAccountBalance(ctx context.Context, accountID string) (*Account, error)
	GetJournalEntry(ctx context.Context, refType, refID string) (*JournalEntry, error)
	GetJournalEntriesByProviderReferences(ctx context.Context, providerID string, providerTxIDs []string) ([]JournalEntry, error)

	ReserveFunds(ctx context.Context, merchantID uuid.UUID, environment string, currency string, amount int64, referenceID string) error
	ReleaseReservedFunds(ctx context.Context, merchantID uuid.UUID, environment string, currency string, amount int64, originalReferenceID string) error
	CompleteSettlement(ctx context.Context, merchantID uuid.UUID, environment string, currency string, amount int64, originalReferenceID string) error

	GetAccountsByMerchant(ctx context.Context, merchantID uuid.UUID, environment string, currency *string) ([]Account, error)
	GetOrCreateAccount(ctx context.Context, ownerID *uuid.UUID, group string, currency string, environment string) (*Account, error)
	GetLedgerEntriesPaginated(ctx context.Context, merchantID uuid.UUID, environment string, currency *string, limit int, after *EntryCursor) ([]JournalEntry, error)
	FreezeAccounts(ctx context.Context, merchantID uuid.UUID) error
	UnfreezeAccounts(ctx context.Context, merchantID uuid.UUID) error
	// GetMerchantStatement sums the merchant's journal lines in one currency
	// and environment for [from, to).
	GetMerchantStatement(ctx context.Context, merchantID uuid.UUID, environment, currency string, from, to time.Time) (*MerchantStatement, error)
}

// PartnerEntry moves an amount between two groups; see OnStatements.
type PartnerEntry struct {
	ReferenceID, Environment, Partner, Currency string
	Amount                                      int64
	Debit, Credit                               string
}

// MerchantStatement: a merchant's ledger for a period, in minor units of one
// currency. Available balance is the MERCHANT_PAYABLE account, and
// Closing = Opening + PaymentsNet - Refunds - Reserved + Released + Other.
type MerchantStatement struct {
	Opening       int64
	Closing       int64
	PaymentsNet   int64 // credited by PAYMENT / PAYMENT_FX entries
	PaymentsCount int64
	Fees          int64 // PLATFORM_REVENUE and TAX_PAYABLE credited in this currency by the merchant's payment entries
	Refunds       int64 // debited by REFUND entries
	Reserved      int64 // debited by SETTLEMENT_RESERVE (payouts in progress)
	Released      int64 // credited by SETTLEMENT_RELEASE (failed payouts)
	PaidOut       int64 // SETTLEMENT_COMPLETE credits to SETTLED (informational)
	Other         int64 // any other movement of the available balance, signed
}

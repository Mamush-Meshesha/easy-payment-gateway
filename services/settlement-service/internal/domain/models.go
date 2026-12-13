package domain

import (
	"time"

	"github.com/google/uuid"
)

type PayoutState string

const (
	StateCreated       PayoutState = "CREATED"
	StateReserving     PayoutState = "RESERVING"
	StateFundsReserved PayoutState = "FUNDS_RESERVED"
	StateSubmitting    PayoutState = "SUBMITTING"
	StateProcessing    PayoutState = "PROCESSING"
	StateUnknown       PayoutState = "UNKNOWN"
	StateCompleted     PayoutState = "COMPLETED"
	StateFailed        PayoutState = "FAILED"
	StateReleasing     PayoutState = "RELEASING"
	StateReleased      PayoutState = "RELEASED"
)

// StateReserveUnknown: the ledger reserve call failed without a definite
// answer (timeout, network). The worker retries the idempotent reserve.
const StateReserveUnknown PayoutState = "RESERVE_UNKNOWN"

// Payout represents a settlement instruction moving funds to a merchant's bank account.
type Payout struct {
	ID                   uuid.UUID   `json:"id" gorm:"type:uuid;primaryKey"`
	MerchantID           uuid.UUID   `json:"merchantId" gorm:"type:uuid;not null;uniqueIndex:idx_merchant_idemp"`
	Currency             string      `json:"currency" gorm:"type:varchar(3);not null"`
	Amount               int64       `json:"amount" gorm:"not null"`
	Status               PayoutState `json:"status" gorm:"type:varchar(30);not null"`
	IdempotencyKey       string      `json:"idempotencyKey" gorm:"type:varchar(100);not null;uniqueIndex:idx_merchant_idemp"`
	LedgerReservationRef string      `json:"ledgerReservationRef" gorm:"type:varchar(100)"`
	ProviderReference    string      `json:"providerReference" gorm:"type:varchar(100)"`
	DestinationToken     string      `json:"destinationToken" gorm:"type:varchar(255)"` // Tokenized destination reference
	DestinationName      string      `json:"-" gorm:"type:varchar(255)"`                // account holder, checked by the provider when it can
	DestinationBank      string      `json:"destinationBank" gorm:"type:varchar(100)"`
	DestinationMethod    string      `json:"destinationMethod" gorm:"type:varchar(20)"`
	DestinationCountry   string      `json:"destinationCountry" gorm:"type:varchar(2)"`
	ProviderCode         string      `json:"providerCode" gorm:"type:varchar(50)"`
	Rail                 string      `json:"-" gorm:"type:varchar(50)"` // provider the payout was last sent to
	Environment          string      `json:"environment" gorm:"type:varchar(10)"`
	PaymentID            *uuid.UUID  `json:"paymentId,omitempty" gorm:"type:uuid;uniqueIndex:idx_payout_payment_attempt"` // the cross-border payment it pays out; nil for a withdrawal
	PaymentAttempt       int32       `json:"-" gorm:"not null;default:0;uniqueIndex:idx_payout_payment_attempt"`          // 1 for the payment's first payout
	ResolveUntil         *time.Time  `json:"-"`                                                                           // the provider is asked for an outcome until then; nil = the status worker's default
	Fee                  int64       `json:"fee" gorm:"not null;default:0"`                                               // what the rail charged, minor units of Currency
	ReportedState        PayoutState `json:"-" gorm:"type:varchar(30);not null;default:''"`                               // last state payment-service was told
	CreatedAt            time.Time   `json:"createdAt" gorm:"autoCreateTime"`
	UpdatedAt            time.Time   `json:"updatedAt" gorm:"autoUpdateTime;index"`
}

// GoesTo reports whether the payout was made to this destination.
func (p *Payout) GoesTo(d *PayoutDestination) bool {
	return p.DestinationToken == d.Account && p.DestinationName == d.AccountName && p.DestinationBank == d.Bank &&
		p.DestinationMethod == d.Method && p.DestinationCountry == d.Country && p.ProviderCode == d.ProviderCode
}

// SentTo is the provider a payout was sent to. Payouts made before rails were
// stored went to the provider named in the destination.
func (p *Payout) SentTo() string {
	if p.Rail == "" && p.DestinationMethod != MethodBank {
		return p.ProviderCode
	}
	return p.Rail
}

// SettlementCalculation is a merchant's ledger for a period in one currency
// and environment, all in minor units, read from ledger-service. It adds up:
// ClosingBalance = OpeningBalance + PaymentsNet - Refunds - Reserved + Released + Other.
type SettlementCalculation struct {
	MerchantID     uuid.UUID `json:"merchantId"`
	Environment    string    `json:"environment"`
	Currency       string    `json:"currency"`
	PeriodStart    time.Time `json:"periodStart"` // inclusive
	PeriodEnd      time.Time `json:"periodEnd"`   // exclusive
	OpeningBalance int64     `json:"openingBalance"`
	PaymentsNet    int64     `json:"paymentsNet"` // credited to the merchant after fees
	PaymentsCount  int64     `json:"paymentsCount"`
	Fees           int64     `json:"fees"`          // platform fees charged in this currency
	GrossPayments  int64     `json:"grossPayments"` // PaymentsNet + Fees
	Refunds        int64     `json:"refunds"`
	Reserved       int64     `json:"reserved"` // moved to payouts in progress
	Released       int64     `json:"released"` // returned from failed payouts
	Other          int64     `json:"other"`    // other movements (e.g. disputes), signed
	ClosingBalance int64     `json:"closingBalance"`
	PaidOut        int64     `json:"paidOut"`           // payouts completed in the period
	AvailableToPay int64     `json:"availableToPayOut"` // = ClosingBalance
}

// SettlementStatement is a calculation with the VAT contained in the fees.
// Fees are VAT-inclusive (the ledger charges no VAT on top), so
// VATInFees = round(Fees × rate / (10000 + rate)), rate from the tax table for
// the merchant's country on the period's last day.
type SettlementStatement struct {
	StatementID string `json:"statementId"`
	SettlementCalculation
	Country     string    `json:"country"`
	VATRateBps  int64     `json:"vatRateBps"`
	VATInFees   int64     `json:"vatInFees"`
	FeesExVAT   int64     `json:"feesExVat"`
	GeneratedAt time.Time `json:"generatedAt"`
}

// TaxRate is one row of the VAT table: the rate (basis points) charged on
// platform fees for merchants in Country from EffectiveFrom on.
type TaxRate struct {
	Country       string    `json:"country" gorm:"type:varchar(2);primaryKey"`
	EffectiveFrom time.Time `json:"effectiveFrom" gorm:"type:date;primaryKey"`
	RateBps       int64     `json:"rateBps" gorm:"not null;check:rate_bps >= 0 AND rate_bps <= 10000"`
}

// LedgerStatement is ledger-service's sum of a merchant's journal for a period.
type LedgerStatement struct {
	Opening, Closing, PaymentsNet, PaymentsCount, Fees int64
	Refunds, Reserved, Released, PaidOut, Other        int64
}

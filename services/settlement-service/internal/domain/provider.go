package domain

import (
	"context"
	"errors"
	"time"
)

type PayoutResultStatus string

const (
	ProviderStatusSuccess PayoutResultStatus = "SUCCESS"
	ProviderStatusPending PayoutResultStatus = "PENDING"
	ProviderStatusFailed  PayoutResultStatus = "FAILED"
	ProviderStatusUnknown PayoutResultStatus = "UNKNOWN"
	// ProviderStatusNotFound answers a query only: the provider is certain that
	// our reference never reached it.
	ProviderStatusNotFound PayoutResultStatus = "NOT_FOUND"
)

// Payout destination methods. A LIVE bank payout needs a certified rail of the
// bank scheme.
const (
	MethodMobileMoney = "MOBILE_MONEY"
	MethodBank        = "BANK"
)

type PayoutRequest struct {
	ReferenceID string
	Amount      int64
	Currency    string
	Environment string // LIVE or TEST
	Method      string // MOBILE_MONEY or BANK
	Rail        string // provider that pays out; empty only in TEST, where provider-service plays the scheme
	Scheme      string // scheme of routing-service's catalog, e.g. mtn_momo_gh or bank_ke; empty when not known
	Country     string // ISO 3166-1 alpha-2 of the payee account
	Account     string // payee MSISDN, or bank account number or IBAN
	BankCode    string // BANK only
	AccountName string // expected holder; the provider refuses the payout if it belongs to somebody else
}

type PayoutQuery struct {
	ReferenceID string
	Rail        string // the provider the payout was sent to
	ExternalRef string // provider's reference from the payout call
	Environment string
}

type PayoutResult struct {
	Status            PayoutResultStatus
	ProviderReference string
	Fee               int64 // what the rail charged, minor units of the payout currency; 0 if not reported
	// TryAnotherRail: FAILED with nothing sent; another rail may pay it out.
	TryAnotherRail bool
}

type PayoutProvider interface {
	// An error means the outcome is unknown (the payout may have been sent).
	InitiatePayout(ctx context.Context, req PayoutRequest) (PayoutResult, error)
	// GetPayoutStatus asks the provider about a payout already sent.
	GetPayoutStatus(ctx context.Context, q PayoutQuery) (PayoutResult, error)
}

// Rails are the provider codes to try, best first, and the scheme they pay for.
type Rails struct {
	Scheme string
	Codes  []string
}

var (
	// ErrNoRail: the destination is not in the catalog, or has no certified rail.
	ErrNoRail = errors.New("no rail for this destination")
	// ErrRailRefused: the payout must not be made (method switched off, or
	// amount outside its limits).
	ErrRailRefused = errors.New("payout refused by routing")
)

// RailRouter picks the rails of a payout (routing-service).
type RailRouter interface {
	ResolveRails(ctx context.Context, p *Payout) (*Rails, error)
	// RecordRailResult reports how a rail answered. It does not wait or fail.
	RecordRailResult(ctx context.Context, rail, environment string, ok bool, latency time.Duration)
}

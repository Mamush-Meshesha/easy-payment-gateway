package domain

import (
	"context"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// CallbackRequest is a provider callback exactly as it was received.
type CallbackRequest struct {
	Body    []byte
	Headers http.Header
	Query   url.Values
}

// CallbackEvent is what an authenticated callback says about a payment. The
// caller still compares the paid amount and currency with its own payment.
type CallbackEvent struct {
	ProviderID  string // set by the service: the provider whose key verified the callback
	Ref         string // our payment ID
	Status      string // StatusSuccess, StatusFailed, or StatusPending when it settles nothing
	ExternalRef string // the provider's transaction reference
	PaidAmount  string // major units, exactly as sent; empty when the provider sent none
	Currency    string // empty when the provider does not send it
}

// CallbackAck holds the JSON bodies a provider expects as the answer.
type CallbackAck struct {
	Accepted, Rejected any
}

// Capabilities is what an adapter, as configured, can do. Empty Countries or
// Currencies mean no restriction.
type Capabilities struct {
	Operations []string // Op…
	Schemes    []string // scheme codes of routing-service's catalog
	Countries  []string // ISO 3166-1 alpha-2
	Currencies []string // ISO 4217
	// Async: money operations are accepted as PENDING and finish later.
	Async bool
	// RefundWindowDays is how long after payment a refund is accepted; 0 = not stated by the provider.
	RefundWindowDays int
}

func (c Capabilities) Can(op string) bool { return slices.Contains(c.Operations, op) }

// Supports reports whether op is offered in the currency.
func (c Capabilities) Supports(op, currency string) bool {
	return c.Can(op) && (len(c.Currencies) == 0 || slices.Contains(c.Currencies, strings.ToUpper(currency)))
}

// NameChecker is implemented by adapters that can tell who owns an account.
type NameChecker interface {
	NameCheck(ctx context.Context, req NameCheckRequest) (NameCheckResult, error)
}

type NameCheckRequest struct {
	Destination Party
	Scheme      string
	Account     string // bank accounts, instead of Destination.Msisdn
	BankCode    string
	Name        string // the holder we expect
}

type NameMatch string

const (
	NameMatches NameMatch = "MATCH"
	NameClose   NameMatch = "CLOSE" // part of the name agrees (a missing or extra name)
	NameDiffers NameMatch = "NO_MATCH"
)

type NameCheckResult struct {
	Name  string // as registered at the provider; empty when it only answers yes or no
	Match NameMatch
}

// ResultParser is implemented by adapters whose partner posts the final outcome
// of a payout or refund. ref and op come from the authenticated request. A nil
// result means the post does not settle the operation.
type ResultParser interface {
	ParseResult(op, ref string, body []byte) (*AsyncResult, error)
}

// BalanceReporter is implemented by adapters whose partner holds a prefunded
// float for us. Amounts are minor units.
type BalanceReporter interface {
	Balance(ctx context.Context) ([]Balance, error)
}

// StatementReporter is implemented by adapters whose partner's API lists the
// bookings on our account.
type StatementReporter interface {
	Statement(ctx context.Context, currency string, from, to time.Time) (Statement, error)
}

// Statement is the partner's own record. Amounts are minor units.
type Statement struct {
	Opening, Closing int64
	Lines            []StatementLine
}

type StatementLine struct {
	References []string
	Out        bool // the money left our account
	Amount     int64
	Fee        int64 // taken on top
	At         time.Time
	Text       string
}

type Balance struct {
	Currency string
	Amount   int64
}

// CompareNames is for providers that return the registered name. It ignores
// case, accents, punctuation and word order. Sharing two names but not all is CLOSE.
func CompareNames(expected, registered string) NameMatch {
	a, b := nameWords(expected), nameWords(registered)
	if len(a) == 0 || len(b) == 0 {
		return NameDiffers
	}
	if slices.Equal(a, b) {
		return NameMatches
	}
	shared := 0
	for _, w := range a {
		if slices.Contains(b, w) {
			shared++
		}
	}
	if shared >= 2 {
		return NameClose
	}
	return NameDiffers
}

func nameWords(s string) []string {
	s = strings.Map(func(r rune) rune {
		switch {
		case unicode.Is(unicode.Mn, r), r == '\'', r == '’':
			return -1
		case unicode.IsLetter(r), unicode.IsDigit(r):
			return unicode.ToUpper(r)
		}
		return ' '
	}, norm.NFD.String(s))
	words := strings.Fields(s)
	slices.Sort(words)
	return slices.Compact(words)
}

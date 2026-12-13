package domain

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/google/uuid"
)

type PaymentRequest struct {
	IdempotencyKey    string
	MerchantID        uuid.UUID // Resolved from API Key
	Environment       string    // Resolved from API Key (TEST or LIVE)
	APIKey            string
	MerchantReference string
	Amount            int64
	Currency          string
	CustomerID        string
	IPAddress         string
	PaymentMethod     string
	ProviderID        uuid.UUID
	ReturnURL         string
	CancelURL         string
	PayerPhone        string
	PayerCountry      string
	Payer             PayerDetails
	// Cross-border: the merchant is paid in SettlementCurrency. FxLockID is a
	// quote from GET /fx/quote; without one the current rate is locked.
	SettlementCurrency string
	FxLockID           string
	// QuoteID: a quote from POST /quotes; the payment must have exactly its terms.
	QuoteID uuid.UUID
	// SessionID: the hosted checkout the payer is on; Scheme what they picked there.
	SessionID *uuid.UUID
	Scheme    string
}

type PaymentResponse struct {
	PaymentID   uuid.UUID    `json:"id"`
	Status      PaymentState `json:"status"`
	Reason      string       `json:"reason,omitempty"`
	CheckoutURL string       `json:"checkout_url,omitempty"`
	// When compliance refuses it: why, and which payer details to add.
	Code    string   `json:"code,omitempty"`
	Missing []string `json:"missing,omitempty"`
	// Cross-border only
	SettlementCurrency string `json:"settlementCurrency,omitempty"`
	SettlementAmount   int64  `json:"settlementAmount,omitempty"`
	FxRate             string `json:"fxRate,omitempty"`
}

type RefundRequest struct {
	MaxMerchantAmount int64 // cross-border: the most it may cost the merchant; 0 = any
	IdempotencyKey    string
	PaymentID         uuid.UUID
	Amount            int64
	Reason            string
	APIKey            string
	Environment       string
}

type RefundResponse struct {
	RefundID uuid.UUID   `json:"id"`
	Status   RefundState `json:"status"`
	Reason   string      `json:"reason,omitempty"`
	// Cross-border only: what it costs the merchant, and at which rate.
	MerchantAmount   int64  `json:"merchantAmount,omitempty"`
	MerchantCurrency string `json:"merchantCurrency,omitempty"`
	FxRate           string `json:"fxRate,omitempty"`
}

type PaymentRepository interface {
	GetPaymentLegs(ctx context.Context, paymentID uuid.UUID) ([]PaymentLeg, error)
	CreatePaymentWithIdempotency(ctx context.Context, p *Payment, history *PaymentStateHistory, idem *IdempotencyKey, payloadHash string) (*Payment, error)
	GetPaymentByID(ctx context.Context, id uuid.UUID, environment string) (*Payment, error)
	GetPaymentStatuses(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]PaymentState, error)
	// ForgetMsisdns deletes the phone numbers of payments made before then.
	ForgetMsisdns(ctx context.Context, before time.Time) (int64, error)
	// ListPayments returns up to q.Limit payments, newest first, after q.After.
	ListPayments(ctx context.Context, q PaymentQuery) ([]*Payment, error)
	GetPaymentStateHistory(ctx context.Context, paymentID uuid.UUID) ([]PaymentStateHistory, error)
	// GetPaymentStats aggregates payments created in [from, to); uuid.Nil means all merchants.
	GetPaymentStats(ctx context.Context, merchantID uuid.UUID, environment string, from, to time.Time) (*PaymentStats, error)
	// SucceededVolume sums a merchant's succeeded payments in one currency and
	// environment created since the given time (minor units). Pricing tiers use it.
	SucceededVolume(ctx context.Context, merchantID uuid.UUID, environment, currency string, since time.Time) (int64, error)
	// GetCorridorPayments measures the collected cross-border payments created in
	// [from, to), oldest first; truncated when more than limit were created.
	GetCorridorPayments(ctx context.Context, environment string, from, to time.Time, limit int) (payments []CorridorPayment, truncated bool, err error)
	GetIdempotencyKey(ctx context.Context, merchantID uuid.UUID, key string) (*IdempotencyKey, error)
	PruneIdempotencyKeys(ctx context.Context, olderThan time.Time) (int64, error)
	UpdatePaymentState(ctx context.Context, payment *Payment, history *PaymentStateHistory, outboxEvent *OutboxEvent) error

	// Refund Methods
	CreateRefundWithIdempotency(ctx context.Context, r *Refund, history *RefundStateHistory, idem *IdempotencyKey, payloadHash string, payment *Payment) (*Refund, error)
	// GetRefundByKey returns the refund a merchant made with an idempotency key, or nil.
	GetRefundByKey(ctx context.Context, merchantID uuid.UUID, key string) (*Refund, error)
	GetRefundByID(ctx context.Context, id uuid.UUID, environment string) (*Refund, error)
	UpdateRefundState(ctx context.Context, refund *Refund, history *RefundStateHistory, outboxEvent *OutboxEvent) error
	GetRefundsPaginated(ctx context.Context, merchantID uuid.UUID, environment string, paymentID *uuid.UUID, limit int, offset int) ([]*Refund, error)
	CountRefunds(ctx context.Context, merchantID uuid.UUID, environment string, paymentID *uuid.UUID) (int64, error)
}

// Client abstractions for outbound gRPC calls
type MerchantConfig struct {
	Version               int
	FeeRouting            string
	EnabledPaymentMethods []string
	// CachedAt records when this entry was written to the cache.
	// Used by the orchestrator to enforce a shorter staleness bound
	// for security-relevant fields (e.g. EnabledPaymentMethods).
	CachedAt time.Time
}

type MerchantProfile struct {
	ID        uuid.UUID
	LegalName string
	Status    string

	// DisplayName is the name customers see; PublicName falls back to LegalName.
	DisplayName string
	// LiveEnabled: the business is verified, so LIVE payments are allowed.
	LiveEnabled bool
	// KycTier: how deeply it was verified, 1 to 3; 0 = not verified.
	KycTier int32
	// Country of the business, ISO 3166-1 alpha-2; its taxes are on the fees.
	Country string
	TaxID   string // as given for its verification; may be empty

	DefaultCurrency string
}

type MerchantClient interface {
	ValidateApiKey(ctx context.Context, apiKey string) (isValid bool, merchantID uuid.UUID, env string, err error)
	GetMerchantConfig(ctx context.Context, merchantID uuid.UUID) (config MerchantConfig, err error)
	GetMerchantName(ctx context.Context, merchantID uuid.UUID) (string, error)
	GetMerchantProfile(ctx context.Context, merchantID uuid.UUID) (*MerchantProfile, error)
}

type MerchantConfigCache interface {
	Get(ctx context.Context, merchantID uuid.UUID) (*MerchantConfig, error)
	Set(ctx context.Context, merchantID uuid.UUID, config MerchantConfig, ttl time.Duration) error
	// Delete explicitly invalidates the cache entry for a merchant.
	// Used by the Kafka consumer when a config update arrives so the next
	// payment synchronously re-fetches the authoritative value from merchant-service.
	Delete(ctx context.Context, merchantID uuid.UUID) error
}

type RiskClient interface {
	CheckRisk(ctx context.Context, req *Payment) (action string, reason string, requires3ds bool, err error)
}

// ProviderResult is provider-service's answer: Status is SUCCESS, PENDING,
// FAILED or UNKNOWN. A status query can also say NOT_FOUND (see IfNeverArrived).
type ProviderResult struct {
	Status      string
	ExternalRef string // provider's reference for this operation
	Fee         int64  // provider cost in minor units, when reported
	RedirectURL string // hosted page the payer must open (redirect schemes)
	// TryAnotherRail: FAILED before the payer could be debited; another rail may succeed.
	TryAnotherRail bool
}

// IfNeverArrived reads the answer to a status query about a request sent at sentAt.
// NOT_FOUND means the provider is certain that our reference never reached it.
// Once no request can be on its way any more, that is a failure: nothing happened
// there. Not if the provider gave us a reference (known) before.
func (r ProviderResult) IfNeverArrived(sentAt time.Time, known string) ProviderResult {
	if r.Status != "NOT_FOUND" {
		return r
	}
	if known != "" || time.Since(sentAt) < StartWithin {
		return ProviderResult{Status: "UNKNOWN"}
	}
	return ProviderResult{Status: "FAILED"}
}

// FXQuote is a locked exchange rate for one amount.
// FXRequest is a conversion to price and lock.
type FXRequest struct {
	CorridorID  string
	Environment string // whose currency positions it adds to
	Source      string
	Target      string
	Amount      int64          // minor units of Source
	Receive     int64          // instead of Amount: what it must bring, in minor units of Target
	Official    []OfficialRate // Currency and Source of each one needed
}

type FXQuote struct {
	LockID          string    `json:"lockId"`
	SourceCurrency  string    `json:"sourceCurrency"`
	TargetCurrency  string    `json:"targetCurrency"`
	Amount          int64     `json:"amount"`
	Rate            string    `json:"rate"`            // exact decimal: 1 source = rate target
	ConvertedAmount int64     `json:"convertedAmount"` // minor units of TargetCurrency
	SpreadCost      int64     `json:"spreadCost"`      // FX margin, minor units of TargetCurrency
	ExpiresAt       time.Time `json:"expiresAt"`
	// Pivot is set when no source gives the pair itself: the currency it was priced through.
	Pivot         string         `json:"pivot,omitempty"`
	OfficialRates []OfficialRate `json:"officialRates,omitempty"`
}

// Corridor is the route routing-service picked for a cross-border payment.
type Corridor struct {
	ID              string
	CollectProvider string // provider code that collects from the payer
	PayoutProvider  string // provider code that pays the merchant out
	// Recovery limits, see Payment.
	CollectTimeoutMin int32
	PayoutTimeoutMin  int32
	PayoutRetries     int32
	ReturnAfterMin    int32
	// OfficialRates are the official rates a quote on the corridor must carry.
	OfficialRates []OfficialRate
}

// OfficialRate is a central bank's rate, shown next to the payment's own where
// the law of a country on the corridor wants it. It does not change the price.
type OfficialRate struct {
	Currency string `json:"currency"` // whose official rate it is
	Source   string `json:"source"`
	Rate     string `json:"rate,omitempty"` // 1 payer currency = rate merchant currency
}

type CorridorRequest struct {
	MerchantID         uuid.UUID
	PaymentID          uuid.UUID
	PayerCountry       string
	SourceCurrency     string
	SettlementCurrency string
	Amount             int64
	Environment        string // LIVE needs both countries live
	KycTier            int32  // the merchant's; corridors can ask for a minimum on LIVE
	CheckOnly          bool   // a quote: check everything, reserve nothing; without an amount, no limits
}

// RoutingClient talks to routing-service. ResolveCorridor also reserves the
// amount against the corridor's daily limit (idempotent per payment).
type RoutingClient interface {
	ResolveCorridor(ctx context.Context, req CorridorRequest) (*Corridor, error)
	// PayerOptions returns where payers of a merchant can pay from, and how.
	PayerOptions(ctx context.Context, req PayerOptionsRequest) ([]PayerOption, error)
	// ResolveRails returns the rails that can collect an amount, at least one.
	// ErrRailRefused means the payment must not be made.
	ResolveRails(ctx context.Context, req RailRequest) (*Rails, error)
	// RecordRailResult reports how a rail answered. It does not wait or fail.
	RecordRailResult(ctx context.Context, r RailResult)
}

// ErrRailRefused: routing-service refused the payment (method switched off, or
// amount outside the method's limits).
var ErrRailRefused = errors.New("payment refused by routing")

// RailRequest asks for the rails of a collection.
type RailRequest struct {
	Method      string // scheme code or provider code
	ProviderID  string // provider the payment names; empty if none
	Country     string // payer's; optional
	Currency    string
	Amount      int64
	Environment string
}

// Rails are the provider codes to try, best first, and the scheme they collect for.
type Rails struct {
	Scheme string
	Codes  []string
}

// RailResult is how one rail answered a collection.
type RailResult struct {
	Rail, Environment string
	OK                bool
	Latency           time.Duration
}

// FXClient talks to fx-service.
type FXClient interface {
	LockRate(ctx context.Context, req FXRequest) (*FXQuote, error)
	// ConsumeLock binds a lock to one payment; a lock funds one payment only.
	ConsumeLock(ctx context.Context, lockID, corridorID, src, tgt string, amount int64, paymentID uuid.UUID) (*FXQuote, error)
}

type ProviderClient interface {
	// An error means the outcome is unknown (timeout, provider-service down).
	InitiatePayment(ctx context.Context, paymentID uuid.UUID, providerID uuid.UUID, amount int64, currency string, environment string, payer Payer, scheme string) (ProviderResult, error)
	InitiateRefund(ctx context.Context, refundID uuid.UUID, providerID uuid.UUID, amount int64, currency string, originalExternalRef string, environment string) (ProviderResult, error)
	// QueryRefundStatus asks the provider for the final state of a refund.
	QueryRefundStatus(ctx context.Context, refundID uuid.UUID, providerID uuid.UUID, externalRef string, environment string) (ProviderResult, error)
	// QueryPaymentStatus asks the provider for the final state of a collection.
	QueryPaymentStatus(ctx context.Context, paymentID uuid.UUID, providerID uuid.UUID, externalRef string, environment string) (ProviderResult, error)
}

type AccountBalance struct {
	AccountID         string `json:"accountId"`
	AccountType       string `json:"accountType"`
	AccountGroup      string `json:"accountGroup"`
	Currency          string `json:"currency"`
	BalanceMinorUnits int64  `json:"balanceMinorUnits"`
}

type LedgerTransaction struct {
	ID                    string `json:"id"`
	ReferenceType         string `json:"reference_type"`
	ReferenceID           string `json:"reference_id"`
	ProviderID            string `json:"provider_id,omitempty"`
	ProviderTransactionID string `json:"provider_transaction_id,omitempty"`
	Amount                int64  `json:"amount"`
	Currency              string `json:"currency"`
	EffectiveAt           string `json:"effective_at"`
}

// CrossBorderPosting is a collected cross-border payment for the ledger.
type CrossBorderPosting struct {
	PaymentID      uuid.UUID
	MerchantID     uuid.UUID
	Environment    string
	ProviderID     string
	ProviderTxID   string
	SourceCurrency string
	SourceAmount   int64
	PlatformFee    int64 // minor units of SourceCurrency, with tax
	TaxAmount      int64
	TaxCountry     string
	TargetCurrency string
	TargetAmount   int64 // SourceAmount at the locked rate
	FxLockID       string
}

// DomesticPosting is a collected domestic payment for the ledger.
type DomesticPosting struct {
	PaymentID    uuid.UUID
	MerchantID   uuid.UUID
	Environment  string
	ProviderID   string
	ProviderTxID string
	Currency     string
	Amount       int64
	PlatformFee  int64 // with tax
	TaxAmount    int64
	TaxCountry   string
}

type LedgerClient interface {
	// RecordJournalEntry answers COMMITTED or TIMEOUT.
	RecordJournalEntry(ctx context.Context, p DomesticPosting) (status string, err error)
	// ShareRevenue books the partners' parts of a payment's fee, once per payment.
	ShareRevenue(ctx context.Context, p *Payment, parts []PartnerShare) error
	RecordRefundJournalEntry(ctx context.Context, merchantID uuid.UUID, refundID uuid.UUID, paymentID uuid.UUID, amount int64, currency string, environment string) (status string, err error)
	// RecordCrossBorderEntry posts both currencies of a cross-border payment in
	// one ledger transaction and returns what the merchant was credited.
	RecordCrossBorderEntry(ctx context.Context, p CrossBorderPosting) (merchantCredit int64, err error)
	// HoldRefund takes a cross-border refund's cost from the merchant and books the
	// refund as owed to the payer (ErrInsufficientBalance: nothing was posted).
	// PayRefund clears that debt once the provider paid; CancelRefund gives the
	// cost back. All are idempotent by refund.
	HoldRefund(ctx context.Context, r *Refund) error
	PayRefund(ctx context.Context, r *Refund) error
	CancelRefund(ctx context.Context, r *Refund) error
	// RecordReturnOwed takes a payment's credit back from the merchant and books
	// its full amount as owed to the payer; RecordReturnPaid clears that debt.
	RecordReturnOwed(ctx context.Context, paymentID uuid.UUID) error
	RecordReturnPaid(ctx context.Context, paymentID uuid.UUID) error
	GetBalances(ctx context.Context, merchantID uuid.UUID, environment string, currency string) ([]AccountBalance, error)
	GetTransactions(ctx context.Context, merchantID uuid.UUID, environment string, currency string, limit int, afterCursor string) ([]LedgerTransaction, string, bool, error)
}

type WalletBalanceItem struct {
	Currency string `json:"currency"`
	Amount   int64  `json:"amount"` // In minor units
}

type WalletBalanceResponse struct {
	Object      string              `json:"object"`
	Environment string              `json:"environment"`
	MerchantID  uuid.UUID           `json:"merchant_id"`
	Available   []WalletBalanceItem `json:"available"`
	Pending     []WalletBalanceItem `json:"pending"`
}

type WalletTransactionsResponse struct {
	Object     string              `json:"object"`
	Data       []LedgerTransaction `json:"data"`
	HasMore    bool                `json:"has_more"`
	NextCursor string              `json:"next_cursor,omitempty"`
}

type PublicPaymentRequest struct {
	PaymentID     uuid.UUID
	PaymentMethod string
	PhoneNumber   string
	PayerCountry  string
	Payer         PayerDetails
	IPAddress     string
}

type PublicPaymentResponse struct {
	PaymentID   uuid.UUID    `json:"id"`
	Status      PaymentState `json:"status"`
	CheckoutURL string       `json:"checkout_url,omitempty"`
	ReturnURL   string       `json:"return_url,omitempty"`
	CancelURL   string       `json:"cancel_url,omitempty"`
	Message     string       `json:"message,omitempty"`
}

type PublicMerchantProfile struct {
	MerchantID            uuid.UUID `json:"merchantId"`
	MerchantName          string    `json:"merchantName"`
	Status                string    `json:"status"`
	AllowedPaymentMethods []string  `json:"allowedPaymentMethods"`
	DefaultCurrency       string    `json:"defaultCurrency"`
	QRMode                string    `json:"qrMode"`
}

type PublicMerchantPaymentRequest struct {
	IdempotencyKey string
	MerchantID     uuid.UUID
	Amount         int64
	Currency       string
	PaymentMethod  string
	CustomerNote   string
	CustomerID     string
	IPAddress      string
}

type PublicMerchantPaymentResponse struct {
	PaymentID     uuid.UUID    `json:"id"`
	MerchantID    uuid.UUID    `json:"merchantId"`
	MerchantName  string       `json:"merchantName"`
	Amount        int64        `json:"amount"`
	Currency      string       `json:"currency"`
	PaymentMethod string       `json:"paymentMethod"`
	Status        PaymentState `json:"status"`
	CheckoutURL   string       `json:"checkoutUrl"`
}

// CallbackVerifier authenticates a provider callback with the provider's own
// adapter (provider-service). It returns ErrCallbackSignature,
// ErrCallbackMalformed, ErrCallbackProvider or ErrCallbackUnavailable when the
// callback must not be trusted; AckRejected may be set even then.
type CallbackVerifier interface {
	VerifyCallback(ctx context.Context, provider string, body []byte, headers http.Header, rawQuery string) (VerifiedCallback, error)
}

type VerifiedCallback struct {
	ProviderID  string
	Reference   string // our payment ID, as the provider sent it back
	Status      string // SUCCESS or FAILED
	ExternalRef string
	PaidAmount  string
	Currency    string
	// JSON bodies the provider expects as the answer.
	AckAccepted, AckRejected string
}

// ProviderCallback is the outcome a provider reported in a callback whose
// signature (or URL token) has already been verified.
type ProviderCallback struct {
	PaymentID             uuid.UUID
	Status                string // SUCCESS or FAILED
	Provider              string // provider code, for the history
	ProviderID            string // the provider that signed it; must be the one that took the payment
	ProviderTransactionID string
	PaidAmount            string // major units exactly as the provider sent it ("25.00"); required for SUCCESS
	Currency              string // optional: empty when the provider does not send it
}

type PaymentOrchestrator interface {
	ProcessPayment(ctx context.Context, req *PaymentRequest, payloadHash string) (*PaymentResponse, error)
	ProcessPublicPayment(ctx context.Context, req *PublicPaymentRequest) (*PublicPaymentResponse, error)
	// ResolveReview collects a payment held for a compliance check (release) or refuses it.
	ResolveReview(ctx context.Context, paymentID uuid.UUID, release bool) (PaymentState, error)
	GetPublicMerchantProfile(ctx context.Context, merchantID uuid.UUID) (*PublicMerchantProfile, error)
	CreatePublicMerchantPayment(ctx context.Context, req *PublicMerchantPaymentRequest, payloadHash string) (*PublicMerchantPaymentResponse, error)
	ResolvePaymentStatus(ctx context.Context, paymentID uuid.UUID, providerStatus string, providerID string, providerTransactionID string) error
	// ResolveProviderCallback applies an AUTHENTICATED provider callback. A SUCCESS
	// outcome must carry the paid amount, and it must match the stored payment.
	ResolveProviderCallback(ctx context.Context, cb ProviderCallback) error
	// RetryCompletion posts the ledger entry for a COMPLETION_PENDING payment
	// (provider confirmed, ledger not yet posted). Safe to call repeatedly.
	RetryCompletion(ctx context.Context, paymentID uuid.UUID) error
	// FailUnstarted ends a payment that is still CREATED after StartWithin.
	FailUnstarted(ctx context.Context, paymentID uuid.UUID) error
	// QueryPendingPayment asks the provider about a payment still waiting for
	// its callback, and resolves it if the provider gives a final answer.
	QueryPendingPayment(ctx context.Context, paymentID uuid.UUID) error
	// ReturnToPayer takes the next step in returning a payment whose payout
	// failed for good. Call it until the payment is RETURNED. Safe to repeat.
	ReturnToPayer(ctx context.Context, paymentID uuid.UUID) error
	// ResolveReturn goes on with a RETURN_FAILED payment: "" as bankReference asks
	// the provider once more, else the payer was paid back at a bank.
	ResolveReturn(ctx context.Context, paymentID uuid.UUID, environment, bankReference string) (*Payment, error)
	// Hosted checkout: the merchant sets a price, the payer picks the country to pay from.
	CreateCheckoutSession(ctx context.Context, req *CheckoutSessionRequest) (*CheckoutSession, error)
	GetCheckout(ctx context.Context, sessionID uuid.UUID) (*CheckoutView, error)
	// PayerCountries are where payers of the merchant can pay from now, and the
	// currency it is paid in.
	PayerCountries(ctx context.Context, merchantID uuid.UUID, environment string) (string, []PayerOption, error)
	QuoteCheckout(ctx context.Context, sessionID uuid.UUID, choice PayerChoice) (*Quote, error)
	PayCheckout(ctx context.Context, sessionID uuid.UUID, req *CheckoutPayment) (*Payment, error)
	// CreateQuote prices a payment without making it.
	CreateQuote(ctx context.Context, req *QuoteRequest) (*Quote, error)
	// QuoteFX locks a rate for an amount (cross-border price shown before paying).
	QuoteFX(ctx context.Context, apiKey, payerCountry, src, tgt string, amount int64) (*FXQuote, error)

	ProcessRefund(ctx context.Context, req *RefundRequest, payloadHash string) (*RefundResponse, error)
	// QuoteRefund prices a refund for the merchant that owns the payment. Nothing moves.
	QuoteRefund(ctx context.Context, merchantID uuid.UUID, env string, paymentID uuid.UUID, amount int64) (*RefundQuote, error)
	// ResolveRefund goes on with a refund that did not end: asks the provider
	// about one that was sent, and sends one that was not. Safe to repeat.
	ResolveRefund(ctx context.Context, refundID uuid.UUID) error
	// DisputeTerms checks that a payment can be disputed for an amount and prices the hold.
	DisputeTerms(ctx context.Context, paymentID uuid.UUID, amount int64) (*DisputeTerms, error)
	RefundForMerchant(ctx context.Context, merchantID uuid.UUID, env string, req *RefundRequest, payloadHash string) (*RefundResponse, error)
	GetPaymentByID(ctx context.Context, paymentID uuid.UUID) (*Payment, error)
	// GetPaymentForAPIKey returns a payment only to the merchant and environment
	// the API key belongs to; any other payment is reported as not found.
	GetPaymentForAPIKey(ctx context.Context, apiKey string, paymentID uuid.UUID) (*Payment, error)
	GetMerchantName(ctx context.Context, merchantID uuid.UUID) (string, error)
	GetAllowedPaymentMethods(ctx context.Context, merchantID uuid.UUID) ([]string, error)

	// Wallet Operations
	GetWalletBalance(ctx context.Context, apiKey string, currency string) (*WalletBalanceResponse, error)
	GetWalletTransactions(ctx context.Context, apiKey string, currency string, limit int, afterCursor string) (*WalletTransactionsResponse, error)
}

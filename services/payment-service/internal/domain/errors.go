package domain

import "errors"

var (
	ErrPaymentNotFound = errors.New("payment not found")
	// ErrInvalidAPIKey: the API key is missing, unknown or revoked.
	ErrInvalidAPIKey = errors.New("invalid api key")
	// ErrIdempotentHit: the idempotency key already exists with an IDENTICAL payload — return existing payment.
	ErrIdempotentHit = errors.New("idempotency key already processed with same payload")
	// ErrIdempotencyMismatch: the idempotency key already exists but with a DIFFERENT payload — reject with 409.
	ErrIdempotencyMismatch  = errors.New("idempotency key mismatch with different payload")
	ErrInvalidState         = errors.New("invalid payment state transition")
	ErrOptimisticLockFailed = errors.New("optimistic lock failed")
	ErrRiskBlocked          = errors.New("payment blocked by risk evaluation")
	ErrProviderFailed       = errors.New("provider rejected the payment")
	ErrUnknownState         = errors.New("payment is in an unknown state")
	ErrMerchantNotFound     = errors.New("merchant not found")
	ErrMerchantInactive     = errors.New("merchant is not active")
	// ErrCallbackMismatch: a verified provider callback reports an amount or currency
	// that differs from the stored payment. The payment is not credited.
	ErrCallbackSignature   = errors.New("provider callback signature missing or invalid")
	ErrCallbackMalformed   = errors.New("malformed provider callback")
	ErrCallbackProvider    = errors.New("no such callback provider")
	ErrCallbackUnavailable = errors.New("provider callback cannot be verified now")
	ErrCallbackMismatch    = errors.New("provider callback does not match payment amount or currency")
	// ErrCallbackIncomplete: a SUCCESS callback without the amount needed to check it.
	ErrCallbackIncomplete = errors.New("provider callback is missing the paid amount")
	ErrInvalidAmount      = errors.New("invalid amount")
	// ErrCrossBorderUnavailable: no FX service is configured, so a payment in
	// another settlement currency cannot be priced. Domestic payments are unaffected.
	ErrCrossBorderUnavailable = errors.New("cross-border payments are not available")
	// ErrFXQuote: the exchange rate could not be locked or the quote is invalid,
	// expired or already used. The payment is refused before any money moves.
	ErrFXQuote = errors.New("exchange rate quote unavailable or invalid")
	// ErrPayerCountryRequired: a cross-border payment is routed by the payer's
	// country, so payerCountry must be given.
	ErrPayerCountryRequired = errors.New("payerCountry is required for cross-border payments")
	// ErrNoCorridor: routing-service refused the payment (no corridor, merchant
	// not enabled, corridor disabled, amount or daily limit exceeded).
	ErrNoCorridor = errors.New("no corridor available for this payment")
	// ErrPaymentNotPayable: hosted checkout only starts a payment that has not
	// been sent to a provider yet; anything else could charge the payer twice.
	ErrPaymentNotPayable = errors.New("this payment can no longer be paid")
)

package service

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"payment-gateway/go-money"
	"payment-gateway/payment-service/internal/domain"
	"strings"
	"time"

	"github.com/google/uuid"
)

type PaymentOrchestratorImpl struct {
	repo     domain.PaymentRepository
	merchant domain.MerchantClient
	cache    domain.MerchantConfigCache
	risk     domain.RiskClient
	provider domain.ProviderClient
	ledger   domain.LedgerClient
	pricing  domain.PricingClient
	fx       domain.FXClient      // nil: cross-border payments are refused
	routing  domain.RoutingClient // nil: cross-border payments are refused

	settlement domain.SettlementRepository // nil: no cross-border refunds
	quotes     domain.QuoteRepository      // nil: no quotes
	compliance domain.ComplianceClient     // nil: LIVE payments are refused
	rateHold   time.Duration               // how long a held payment keeps its exchange rate
	quoteTTL   time.Duration

	checkouts   domain.CheckoutRepository // nil: no hosted checkout
	checkoutTTL time.Duration

	// publicEnv is the environment of public (QR / checkout) payments, which
	// carry no API key to infer it from. Read once at startup.
	publicEnv string

	// volumeWindow is how far back a merchant's volume counts for pricing tiers.
	volumeWindow time.Duration
}

// Option configures optional dependencies.
type Option func(*PaymentOrchestratorImpl)

// WithFX enables cross-border payments through fx-service.
// WithPricingVolumeWindow sets the rolling window for pricing volume tiers.
// Without it, volume is 0 and only base (MinVolume 0) prices apply.
func WithPricingVolumeWindow(d time.Duration) Option {
	return func(o *PaymentOrchestratorImpl) { o.volumeWindow = d }
}

func WithFX(fx domain.FXClient) Option {
	return func(o *PaymentOrchestratorImpl) { o.fx = fx }
}

// WithRouting enables corridor routing for cross-border payments.
func WithRouting(r domain.RoutingClient) Option {
	return func(o *PaymentOrchestratorImpl) { o.routing = r }
}

func NewPaymentOrchestrator(repo domain.PaymentRepository, m domain.MerchantClient, c domain.MerchantConfigCache, r domain.RiskClient, p domain.ProviderClient, l domain.LedgerClient, pr domain.PricingClient, opts ...Option) domain.PaymentOrchestrator {
	o := &PaymentOrchestratorImpl{
		repo:      repo,
		merchant:  m,
		cache:     c,
		risk:      r,
		provider:  p,
		ledger:    l,
		pricing:   pr,
		publicEnv: resolvePublicQREnvironment(),
	}
	for _, opt := range opts {
		opt(o)
	}
	return o
}

// maxPaymentMethodStaleness is the hard upper bound on how old a cached
// MerchantConfig may be before the orchestrator bypasses the cache and
// re-fetches synchronously from merchant-service.
//
// This limit applies specifically to EnabledPaymentMethods because a stale
// cached value could authorize a payment method that the merchant has since
// disabled — a real authorization risk.
//
// fee_routing staleness is acceptable: the worst case is that the wrong party
// absorbs the fee for a short window. The payment is still financially complete.
//
// The Kafka consumer (merchant_config_consumer.go) normally pushes config
// updates in < 30s. This 2-minute bound is the fallback for Kafka lag/outage.
const maxPaymentMethodStaleness = 2 * time.Minute

func (o *PaymentOrchestratorImpl) getMerchantConfigWithCache(ctx context.Context, merchantID uuid.UUID) (*domain.MerchantConfig, error) {
	// 1. Check cache — but enforce a security staleness bound on EnabledPaymentMethods.
	if o.cache != nil {
		if cached, err := o.cache.Get(ctx, merchantID); err == nil && cached != nil {
			age := time.Since(cached.CachedAt)
			if age <= maxPaymentMethodStaleness {
				return cached, nil
			}
			// Stale beyond the security bound (an empty list matters too: it
			// means every method is off). Fall through to a synchronous re-fetch.
			log.Printf(
				"getMerchantConfigWithCache: cache entry for %s is %s old (> %s limit); "+
					"re-fetching from merchant-service to enforce EnabledPaymentMethods",
				merchantID, age.Round(time.Second), maxPaymentMethodStaleness,
			)
		}
	}

	// 2. Synchronous gRPC fetch — the authoritative source.
	config, err := o.merchant.GetMerchantConfig(ctx, merchantID)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch merchant config: %w", err)
	}

	// 3. Re-populate the cache (stamps CachedAt = now).
	if o.cache != nil {
		if setErr := o.cache.Set(ctx, merchantID, config, 10*time.Minute); setErr != nil {
			// Cache write failure is non-fatal: the payment can proceed with the
			// freshly fetched config. The next request will miss the cache and
			// re-fetch again. Log it for observability.
			log.Printf("getMerchantConfigWithCache: failed to set cache for %s: %v", merchantID, setErr)
		}
	}
	return &config, nil
}

func (o *PaymentOrchestratorImpl) ProcessPayment(ctx context.Context, req *domain.PaymentRequest, payloadHash string) (*domain.PaymentResponse, error) {
	// Auth & Validation (Merchant Service)
	isValid, merchantID, env, err := o.merchant.ValidateApiKey(ctx, req.APIKey)
	if err != nil {
		return nil, fmt.Errorf("failed to validate api key: %w", err)
	}
	if !isValid {
		return nil, errors.New("invalid api key")
	}
	req.MerchantID, req.Environment = merchantID, env
	return o.pay(ctx, req, payloadHash)
}

// pay makes the payment of a merchant that is known.
func (o *PaymentOrchestratorImpl) pay(ctx context.Context, req *domain.PaymentRequest, payloadHash string) (resp *domain.PaymentResponse, err error) {
	crossBorder := req.SettlementCurrency != "" && !strings.EqualFold(req.SettlementCurrency, req.Currency)
	if crossBorder && (o.fx == nil || o.routing == nil) {
		return nil, domain.ErrCrossBorderUnavailable
	}
	if crossBorder && strings.TrimSpace(req.PayerCountry) == "" {
		return nil, domain.ErrPayerCountryRequired
	}

	// 1. Get Merchant Config
	config, err := o.getMerchantConfigWithCache(ctx, req.MerchantID)
	if err != nil {
		return nil, fmt.Errorf("failed to get merchant config: %w", err)
	}

	// The method must be switched on for this merchant. Cross-border payments
	// are collected by the corridor's provider, which routing-service checks
	// against the merchant's enabled corridors.
	if !crossBorder && !domain.MethodEnabled(config.EnabledPaymentMethods, req.PaymentMethod) {
		return nil, domain.ErrMethodNotEnabled
	}
	if !crossBorder && req.ProviderID == uuid.Nil {
		req.ProviderID = domain.ProviderIDForCode(req.PaymentMethod)
	}

	quote, err := o.quoteFor(ctx, req)
	if err != nil {
		return nil, err
	}

	phone, err := domain.KeepMsisdn(ctx, strings.ToUpper(req.PayerCountry), req.PayerPhone)
	if err != nil {
		return nil, err
	}
	ip := req.IPAddress
	if domain.KeptElsewhere(strings.ToUpper(req.PayerCountry)) {
		ip = "" // personal data too, and nothing needs it later
	}

	// 2. Create Payment & Idempotency Lock
	paymentID := uuid.Must(uuid.NewV7())
	payment := &domain.Payment{
		ID:                paymentID,
		MerchantID:        req.MerchantID,
		Environment:       req.Environment,
		MerchantReference: req.MerchantReference,
		Amount:            req.Amount,
		Currency:          req.Currency,
		Status:            domain.StateCreated,
		ProviderID:        &req.ProviderID,
		CustomerID:        req.CustomerID,
		IPAddress:         ip,
		PaymentMethod:     req.PaymentMethod,
		ReturnURL:         req.ReturnURL,
		CancelURL:         req.CancelURL,
		PayerMsisdn:       phone,
		PayerCountry:      strings.ToUpper(req.PayerCountry),
		CheckoutSessionID: req.SessionID,
		Scheme:            req.Scheme,
		Version:           1,
	}

	history := &domain.PaymentStateHistory{
		ID:         uuid.Must(uuid.NewV7()),
		PaymentID:  paymentID,
		FromStatus: "",
		ToStatus:   domain.StateCreated,
		Reason:     "Initial request",
	}

	idem := &domain.IdempotencyKey{
		ID:             uuid.Must(uuid.NewV7()),
		MerchantID:     req.MerchantID,
		IdempotencyKey: req.IdempotencyKey,
		Status:         "PROCESSING",
	}

	p, err := o.repo.CreatePaymentWithIdempotency(ctx, payment, history, idem, payloadHash)
	defer func() {
		if resp != nil && p != nil && p.IsCrossBorder {
			resp.SettlementCurrency, resp.SettlementAmount, resp.FxRate = p.SettlementCurrency, p.SettlementAmount, p.FxRate
		}
	}()
	if err != nil {
		if errors.Is(err, domain.ErrIdempotentHit) {
			// True idempotent replay: same key AND same payload — return existing payment as-is.
			return &domain.PaymentResponse{
				PaymentID:   p.ID,
				Status:      p.Status,
				Reason:      "Idempotent response",
				CheckoutURL: p.CheckoutURL,
			}, nil
		}
		if errors.Is(err, domain.ErrIdempotencyMismatch) {
			// Same key but DIFFERENT payload — conflict. Propagate so the HTTP handler returns 409.
			return nil, domain.ErrIdempotencyMismatch
		}
		return nil, fmt.Errorf("failed to create payment: %w", err)
	}

	// 2b. Pick the corridor, fix the fee and, for cross-border, bind the exchange
	// rate to this payment. All before any money moves.
	if crossBorder {
		if err := o.routeCorridor(ctx, p, req.SettlementCurrency, false); err != nil {
			log.Printf("[ROUTING] payment %s: %v", p.ID, err)
			return o.failPayment(ctx, p, "No corridor available for this payment")
		}
	}
	var fxMargin int64
	price, err := o.setPrice(ctx, p, quote)
	if err != nil {
		log.Printf("[PRICING] payment %s: %v", p.ID, err)
		return o.failPayment(ctx, p, priceFailure(err))
	}
	if crossBorder {
		lockID := req.FxLockID
		if quote != nil {
			lockID = quote.FxLockID
		}
		if fxMargin, err = o.lockFX(ctx, p, req.SettlementCurrency, lockID); err != nil {
			log.Printf("[FX] payment %s: %v", p.ID, err)
			return o.failPayment(ctx, p, "FX quote unavailable or invalid")
		}
		if money.AfterFee(p.SettlementAmount, p.Amount, p.FeeAmount) <= 0 {
			return o.failPayment(ctx, p, domain.ErrAmountTooSmall.Error())
		}
	}
	if quote == nil {
		if err := o.checkMargin(ctx, p, price, fxMargin); err != nil {
			log.Printf("[PRICING] payment %s: %v", p.ID, err)
			return o.failPayment(ctx, p, priceFailure(err))
		}
	}

	// 3. Risk Evaluation
	action, riskReason, requires3ds, err := o.risk.CheckRisk(ctx, p)
	if err != nil {
		// "The Payment Service must handle risk-service failures according to explicit policy."
		// Fail-closed policy for Risk unavailability.
		return o.failPayment(ctx, p, "Risk service unavailable")
	}

	if action == "BLOCK" {
		return o.failPayment(ctx, p, fmt.Sprintf("Risk Block: %s", riskReason))
	}

	// 3a. Compliance. Nothing is collected before it said yes.
	reviewReason := ""
	if action == "REVIEW" {
		reviewReason = cmp.Or(riskReason, "a risk rule asks for a review")
	}
	answer, err := o.comply(ctx, p, req.Payer, reviewReason)
	if err != nil {
		log.Printf("[COMPLIANCE] payment %s: %v", p.ID, err)
		return o.failPayment(ctx, p, unavailable)
	}
	switch answer.Action {
	case domain.ComplianceRefuse:
		if answer.Code == domain.CodeResidency { // it may not be stored here
			p.PayerMsisdn, p.IPAddress = "", ""
		}
		resp, err := o.failPayment(ctx, p, answer.Message)
		resp.Code, resp.Missing = answer.Code, answer.Missing
		return resp, err
	case domain.ComplianceReview:
		if err := o.hold(ctx, p); err != nil {
			return nil, err
		}
		return &domain.PaymentResponse{PaymentID: p.ID, Status: p.Status, Reason: answer.Message}, nil
	}
	return o.proceed(ctx, p, requires3ds || action == "CHALLENGE", "Risk evaluation passed")
}

// proceed collects a payment that passed its checks; passed says which.
func (o *PaymentOrchestratorImpl) proceed(ctx context.Context, p *domain.Payment, challenge bool, passed string) (*domain.PaymentResponse, error) {
	if challenge {
		// S3: Never route a LIVE payment to the simulated /mock-issuer 3DS page.
		// Fail closed until real 3-D Secure acquiring (C6) is certified.
		if strings.EqualFold(p.Environment, "LIVE") {
			return o.failPayment(ctx, p, "3DS2 challenge required; live 3DS verification is not yet enabled")
		}
		// TEST/Sandbox only: simulated 3DS2 Challenge page
		outbox := o.buildOutboxEvent(p, "PaymentRequiresAction")
		p.CheckoutURL = fmt.Sprintf("/mock-issuer/3ds2/challenge?payment_id=%s", p.ID)
		if err := o.transitionState(ctx, p, domain.StateRequiresAction, "3DS2 Challenge Required", outbox); err != nil {
			return nil, err
		}
		return &domain.PaymentResponse{
			PaymentID:   p.ID,
			Status:      domain.StateRequiresAction,
			Reason:      "SCA Challenge Required",
			CheckoutURL: p.CheckoutURL,
		}, nil
	}

	// 3b. Pick the rail that collects, and the ones to fall back to.
	rails, err := o.collectionRails(ctx, p)
	if err != nil {
		log.Printf("[ROUTING] payment %s: %v", p.ID, err)
		return o.failPayment(ctx, p, "Payment method not available for this payment")
	}

	// 4. Update to INITIATED
	if err := o.transitionState(ctx, p, domain.StateInitiated, passed, nil); err != nil {
		return nil, err
	}

	// 5. Provider Execution
	if err := o.transitionState(ctx, p, domain.StateProcessing, "Calling external provider", nil); err != nil {
		return nil, err
	}

	provRes, err := o.collect(ctx, p, rails)
	if err != nil {
		// Provider Timeout or Unavailability
		// Rule: "Timeout != Failure. Transition to UNKNOWN"
		o.transitionState(ctx, p, domain.StateUnknown, "Provider communication error/timeout", o.buildOutboxEvent(p, "PaymentUnknown"))
		return &domain.PaymentResponse{PaymentID: p.ID, Status: domain.StateUnknown, Reason: err.Error()}, nil
	}
	p.ProviderRef = provRes.ExternalRef
	o.recordCollectionResult(p, provRes)
	p.CheckoutURL = provRes.RedirectURL
	provStatus := provRes.Status

	switch provStatus {
	case "SUCCESS":
		// 6. Ledger Execution
		if err := o.transitionState(ctx, p, domain.StateCompletionPending, "Provider success, calling Ledger", nil); err != nil {
			return nil, err
		}

		if state := o.completePayment(ctx, p); state != domain.StateSucceeded {
			return &domain.PaymentResponse{PaymentID: p.ID, Status: state, Reason: "Ledger pending"}, nil
		}
		return &domain.PaymentResponse{PaymentID: p.ID, Status: domain.StateSucceeded, Reason: "Success"}, nil

	case "FAILED", "DECLINED":
		return o.failPayment(ctx, p, "Provider declined")
	case "PENDING":
		outbox := o.buildOutboxEvent(p, "PaymentStatusChanged")
		if err := o.transitionState(ctx, p, domain.StatePending, "Provider processing asynchronously", outbox); err != nil {
			log.Printf("Failed to transition to PENDING: %v", err)
			return nil, err
		}
		return &domain.PaymentResponse{PaymentID: p.ID, Status: domain.StatePending, Reason: "Pending provider callback", CheckoutURL: p.CheckoutURL}, nil
	default:
		o.transitionState(ctx, p, domain.StateUnknown, "Unknown provider status", nil)
		return &domain.PaymentResponse{PaymentID: p.ID, Status: domain.StateUnknown, Reason: provStatus}, nil
	}
}

func (o *PaymentOrchestratorImpl) failPayment(ctx context.Context, p *domain.Payment, reason string) (*domain.PaymentResponse, error) {
	outbox := o.buildOutboxEvent(p, "PaymentStatusChanged")
	o.transitionState(ctx, p, domain.StateFailed, reason, outbox)
	return &domain.PaymentResponse{
		PaymentID: p.ID,
		Status:    domain.StateFailed,
		Reason:    reason,
	}, nil
}

// ResolveProviderCallback checks a verified callback against the stored payment
// before letting it move money. A SUCCESS without an amount, or with an amount or
// currency that differs from the payment, is rejected and the payment is untouched.
func (o *PaymentOrchestratorImpl) ResolveProviderCallback(ctx context.Context, cb domain.ProviderCallback) error {
	status := strings.ToUpper(cb.Status)
	if status != "SUCCESS" && status != "FAILED" && status != "PENDING" {
		return fmt.Errorf("unsupported callback status %q", cb.Status)
	}

	p, err := o.repo.GetPaymentByID(ctx, cb.PaymentID, "")
	if err != nil {
		return err
	}
	// One provider's key must never decide another provider's payment.
	if cb.ProviderID != "" && p.ProviderID != nil && !strings.EqualFold(cb.ProviderID, p.ProviderID.String()) {
		log.Printf("[CALLBACK] payment %s was sent to provider %s, not to %s", p.ID, p.ProviderID, cb.Provider)
		return domain.ErrCallbackMismatch
	}
	if status == "PENDING" {
		log.Printf("[CALLBACK] %s: payment %s is not final yet", cb.Provider, p.ID)
		return nil
	}

	if status == "SUCCESS" {
		if cb.PaidAmount == "" {
			return domain.ErrCallbackIncomplete
		}
		paid, err := domain.ParseMajorAmount(cb.PaidAmount, p.Currency)
		if err != nil {
			log.Printf("[CALLBACK] unparseable amount %q for payment %s", cb.PaidAmount, p.ID)
			return domain.ErrCallbackMismatch
		}
		if paid != p.Amount {
			log.Printf("[CALLBACK] amount mismatch for payment %s: provider=%d stored=%d", p.ID, paid, p.Amount)
			return domain.ErrCallbackMismatch
		}
		if cb.Currency != "" && !strings.EqualFold(cb.Currency, p.Currency) {
			log.Printf("[CALLBACK] currency mismatch for payment %s: provider=%s stored=%s", p.ID, cb.Currency, p.Currency)
			return domain.ErrCallbackMismatch
		}
	}

	return o.ResolvePaymentStatus(ctx, cb.PaymentID, status, cb.Provider, cb.ProviderTransactionID)
}

func (o *PaymentOrchestratorImpl) ResolvePaymentStatus(ctx context.Context, paymentID uuid.UUID, providerStatus string, providerID string, providerTransactionID string) error {
	p, err := o.repo.GetPaymentByID(ctx, paymentID, "")
	if err != nil {
		return err
	}

	// We only resolve if the payment is in a state waiting for provider confirmation
	if p.Status != domain.StatePending && p.Status != domain.StateUnknown && p.Status != domain.StateRequiresAction && p.Status != domain.StateProcessing {
		// Already resolved
		return nil
	}

	if providerStatus == "SUCCESS" {
		p.ProviderTxID = providerTransactionID
		if err := o.transitionState(ctx, p, domain.StateCompletionPending, "Provider resolved to SUCCESS via "+providerID, nil); err != nil {
			return err
		}
		o.completePayment(ctx, p)
		return nil
	}

	if providerStatus == "FAILED" || providerStatus == "DECLINED" {
		outbox := o.buildOutboxEvent(p, "PaymentStatusChanged")
		return o.transitionState(ctx, p, domain.StateFailed, "Provider resolved to FAILED", outbox)
	}

	return nil
}

// FailUnstarted ends a payment that never reached a provider, so nobody was debited.
func (o *PaymentOrchestratorImpl) FailUnstarted(ctx context.Context, paymentID uuid.UUID) error {
	p, err := o.repo.GetPaymentByID(ctx, paymentID, "")
	if err != nil {
		return err
	}
	if p.Status != domain.StateCreated || time.Since(p.CreatedAt) < domain.StartWithin {
		return nil
	}
	return o.transitionState(ctx, p, domain.StateFailed, "The payment did not start", o.buildOutboxEvent(p, "PaymentStatusChanged"))
}

// QueryPendingPayment resolves a payment whose callback has not arrived by
// asking the provider (status query). Only a final provider answer changes the
// payment, or the provider's word that the request never arrived: PENDING or UNKNOWN leaves it waiting, so a lost callback can never
// fail a payment the customer actually paid.
func (o *PaymentOrchestratorImpl) QueryPendingPayment(ctx context.Context, paymentID uuid.UUID) error {
	p, err := o.repo.GetPaymentByID(ctx, paymentID, "")
	if err != nil {
		return err
	}
	switch p.Status {
	case domain.StatePending, domain.StateRequiresAction, domain.StateUnknown, domain.StateProcessing:
	default:
		return nil
	}
	if p.ProviderID == nil {
		return nil // never reached a provider
	}
	// Without the provider's reference (its answer was lost) the question is asked
	// by ours, the payment ID. A provider that cannot look it up says UNKNOWN.
	res, err := o.provider.QueryPaymentStatus(ctx, p.ID, *p.ProviderID, p.ProviderRef, p.Environment)
	if err != nil {
		return fmt.Errorf("status query for %s: %w", p.ID, err)
	}
	res = res.IfNeverArrived(p.UpdatedAt, p.ProviderRef)
	switch res.Status {
	case "SUCCESS", "FAILED":
		log.Printf("[STATUS QUERY] payment %s resolved to %s by provider query", p.ID, res.Status)
		learned := ""
		if p.ProviderRef == "" {
			learned = res.ExternalRef // refunds and statements need it
		}
		return o.ResolvePaymentStatus(ctx, p.ID, res.Status, p.ProviderID.String(), learned)
	default:
		return nil
	}
}

// completePayment posts the ledger entry for a payment the provider confirmed
// (state COMPLETION_PENDING) and marks it SUCCEEDED. If pricing or the ledger is
// unavailable the payment stays COMPLETION_PENDING and the recovery worker retries:
// there is no fallback fee and no UNKNOWN state for money that was received.
// The ledger entry is idempotent on the payment ID, so retries cannot double-post.
func (o *PaymentOrchestratorImpl) completePayment(ctx context.Context, p *domain.Payment) domain.PaymentState {
	// Payments made before fees were fixed at creation are priced now.
	if p.PricedAt == nil {
		if _, err := o.price(ctx, p); err != nil {
			log.Printf("[COMPLETION] payment %s: pricing unavailable, will retry: %v", p.ID, err)
			return domain.StateCompletionPending
		}
	}

	provID := ""
	if p.ProviderID != nil {
		provID = p.ProviderID.String()
	}
	// Statements are matched to the ledger by this reference, also when no callback
	// brought the provider's own one.
	reference := p.CollectionRef()
	if p.IsCrossBorder {
		// Both currencies in one ledger transaction (source side through the
		// FX position to the merchant's balance in the settlement currency).
		credit, err := o.ledger.RecordCrossBorderEntry(ctx, domain.CrossBorderPosting{
			PaymentID: p.ID, MerchantID: p.MerchantID, Environment: p.Environment,
			ProviderID: provID, ProviderTxID: reference,
			SourceCurrency: p.Currency, SourceAmount: p.Amount, PlatformFee: p.FeeAmount, TaxAmount: p.TaxAmount, TaxCountry: p.TaxCountry,
			TargetCurrency: p.SettlementCurrency, TargetAmount: p.SettlementAmount, FxLockID: p.FxLockID,
		})
		if err != nil {
			log.Printf("[COMPLETION] payment %s: cross-border ledger entry not posted, will retry: %v", p.ID, err)
			return domain.StateCompletionPending
		}
		o.startSettlement(p, credit)
	} else {
		status, err := o.ledger.RecordJournalEntry(ctx, domain.DomesticPosting{
			PaymentID: p.ID, MerchantID: p.MerchantID, Environment: p.Environment, ProviderID: provID, ProviderTxID: reference,
			Currency: p.Currency, Amount: p.Amount, PlatformFee: p.FeeAmount, TaxAmount: p.TaxAmount, TaxCountry: p.TaxCountry,
		})
		if err != nil || status == "TIMEOUT" {
			log.Printf("[COMPLETION] payment %s: ledger not posted, will retry: status=%s err=%v", p.ID, status, err)
			return domain.StateCompletionPending
		}
	}

	if err := o.transitionState(ctx, p, domain.StateSucceeded, "Ledger posted", o.buildOutboxEvent(p, "PaymentStatusChanged")); err != nil {
		log.Printf("[COMPLETION] payment %s: ledger posted but state update failed, will retry: %v", p.ID, err)
		return domain.StateCompletionPending
	}
	return domain.StateSucceeded
}

// RetryCompletion is called by the recovery worker for COMPLETION_PENDING payments.
func (o *PaymentOrchestratorImpl) RetryCompletion(ctx context.Context, paymentID uuid.UUID) error {
	p, err := o.repo.GetPaymentByID(ctx, paymentID, "")
	if err != nil {
		return err
	}
	if p.Status != domain.StateCompletionPending {
		return nil
	}
	if o.completePayment(ctx, p) != domain.StateSucceeded {
		return fmt.Errorf("payment %s still pending completion", paymentID)
	}
	return nil
}

func (o *PaymentOrchestratorImpl) transitionState(ctx context.Context, p *domain.Payment, nextState domain.PaymentState, reason string, outbox *domain.OutboxEvent) error {
	history := &domain.PaymentStateHistory{
		ID:         uuid.Must(uuid.NewV7()),
		PaymentID:  p.ID,
		FromStatus: p.Status,
		ToStatus:   nextState,
		Reason:     reason,
	}
	p.Status = nextState
	switch nextState {
	case domain.StateCompletionPending, domain.StateSucceeded, domain.StateFailed:
		p.CheckoutURL = "" // nothing left for the payer to do
	}
	if nextState == domain.StateFailed {
		p.FeeAmount, p.TaxAmount = 0, 0 // nothing was charged
	}
	o.trackCrossBorder(p, nextState)

	if outbox != nil {
		payload := map[string]interface{}{
			"paymentId":         p.ID,
			"merchantId":        p.MerchantID,
			"merchantReference": p.MerchantReference,
			"environment":       p.Environment, // webhook-service picks the LIVE or TEST endpoint by this
			"previousStatus":    history.FromStatus,
			"status":            p.Status,
			"amount":            p.Amount,
			"currency":          p.Currency,
			"timestamp":         time.Now().Format(time.RFC3339),
		}
		if p.IsCrossBorder {
			// Cross-border: what the merchant is settled in, at the locked rate.
			payload["settlementCurrency"] = p.SettlementCurrency
			payload["settlementAmount"] = p.SettlementAmount
			payload["fxRate"] = p.FxRate
		}
		outbox.SetPayload(payload)
	}

	return o.repo.UpdatePaymentState(ctx, p, history, outbox)
}

func (o *PaymentOrchestratorImpl) buildOutboxEvent(p *domain.Payment, eventType string) *domain.OutboxEvent {
	return &domain.OutboxEvent{
		ID:            uuid.Must(uuid.NewV7()),
		AggregateType: "Payment",
		AggregateID:   p.ID.String(),
		EventType:     eventType,
	}
}

func (o *PaymentOrchestratorImpl) ProcessRefund(ctx context.Context, req *domain.RefundRequest, payloadHash string) (*domain.RefundResponse, error) {
	// 0. Auth & Validation (Merchant Service)
	isValid, merchantID, env, err := o.merchant.ValidateApiKey(ctx, req.APIKey)
	if err != nil {
		return nil, fmt.Errorf("failed to validate api key: %w", err)
	}
	if !isValid {
		return nil, errors.New("invalid api key")
	}
	return o.RefundForMerchant(ctx, merchantID, env, req, payloadHash)
}

func (o *PaymentOrchestratorImpl) GetPaymentByID(ctx context.Context, paymentID uuid.UUID) (*domain.Payment, error) {
	return o.repo.GetPaymentByID(ctx, paymentID, "")
}

func (o *PaymentOrchestratorImpl) GetPaymentForAPIKey(ctx context.Context, apiKey string, paymentID uuid.UUID) (*domain.Payment, error) {
	valid, merchantID, env, err := o.merchant.ValidateApiKey(ctx, apiKey)
	if err != nil {
		return nil, fmt.Errorf("validate api key: %w", err)
	}
	if !valid {
		return nil, domain.ErrInvalidAPIKey
	}
	p, err := o.repo.GetPaymentByID(ctx, paymentID, env)
	if err != nil && !errors.Is(err, domain.ErrPaymentNotFound) {
		return nil, fmt.Errorf("load payment: %w", err)
	}
	if p == nil || p.MerchantID != merchantID {
		// Another merchant's payment is indistinguishable from a missing one.
		return nil, domain.ErrPaymentNotFound
	}
	return p, nil
}

func (o *PaymentOrchestratorImpl) GetMerchantName(ctx context.Context, merchantID uuid.UUID) (string, error) {
	return o.merchant.GetMerchantName(ctx, merchantID)
}

func (o *PaymentOrchestratorImpl) GetAllowedPaymentMethods(ctx context.Context, merchantID uuid.UUID) ([]string, error) {
	config, err := o.getMerchantConfigWithCache(ctx, merchantID)
	if err != nil {
		return nil, err
	}
	return config.EnabledPaymentMethods, nil
}

// resolvePublicQREnvironment: PUBLIC_QR_ENVIRONMENT (LIVE|TEST) wins; otherwise
// ENVIRONMENT=production|prod means LIVE and anything else TEST. TEST public
// payments go to the mock provider, so production must set one of them.
func resolvePublicQREnvironment() string {
	env := "TEST"
	if explicit := strings.ToUpper(strings.TrimSpace(os.Getenv("PUBLIC_QR_ENVIRONMENT"))); explicit == "LIVE" || explicit == "TEST" {
		env = explicit
	} else if e := strings.ToLower(strings.TrimSpace(os.Getenv("ENVIRONMENT"))); e == "production" || e == "prod" {
		env = "LIVE"
	}
	log.Printf("[CONFIG] public QR/checkout payments run in %s mode", env)
	return env
}

func (o *PaymentOrchestratorImpl) GetPublicMerchantProfile(ctx context.Context, merchantID uuid.UUID) (*domain.PublicMerchantProfile, error) {
	profile, err := o.merchant.GetMerchantProfile(ctx, merchantID)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(profile.LegalName) == "" {
		return nil, domain.ErrMerchantNotFound
	}
	if !strings.EqualFold(profile.Status, "ACTIVE") {
		return nil, domain.ErrMerchantInactive
	}
	// Live QR payments need a verified business, like live API keys.
	if o.publicEnv == "LIVE" && !profile.LiveEnabled {
		return nil, domain.ErrMerchantInactive
	}

	config, err := o.getMerchantConfigWithCache(ctx, merchantID)
	if err != nil {
		return nil, err
	}
	allowedMethods := config.EnabledPaymentMethods

	return &domain.PublicMerchantProfile{
		MerchantID:            merchantID,
		MerchantName:          profile.PublicName(),
		Status:                profile.Status,
		AllowedPaymentMethods: allowedMethods,
		DefaultCurrency:       profile.DefaultCurrency,
		QRMode:                "STATIC_MERCHANT",
	}, nil
}

func (o *PaymentOrchestratorImpl) CreatePublicMerchantPayment(ctx context.Context, req *domain.PublicMerchantPaymentRequest, payloadHash string) (*domain.PublicMerchantPaymentResponse, error) {
	if req.Amount <= 0 {
		return nil, errors.New("amount must be greater than 0")
	}

	profile, err := o.GetPublicMerchantProfile(ctx, req.MerchantID)
	if err != nil {
		return nil, err
	}

	if len(profile.AllowedPaymentMethods) == 0 {
		return nil, errors.New("this merchant has no payment methods enabled")
	}
	methodUpper := strings.ToUpper(strings.TrimSpace(req.PaymentMethod))
	if methodUpper == "" {
		methodUpper = profile.AllowedPaymentMethods[0]
	}
	if !domain.MethodEnabled(profile.AllowedPaymentMethods, methodUpper) {
		return nil, fmt.Errorf("payment method %s is not enabled for this merchant", methodUpper)
	}

	currency := strings.ToUpper(strings.TrimSpace(req.Currency))
	if len(currency) != 3 {
		return nil, errors.New("currency must be a valid 3-letter ISO code")
	}

	providerID := domain.ProviderIDForCode(methodUpper)
	ref := fmt.Sprintf("QR-%d", time.Now().UnixMilli())
	if note := strings.TrimSpace(req.CustomerNote); note != "" {
		if len(note) > 48 {
			note = note[:48]
		}
		ref = fmt.Sprintf("QR-%s-%d", note, time.Now().Unix()%100000)
	}

	paymentID := uuid.Must(uuid.NewV7())
	payment := &domain.Payment{
		ID:                paymentID,
		MerchantID:        req.MerchantID,
		Environment:       o.publicEnv,
		MerchantReference: ref,
		Amount:            req.Amount,
		Currency:          currency,
		Status:            domain.StateCreated,
		ProviderID:        &providerID,
		CustomerID:        strings.TrimSpace(req.CustomerID),
		IPAddress:         req.IPAddress,
		PaymentMethod:     methodUpper,
		Version:           1,
	}

	history := &domain.PaymentStateHistory{
		ID:         uuid.Must(uuid.NewV7()),
		PaymentID:  paymentID,
		FromStatus: "",
		ToStatus:   domain.StateCreated,
		Reason:     "Customer initiated via static merchant QR",
	}

	idem := &domain.IdempotencyKey{
		ID:             uuid.Must(uuid.NewV7()),
		MerchantID:     req.MerchantID,
		IdempotencyKey: req.IdempotencyKey,
		Status:         "PROCESSING",
	}

	// No QR payment in a currency without a price. The payer may still change
	// the method, so the fee is fixed when they pay.
	if _, err := o.price(ctx, payment); err != nil {
		log.Printf("[PRICING] QR payment for merchant %s: %v", req.MerchantID, err)
		return nil, errors.New(priceFailure(err))
	}

	p, err := o.repo.CreatePaymentWithIdempotency(ctx, payment, history, idem, payloadHash)
	if err != nil {
		if errors.Is(err, domain.ErrIdempotentHit) {
			return &domain.PublicMerchantPaymentResponse{
				PaymentID:     p.ID,
				MerchantID:    p.MerchantID,
				MerchantName:  profile.MerchantName,
				Amount:        p.Amount,
				Currency:      p.Currency,
				PaymentMethod: p.PaymentMethod,
				Status:        p.Status,
				CheckoutURL:   fmt.Sprintf("/checkout/%s", p.ID.String()),
			}, nil
		}
		if errors.Is(err, domain.ErrIdempotencyMismatch) {
			return nil, domain.ErrIdempotencyMismatch
		}
		return nil, fmt.Errorf("failed to create static QR payment: %w", err)
	}

	// Fail-closed risk evaluation
	action, riskReason, _, riskErr := o.risk.CheckRisk(ctx, p)
	if riskErr != nil {
		_, _ = o.failPayment(ctx, p, "Risk service unavailable")
		return nil, errors.New("risk evaluation unavailable")
	}
	if action == "BLOCK" {
		_, _ = o.failPayment(ctx, p, fmt.Sprintf("Risk Block: %s", riskReason))
		return nil, domain.ErrRiskBlocked
	}

	if err := o.transitionState(ctx, p, domain.StateInitiated, "Ready for hosted checkout completion", nil); err != nil {
		return nil, fmt.Errorf("failed to initialize checkout session: %w", err)
	}

	return &domain.PublicMerchantPaymentResponse{
		PaymentID:     p.ID,
		MerchantID:    p.MerchantID,
		MerchantName:  profile.MerchantName,
		Amount:        p.Amount,
		Currency:      p.Currency,
		PaymentMethod: p.PaymentMethod,
		Status:        p.Status,
		CheckoutURL:   fmt.Sprintf("/checkout/%s", p.ID.String()),
	}, nil
}

func (o *PaymentOrchestratorImpl) ProcessPublicPayment(ctx context.Context, req *domain.PublicPaymentRequest) (*domain.PublicPaymentResponse, error) {
	// 1. Fetch Payment
	p, err := o.repo.GetPaymentByID(ctx, req.PaymentID, "")
	if err != nil {
		return nil, domain.ErrPaymentNotFound
	}

	// If already succeeded, return immediately
	if p.Status == domain.StateSucceeded {
		return &domain.PublicPaymentResponse{
			PaymentID: p.ID,
			Status:    domain.StateSucceeded,
			Message:   "Payment already completed successfully",
		}, nil
	}
	// Only a payment not yet sent to a provider can be started (fail closed):
	// a pending, unknown or failed one may still be charged by the first request.
	if p.Status != domain.StateCreated && p.Status != domain.StateInitiated {
		return nil, domain.ErrPaymentNotPayable
	}

	method := strings.ToLower(cmp.Or(req.PaymentMethod, p.PaymentMethod, "telebirr"))
	// The corridor or the quote fixed the method.
	fixed := p.CorridorID != "" || p.QuoteID != nil
	if fixed && !domain.MethodEnabled([]string{p.PaymentMethod}, method) {
		return nil, fmt.Errorf("payment method %s is not available for this payment", req.PaymentMethod)
	}

	// 2. The method must be switched on for this merchant (fail closed).
	allowed, err := o.GetAllowedPaymentMethods(ctx, p.MerchantID)
	if err != nil {
		return nil, fmt.Errorf("failed to get merchant config: %w", err)
	}
	if !domain.MethodEnabled(allowed, method) {
		return nil, fmt.Errorf("payment method %s is not enabled for this merchant", req.PaymentMethod)
	}

	// 3. The provider the payment names, unless the payer chose another method.
	if p.ProviderID == nil || *p.ProviderID == uuid.Nil ||
		(p.PaymentMethod != "" && !domain.MethodEnabled([]string{p.PaymentMethod}, method)) {
		providerID := domain.ProviderIDForCode(method)
		p.ProviderID = &providerID
	}
	p.PaymentMethod = method
	if req.PayerCountry != "" {
		p.PayerCountry = strings.ToUpper(req.PayerCountry)
	}
	if req.PhoneNumber != "" {
		if p.PayerMsisdn, err = domain.KeepMsisdn(ctx, p.PayerCountry, req.PhoneNumber); err != nil {
			log.Printf("[CHECKOUT] payment %s: %v", p.ID, err)
			return nil, errors.New(unavailable)
		}
	}

	// 3b. Pick the rail that collects, and the ones to fall back to.
	rails, err := o.collectionRails(ctx, p)
	if err != nil {
		log.Printf("[ROUTING] payment %s: %v", p.ID, err)
		return nil, fmt.Errorf("payment method %s is not available for this payment", method)
	}

	// 3c. Fix the fee for the chosen method.
	if !fixed || p.PricedAt == nil {
		price, err := o.setPrice(ctx, p, nil)
		if err == nil && p.CorridorID == "" { // a cross-border payment was checked when its rate was locked
			err = o.checkMargin(ctx, p, price, 0)
		}
		if err != nil {
			log.Printf("[PRICING] payment %s: %v", p.ID, err)
			return nil, errors.New(priceFailure(err))
		}
	}

	// 3d. Compliance. Nothing is collected before it said yes.
	answer, err := o.comply(ctx, p, req.Payer, "")
	if err != nil {
		log.Printf("[COMPLIANCE] payment %s: %v", p.ID, err)
		return nil, errors.New(unavailable)
	}
	switch answer.Action {
	case domain.ComplianceRefuse: // the payer may add what is missing and try again
		return nil, &domain.ComplianceRefusal{Code: answer.Code, Message: answer.Message, Missing: answer.Missing}
	case domain.ComplianceReview:
		if err := o.hold(ctx, p); err != nil {
			if errors.Is(err, domain.ErrOptimisticLockFailed) {
				return nil, domain.ErrPaymentNotPayable
			}
			return nil, fmt.Errorf("failed to hold payment: %w", err)
		}
		return &domain.PublicPaymentResponse{PaymentID: p.ID, Status: p.Status, ReturnURL: p.ReturnURL, CancelURL: p.CancelURL, Message: answer.Message}, nil
	}

	// 4. Transition to PROCESSING state (also persists provider, method and payer)
	// A failed write means another request started it first: do not call the provider again.
	if err := o.transitionState(ctx, p, domain.StateProcessing, fmt.Sprintf("Public checkout initiating with %s", method), nil); err != nil {
		if errors.Is(err, domain.ErrOptimisticLockFailed) {
			return nil, domain.ErrPaymentNotPayable
		}
		return nil, fmt.Errorf("failed to start payment: %w", err)
	}

	// 5. Call Provider Service
	provRes, err := o.collect(ctx, p, rails)
	p.ProviderRef = provRes.ExternalRef
	provStatus := provRes.Status
	if err != nil {
		log.Printf("[CHECKOUT] Provider initiation failed: %v", err)
		o.transitionState(ctx, p, domain.StateUnknown, "Provider communication error/timeout", o.buildOutboxEvent(p, "PaymentUnknown"))
		return &domain.PublicPaymentResponse{
			PaymentID: p.ID,
			Status:    domain.StateUnknown,
			Message:   "Temporary provider timeout. Please check your status shortly.",
		}, nil
	}

	// 6. Check for H5 Redirect URL (e.g. Telebirr toPayUrl)
	if checkoutURL := provRes.RedirectURL; checkoutURL != "" {
		p.CheckoutURL = checkoutURL
		_ = o.transitionState(ctx, p, domain.StateRequiresAction, "Redirecting to provider H5 checkout", nil)
		return &domain.PublicPaymentResponse{
			PaymentID:   p.ID,
			Status:      domain.StateRequiresAction,
			CheckoutURL: checkoutURL,
			ReturnURL:   p.ReturnURL,
			CancelURL:   p.CancelURL,
			Message:     "Redirecting to Telebirr to complete payment",
		}, nil
	}

	switch provStatus {
	case "PENDING":
		_ = o.transitionState(ctx, p, domain.StatePending, "Waiting for mobile PIN confirmation", nil)
		return &domain.PublicPaymentResponse{
			PaymentID: p.ID,
			Status:    domain.StatePending,
			ReturnURL: p.ReturnURL,
			CancelURL: p.CancelURL,
			Message:   "Payment prompt sent to phone. Please confirm on your device.",
		}, nil

	case "SUCCESS":
		// Instant success (e.g. simulated or instant card capture)
		provIDStr := p.ProviderID.String()
		_ = o.ResolvePaymentStatus(ctx, p.ID, "SUCCESS", provIDStr, "txn-"+p.ID.String()[:8])
		return &domain.PublicPaymentResponse{
			PaymentID: p.ID,
			Status:    domain.StateSucceeded,
			ReturnURL: p.ReturnURL,
			CancelURL: p.CancelURL,
			Message:   "Payment processed successfully",
		}, nil

	default:
		_ = o.transitionState(ctx, p, domain.StateFailed, "Provider declined payment", o.buildOutboxEvent(p, "PaymentFailed"))
		return &domain.PublicPaymentResponse{
			PaymentID: p.ID,
			Status:    domain.StateFailed,
			ReturnURL: p.ReturnURL,
			CancelURL: p.CancelURL,
			Message:   "Payment was declined by provider",
		}, nil
	}
}

func (o *PaymentOrchestratorImpl) GetWalletBalance(ctx context.Context, apiKey string, currency string) (*domain.WalletBalanceResponse, error) {
	isValid, merchantID, env, err := o.merchant.ValidateApiKey(ctx, apiKey)
	if err != nil || !isValid {
		return nil, errors.New("invalid api key")
	}

	balances, err := o.ledger.GetBalances(ctx, merchantID, env, currency)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch ledger balances: %w", err)
	}

	availableMap := make(map[string]int64)
	pendingMap := make(map[string]int64)

	for _, b := range balances {
		if b.AccountGroup == "MERCHANT_PAYABLE" {
			availableMap[b.Currency] += b.BalanceMinorUnits
		} else if b.AccountGroup == "SETTLEMENT_RESERVE" {
			pendingMap[b.Currency] += b.BalanceMinorUnits
		}
	}

	var available []domain.WalletBalanceItem
	for curr, amt := range availableMap {
		available = append(available, domain.WalletBalanceItem{
			Currency: curr,
			Amount:   amt,
		})
	}
	if len(available) == 0 {
		available = append(available, domain.WalletBalanceItem{
			Currency: "ETB",
			Amount:   0,
		})
	}

	var pending []domain.WalletBalanceItem
	for curr, amt := range pendingMap {
		pending = append(pending, domain.WalletBalanceItem{
			Currency: curr,
			Amount:   amt,
		})
	}
	if len(pending) == 0 {
		pending = append(pending, domain.WalletBalanceItem{
			Currency: "ETB",
			Amount:   0,
		})
	}

	return &domain.WalletBalanceResponse{
		Object:      "balance",
		Environment: env,
		MerchantID:  merchantID,
		Available:   available,
		Pending:     pending,
	}, nil
}

func (o *PaymentOrchestratorImpl) GetWalletTransactions(ctx context.Context, apiKey string, currency string, limit int, afterCursor string) (*domain.WalletTransactionsResponse, error) {
	isValid, merchantID, env, err := o.merchant.ValidateApiKey(ctx, apiKey)
	if err != nil || !isValid {
		return nil, errors.New("invalid api key")
	}

	if limit <= 0 || limit > 100 {
		limit = 20
	}

	txns, nextCursor, hasMore, err := o.ledger.GetTransactions(ctx, merchantID, env, currency, limit, afterCursor)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch transactions: %w", err)
	}

	return &domain.WalletTransactionsResponse{
		Object:     "list",
		Data:       txns,
		HasMore:    hasMore,
		NextCursor: nextCursor,
	}, nil
}

// routeCorridor asks routing-service for the payment's corridor; the corridor's
// collection provider replaces whatever the request named.
func (o *PaymentOrchestratorImpl) routeCorridor(ctx context.Context, p *domain.Payment, settlementCurrency string, checkOnly bool) error {
	var tier int32
	if !strings.EqualFold(p.Environment, "TEST") {
		profile, err := o.merchant.GetMerchantProfile(ctx, p.MerchantID)
		if err != nil {
			return fmt.Errorf("merchant KYC tier: %w", err)
		}
		tier = profile.KycTier
	}
	c, err := o.routing.ResolveCorridor(ctx, domain.CorridorRequest{
		MerchantID: p.MerchantID, PaymentID: p.ID, PayerCountry: p.PayerCountry,
		SourceCurrency: p.Currency, SettlementCurrency: strings.ToUpper(settlementCurrency), Amount: p.Amount,
		Environment: p.Environment, KycTier: tier, CheckOnly: checkOnly,
	})
	if err != nil {
		return err
	}
	providerID := domain.ProviderIDForCode(c.CollectProvider)
	p.ProviderID = &providerID
	p.PaymentMethod = c.CollectProvider
	p.CorridorID, p.OfficialRates, p.PayoutProvider = c.ID, c.OfficialRates, c.PayoutProvider
	if c.CollectTimeoutMin > 0 {
		until := time.Now().Add(time.Duration(c.CollectTimeoutMin) * time.Minute)
		p.CollectUntil = &until
	}
	p.PayoutTimeoutMin, p.PayoutRetries, p.ReturnAfterMin = c.PayoutTimeoutMin, c.PayoutRetries, c.ReturnAfterMin
	return nil
}

// lockFX binds an exchange rate to the payment: the merchant's quote (fxLockID)
// or, without one, the current rate. fx-service lets a lock fund one payment only.
// It returns the FX margin in the settlement currency.
func (o *PaymentOrchestratorImpl) lockFX(ctx context.Context, p *domain.Payment, settlementCurrency, fxLockID string) (int64, error) {
	tgt := strings.ToUpper(settlementCurrency)
	lockID := fxLockID
	if lockID == "" {
		q, err := o.fx.LockRate(ctx, domain.FXRequest{Official: p.OfficialRates, CorridorID: p.CorridorID, Environment: p.Environment, Source: p.Currency, Target: tgt, Amount: p.Amount})
		if err != nil {
			return 0, err
		}
		lockID = q.LockID
	}
	q, err := o.fx.ConsumeLock(ctx, lockID, p.CorridorID, p.Currency, tgt, p.Amount, p.ID)
	if err != nil {
		return 0, err
	}
	p.IsCrossBorder = true
	p.SettlementCurrency = tgt
	p.SettlementAmount = q.ConvertedAmount
	p.FxLockID = lockID
	p.FxRate = q.Rate
	p.SettlementStatus = domain.SettlementPending
	p.RecordLeg(domain.PaymentLeg{
		Leg: domain.LegFX, Status: domain.LegPending, ExternalRef: lockID,
		Amount: q.ConvertedAmount, Currency: tgt, CostAmount: q.SpreadCost, CostCurrency: tgt, CostSource: domain.CostActual,
	})
	return q.SpreadCost, nil
}

// startSettlement opens the SETTLEMENT leg for what the merchant was credited.
// It stays PENDING, and nothing is paid out, until liquidity-service has the
// money for it in the merchant's country.
func (o *PaymentOrchestratorImpl) startSettlement(p *domain.Payment, credit int64) {
	p.StartLeg(domain.PaymentLeg{Leg: domain.LegSettlement, Status: domain.LegPending, Amount: credit, Currency: p.SettlementCurrency})
}

// recordCollectionResult stores the provider's reference and fee on the collection leg.
func (o *PaymentOrchestratorImpl) recordCollectionResult(p *domain.Payment, r domain.ProviderResult) {
	if !p.IsCrossBorder {
		return
	}
	leg := domain.PaymentLeg{
		Leg: domain.LegCollection, Status: domain.LegPending, ProviderCode: p.PaymentMethod,
		ExternalRef: r.ExternalRef, Amount: p.Amount, Currency: p.Currency,
	}
	if r.Fee > 0 {
		leg.CostAmount, leg.CostCurrency, leg.CostSource = r.Fee, p.Currency, domain.CostActual
	}
	p.RecordLeg(leg)
}

// trackCrossBorder keeps the legs in step with the payment state. Queued leg
// changes are written in the same transaction as the state change.
func (o *PaymentOrchestratorImpl) trackCrossBorder(p *domain.Payment, next domain.PaymentState) {
	if !p.IsCrossBorder {
		return
	}
	now := time.Now()
	collection := domain.PaymentLeg{Leg: domain.LegCollection, ProviderCode: p.PaymentMethod, Amount: p.Amount, Currency: p.Currency}
	switch next {
	case domain.StateProcessing:
		collection.Status = domain.LegPending
		p.StartLeg(collection)
	case domain.StateSucceeded:
		collection.Status, collection.CompletedAt = domain.LegCompleted, &now
		collection.ExternalRef = p.ProviderTxID
		p.RecordLeg(collection)
		p.RecordLeg(domain.PaymentLeg{Leg: domain.LegFX, Status: domain.LegCompleted, CompletedAt: &now})
		p.QueueEvent(p.SettlementEvent(domain.EventCollected))
		p.QueueEvent(p.SettlementEvent(domain.EventFXBooked))
	case domain.StateFailed:
		collection.Status, collection.CompletedAt = domain.LegFailed, &now
		p.RecordLeg(collection)
		p.RecordLeg(domain.PaymentLeg{Leg: domain.LegFX, Status: domain.LegFailed, CompletedAt: &now})
		p.SettlementStatus = domain.SettlementFailed
	}
}

// QuoteFX locks the current rate for an amount so the payer sees the price
// before paying. The lock ID is then passed as fxLockId when creating the
// payment. The payer's country finds the corridor, whose spread applies.
func (o *PaymentOrchestratorImpl) QuoteFX(ctx context.Context, apiKey, payerCountry, src, tgt string, amount int64) (*domain.FXQuote, error) {
	if o.fx == nil || o.routing == nil {
		return nil, domain.ErrCrossBorderUnavailable
	}
	ok, merchantID, env, err := o.merchant.ValidateApiKey(ctx, apiKey)
	if err != nil || !ok {
		return nil, errors.New("invalid api key")
	}
	if amount <= 0 || strings.EqualFold(src, tgt) {
		return nil, domain.ErrFXQuote
	}
	if payerCountry == "" {
		return nil, domain.ErrPayerCountryRequired
	}
	p := &domain.Payment{
		ID: uuid.Must(uuid.NewV7()), MerchantID: merchantID, Environment: env, Amount: amount,
		Currency: strings.ToUpper(src), PayerCountry: strings.ToUpper(payerCountry),
	}
	if err := o.routeCorridor(ctx, p, tgt, true); err != nil {
		return nil, err
	}
	return o.fx.LockRate(ctx, domain.FXRequest{Official: p.OfficialRates, CorridorID: p.CorridorID, Environment: p.Environment, Source: p.Currency, Target: strings.ToUpper(tgt), Amount: amount})
}

package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"payment-gateway/go-msisdn"
	"payment-gateway/payment-service/internal/domain"
)

// WithCheckout enables the hosted checkout. ttl is how long a payer can start
// to pay.
func WithCheckout(repo domain.CheckoutRepository, ttl time.Duration) Option {
	return func(o *PaymentOrchestratorImpl) { o.checkouts, o.checkoutTTL = repo, ttl }
}

// maxAttempts is how many payments a session can have. Each one sends a prompt
// to a phone, and anybody with the link can start one.
const maxAttempts = 10

func (o *PaymentOrchestratorImpl) CreateCheckoutSession(ctx context.Context, req *domain.CheckoutSessionRequest) (*domain.CheckoutSession, error) {
	if o.checkouts == nil {
		return nil, errors.New("checkout sessions are not configured")
	}
	merchantID, env := req.MerchantID, o.publicEnv
	if req.APIKey != "" {
		ok, id, keyEnv, err := o.merchant.ValidateApiKey(ctx, req.APIKey)
		if err != nil {
			return nil, fmt.Errorf("failed to validate api key: %w", err)
		}
		if !ok {
			return nil, domain.ErrInvalidAPIKey
		}
		merchantID, env = id, keyEnv
	} else if _, err := o.GetPublicMerchantProfile(ctx, merchantID); err != nil {
		return nil, err
	}
	s := &domain.CheckoutSession{
		ID: uuid.Must(uuid.NewV7()), MerchantID: merchantID, IdempotencyKey: req.IdempotencyKey, Environment: env,
		Amount: req.Amount, Currency: strings.ToUpper(req.Currency), MerchantReference: req.MerchantReference, CustomerID: req.CustomerID,
		ReturnURL: req.ReturnURL, CancelURL: req.CancelURL, ExpiresAt: time.Now().Add(o.checkoutTTL).UTC(),
	}
	got, err := o.checkouts.Create(ctx, s)
	if err != nil {
		return nil, fmt.Errorf("store checkout: %w", err)
	}
	if got.Environment != env || got.Amount != s.Amount || got.Currency != s.Currency || got.MerchantReference != s.MerchantReference {
		return nil, domain.ErrIdempotencyMismatch
	}
	return got, nil
}

// GetCheckout returns what the payer's page shows.
func (o *PaymentOrchestratorImpl) GetCheckout(ctx context.Context, id uuid.UUID) (*domain.CheckoutView, error) {
	v, err := o.checkoutState(ctx, id)
	if err != nil {
		return nil, err
	}
	merchant, err := o.merchant.GetMerchantProfile(ctx, v.Session.MerchantID)
	if err != nil {
		return nil, fmt.Errorf("merchant: %w", err)
	}
	if v.MerchantName = merchant.PublicName(); v.MerchantName == "" {
		return nil, errors.New("the merchant has no name to show")
	}
	if v.Ended || running(v.Payment) {
		return v, nil
	}
	v.Options, err = o.payerOptions(ctx, v.Session, merchant)
	return v, err
}

func (o *PaymentOrchestratorImpl) checkoutState(ctx context.Context, id uuid.UUID) (*domain.CheckoutView, error) {
	if o.checkouts == nil {
		return nil, domain.ErrCheckoutNotFound
	}
	s, err := o.checkouts.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	payments, err := o.checkouts.Payments(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("payments of checkout: %w", err)
	}
	v := &domain.CheckoutView{Session: s}
	if len(payments) > 0 {
		v.Payment = &payments[0]
		if v.Payment.Status == domain.StateCreated && time.Since(v.Payment.CreatedAt) > domain.StartWithin {
			if err := o.FailUnstarted(ctx, v.Payment.ID); err != nil {
				return nil, err
			}
			if v.Payment, err = o.repo.GetPaymentByID(ctx, v.Payment.ID, ""); err != nil {
				return nil, fmt.Errorf("payment of checkout: %w", err)
			}
		}
	}
	v.Ended = !running(v.Payment) && (len(payments) >= maxAttempts || !time.Now().Before(s.ExpiresAt))
	v.Attempts = len(payments)
	return v, nil
}

// running: the payment succeeded or can still do so, so there must be no other one.
func running(p *domain.Payment) bool {
	return p != nil && p.Status != domain.StateFailed && p.Status != domain.StateCancelled && p.Status != domain.StateExpired
}

// payerOptions are the countries the payer can pay from now. The merchant's own
// one has the methods that are switched on for the merchant.
func (o *PaymentOrchestratorImpl) payerOptions(ctx context.Context, s *domain.CheckoutSession, merchant *domain.MerchantProfile) ([]domain.PayerOption, error) {
	if o.routing == nil {
		return nil, domain.ErrCrossBorderUnavailable
	}
	options, err := o.routing.PayerOptions(ctx, domain.PayerOptionsRequest{
		MerchantID: s.MerchantID, HomeCountry: merchant.Country, Currency: s.Currency, Environment: s.Environment, KycTier: merchant.KycTier,
	})
	if err != nil {
		return nil, fmt.Errorf("payer options: %w", err)
	}
	config, err := o.getMerchantConfigWithCache(ctx, s.MerchantID)
	if err != nil {
		return nil, err
	}
	out := []domain.PayerOption{}
	for _, opt := range options {
		if opt.Corridor == "" {
			opt.Methods = homeMethods(config.EnabledPaymentMethods, opt.Country, opt.Methods)
		} else if o.fx == nil {
			continue
		}
		if opt.Phone, err = msisdn.FormatOf(opt.Country); err != nil || len(opt.Methods) == 0 {
			continue // nobody there can be asked to pay
		}
		for i := range opt.Methods {
			opt.Methods[i].Prefixes = opt.Phone.Wallets[opt.Methods[i].Scheme]
		}
		out = append(out, opt)
	}
	return out, nil
}

// PayerCountries are where payers of a merchant can pay from now, for what the
// merchant is paid in.
func (o *PaymentOrchestratorImpl) PayerCountries(ctx context.Context, merchantID uuid.UUID, environment string) (string, []domain.PayerOption, error) {
	merchant, err := o.merchant.GetMerchantProfile(ctx, merchantID)
	if err != nil {
		return "", nil, fmt.Errorf("merchant: %w", err)
	}
	s := &domain.CheckoutSession{MerchantID: merchantID, Environment: environment, Currency: merchant.DefaultCurrency}
	options, err := o.payerOptions(ctx, s, merchant)
	return merchant.DefaultCurrency, options, err
}

// homeMethods joins the methods switched on for a merchant with the country's
// schemes. A method that is not in the catalog keeps its own code.
func homeMethods(enabled []string, country string, schemes []domain.PayerMethod) []domain.PayerMethod {
	out := []domain.PayerMethod{}
	for _, code := range enabled {
		m := domain.PayerMethod{Code: strings.ToUpper(code)}
		for _, s := range schemes {
			names := append([]string{s.Scheme, strings.TrimSuffix(s.Scheme, "_"+strings.ToLower(country))}, s.Rails...)
			if domain.MethodEnabled(names, code) {
				m.Scheme, m.Name, m.Type = s.Scheme, s.Name, s.Type
				break
			}
		}
		out = append(out, m)
	}
	return out
}

// QuoteCheckout prices the session for a payer: what it costs in the payer's
// currency so that the merchant's price is covered.
func (o *PaymentOrchestratorImpl) QuoteCheckout(ctx context.Context, id uuid.UUID, choice domain.PayerChoice) (*domain.Quote, error) {
	if o.quotes == nil {
		return nil, errors.New("quotes are not configured")
	}
	v, err := o.GetCheckout(ctx, id)
	if err != nil {
		return nil, err
	}
	switch {
	case running(v.Payment):
		return nil, domain.ErrPaymentNotPayable
	case v.Ended:
		return nil, domain.ErrCheckoutEnded
	}
	for _, opt := range v.Options {
		if opt.Country != strings.ToUpper(choice.Country) || opt.Currency != strings.ToUpper(choice.Currency) {
			continue
		}
		for _, m := range opt.Methods {
			if m.Code != choice.Method {
				continue
			}
			req := &domain.QuoteRequest{PayerCountry: opt.Country, Currency: opt.Currency, SettlementCurrency: v.Session.Currency, SessionID: &id, Scheme: m.Scheme, PaymentMethod: m.Code}
			if opt.Corridor == "" {
				req.Amount = v.Session.Amount
			} else {
				req.Receive = v.Session.Amount
			}
			return o.quote(ctx, v.Session.MerchantID, v.Session.Environment, req)
		}
	}
	return nil, domain.ErrPayerOption
}

// PayCheckout makes the payment a quote was given for and asks the payer's
// phone for it. While another payment of the session is under way, it returns that.
func (o *PaymentOrchestratorImpl) PayCheckout(ctx context.Context, id uuid.UUID, req *domain.CheckoutPayment) (*domain.Payment, error) {
	if o.quotes == nil {
		return nil, domain.ErrQuoteInvalid
	}
	v, err := o.checkoutState(ctx, id)
	if err != nil {
		return nil, err
	}
	s := v.Session
	switch {
	case running(v.Payment):
		return v.Payment, nil
	case v.Ended:
		return nil, domain.ErrCheckoutEnded
	}
	q, err := o.quotes.GetQuote(ctx, req.QuoteID, s.MerchantID, s.Environment)
	if err != nil {
		return nil, fmt.Errorf("get quote: %w", err)
	}
	if q == nil || !sameSession(q.CheckoutSessionID, &id) {
		return nil, domain.ErrQuoteInvalid
	}
	if q.PaymentID != nil { // used, perhaps by a second tap a moment ago
		if p, err := o.repo.GetPaymentByID(ctx, *q.PaymentID, ""); err == nil && running(p) {
			return p, nil
		}
		return nil, domain.ErrQuoteInvalid
	}
	phone, err := msisdn.Normalize(req.Phone, q.PayerCountry)
	if err != nil {
		return nil, domain.ErrPhone
	}
	if missing := missingDetails(q.PayerDetails, req.Payer); len(missing) > 0 {
		return nil, &domain.ComplianceRefusal{Code: domain.CodeDetails, Message: "The law asks who pays. Add the missing details.", Missing: missing}
	}
	// Two requests at once have the same key, so they make one payment.
	hash := sha256.Sum256([]byte(id.String()))
	res, err := o.pay(ctx, &domain.PaymentRequest{
		IdempotencyKey: fmt.Sprintf("checkout:%s:%d", id, v.Attempts), MerchantID: s.MerchantID, Environment: s.Environment,
		MerchantReference: s.MerchantReference, CustomerID: s.CustomerID, ReturnURL: s.ReturnURL, CancelURL: s.CancelURL, IPAddress: req.IPAddress,
		Amount: q.PayerAmount, Currency: q.PayerCurrency, SettlementCurrency: q.MerchantCurrency, PayerCountry: q.PayerCountry, PayerPhone: phone,
		PaymentMethod: q.PaymentMethod, ProviderID: domain.ProviderIDForCode(q.PaymentMethod), Payer: req.Payer, QuoteID: q.ID, SessionID: &id, Scheme: q.Scheme,
	}, hex.EncodeToString(hash[:]))
	if err != nil {
		return nil, err
	}
	if res.Code != "" {
		return nil, &domain.ComplianceRefusal{Code: res.Code, Message: res.Reason, Missing: res.Missing}
	}
	return o.repo.GetPaymentByID(ctx, res.PaymentID, "")
}

// missingDetails finds what the payer plainly did not fill in. compliance-service
// checks the rest; asking here saves a failed payment.
func missingDetails(needed []string, payer domain.PayerDetails) []string {
	var out []string
	for _, d := range needed {
		if d == domain.DetailName && len(strings.Fields(payer.Name)) < 2 ||
			d == domain.DetailBirthDate && strings.TrimSpace(payer.BirthDate+payer.IDNumber+payer.Address) == "" {
			out = append(out, d)
		}
	}
	return out
}

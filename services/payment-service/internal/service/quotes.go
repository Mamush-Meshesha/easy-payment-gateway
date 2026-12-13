package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"payment-gateway/go-money"
	"payment-gateway/payment-service/internal/domain"
)

// WithQuotes enables the quote API. ttl is how long a domestic quote holds; a
// cross-border quote holds as long as its exchange rate.
func WithQuotes(repo domain.QuoteRepository, ttl time.Duration) Option {
	return func(o *PaymentOrchestratorImpl) { o.quotes, o.quoteTTL = repo, ttl }
}

// CreateQuote prices a payment without making it: the same route, limit, fee
// and rate checks as the payment itself, on a draft. It does not hold a part of
// the corridor's daily limit, so the payment can still be refused for that.
func (o *PaymentOrchestratorImpl) CreateQuote(ctx context.Context, req *domain.QuoteRequest) (*domain.Quote, error) {
	if o.quotes == nil {
		return nil, errors.New("quotes are not configured")
	}
	ok, merchantID, env, err := o.merchant.ValidateApiKey(ctx, req.APIKey)
	if err != nil {
		return nil, fmt.Errorf("failed to validate api key: %w", err)
	}
	if !ok {
		return nil, domain.ErrInvalidAPIKey
	}
	return o.quote(ctx, merchantID, env, req)
}

func (o *PaymentOrchestratorImpl) quote(ctx context.Context, merchantID uuid.UUID, env string, req *domain.QuoteRequest) (*domain.Quote, error) {
	p := &domain.Payment{
		ID: uuid.Must(uuid.NewV7()), MerchantID: merchantID, Environment: env, Amount: req.Amount, Scheme: req.Scheme,
		Currency: strings.ToUpper(req.Currency), PaymentMethod: req.PaymentMethod, PayerCountry: strings.ToUpper(req.PayerCountry),
	}
	var lock *domain.FXQuote
	settlement := strings.ToUpper(req.SettlementCurrency)
	if settlement != "" && settlement != p.Currency {
		if o.fx == nil || o.routing == nil {
			return nil, domain.ErrCrossBorderUnavailable
		}
		if p.PayerCountry == "" {
			return nil, domain.ErrPayerCountryRequired
		}
		if err := o.routeCorridor(ctx, p, settlement, true); err != nil {
			return nil, err
		}
		var err error
		if lock, err = o.fx.LockRate(ctx, domain.FXRequest{Official: p.OfficialRates, CorridorID: p.CorridorID, Environment: p.Environment, Source: p.Currency, Target: settlement, Amount: req.Amount, Receive: req.Receive}); err != nil {
			return nil, err
		}
		if req.Receive > 0 { // the amount is known only now: check the corridor's limits
			p.Amount = lock.Amount
			corridor := p.CorridorID
			if err := o.routeCorridor(ctx, p, settlement, true); err != nil {
				return nil, err
			}
			if p.CorridorID != corridor {
				return nil, domain.ErrNoCorridor
			}
		}
	} else {
		settlement = p.Currency
		config, err := o.getMerchantConfigWithCache(ctx, merchantID)
		if err != nil {
			return nil, fmt.Errorf("failed to get merchant config: %w", err)
		}
		if !domain.MethodEnabled(config.EnabledPaymentMethods, p.PaymentMethod) {
			return nil, domain.ErrMethodNotEnabled
		}
		id := domain.ProviderIDForCode(p.PaymentMethod)
		p.ProviderID = &id
	}
	method := p.PaymentMethod
	if _, err := o.collectionRails(ctx, p); err != nil {
		return nil, err
	}
	p.PaymentMethod = method // the corridor's own method sets the price, whichever rail collects
	price, err := o.price(ctx, p)
	if err != nil {
		return nil, err
	}
	fee := p.FeeAmount
	q := &domain.Quote{
		ID: p.ID, MerchantID: merchantID, Environment: env,
		PayerAmount: p.Amount, PayerCurrency: p.Currency, PayerCountry: p.PayerCountry, PaymentMethod: p.PaymentMethod,
		MerchantAmount: p.Amount, MerchantCurrency: settlement, FeeAmount: fee, TaxAmount: p.TaxAmount, TaxCountry: p.TaxCountry,
		CorridorID: p.CorridorID, CheckoutSessionID: req.SessionID, Scheme: p.Scheme, ExpiresAt: time.Now().Add(o.quoteTTL).UTC(),
	}
	limit := domain.LimitRequest{Environment: env, MerchantID: merchantID, MerchantCurrency: settlement}
	if lock != nil {
		q.MerchantAmount, q.FxRate, q.FxPivot, q.FxMargin = lock.ConvertedAmount, lock.Rate, lock.Pivot, lock.SpreadCost
		p.SettlementCurrency, p.SettlementAmount, p.FxRate = settlement, lock.ConvertedAmount, lock.Rate
		q.FxLockID, q.ExpiresAt, q.OfficialRates = lock.LockID, lock.ExpiresAt, lock.OfficialRates
	}
	limit.MerchantAmount = q.MerchantAmount
	if q.CrossBorder() {
		limit.PayerCountry, limit.Amount, limit.Currency = p.PayerCountry, p.Amount, p.Currency
	}
	if q.PayerDetails, err = o.withinLimit(ctx, limit); err != nil {
		return nil, err
	}
	if q.MerchantAmount = money.AfterFee(q.MerchantAmount, p.Amount, fee); q.MerchantAmount <= 0 {
		return nil, domain.ErrAmountTooSmall
	}
	if err := o.checkMargin(ctx, p, price, q.FxMargin); err != nil {
		return nil, err
	}
	q.Economics = p.Economics
	if err := o.quotes.CreateQuote(ctx, q); err != nil {
		return nil, fmt.Errorf("store quote: %w", err)
	}
	return q, nil
}

// price sets the platform fee of a payment and the tax in it, in its currency.
func (o *PaymentOrchestratorImpl) price(ctx context.Context, p *domain.Payment) (*domain.PricingResponse, error) {
	var volume int64
	if o.volumeWindow > 0 {
		v, err := o.repo.SucceededVolume(ctx, p.MerchantID, p.Environment, p.Currency, time.Now().Add(-o.volumeWindow))
		if err != nil {
			return nil, fmt.Errorf("volume for pricing: %w", err)
		}
		volume = v
	}
	merchant, err := o.merchant.GetMerchantProfile(ctx, p.MerchantID)
	if err != nil {
		return nil, fmt.Errorf("merchant country for tax: %w", err)
	}
	fee, err := o.pricing.CalculateFee(ctx, domain.FeeRequest{
		MerchantID: p.MerchantID, CorridorID: p.CorridorID, PaymentMethod: p.PaymentMethod, Amount: p.Amount, Currency: p.Currency,
		RollingVolume: volume, TaxCountry: merchant.Country,
	})
	if err != nil {
		return nil, err
	}
	p.FeeAmount, p.TaxAmount, p.TaxCountry = fee.TotalFee, fee.Tax, ""
	if fee.Tax > 0 {
		p.TaxCountry = merchant.Country
	}
	return fee, nil
}

// checkMargin works out what the payment is expected to cost and leave us, and
// refuses one that would cost more than it earns, unless its price allows that.
// fxMargin is in the settlement currency. When a partner's cost is not
// configured the margin is unknown; that refuses LIVE cross-border payments.
func (o *PaymentOrchestratorImpl) checkMargin(ctx context.Context, p *domain.Payment, price *domain.PricingResponse, fxMargin int64) error {
	legs := []domain.LegCost{{Leg: domain.LegCollection, Partner: p.PaymentMethod, Currency: p.Currency, Amount: p.Amount}}
	crossBorder := p.CorridorID != ""
	if crossBorder {
		legs = append(legs,
			// The route is picked later, so the dearest one counts.
			domain.LegCost{Leg: domain.LegSettlement, Currency: p.Currency, Amount: p.Amount - p.FeeAmount},
			domain.LegCost{Leg: domain.LegPayout, Partner: p.PayoutProvider, Currency: p.SettlementCurrency, Amount: money.AfterFee(p.SettlementAmount, p.Amount, p.FeeAmount)})
	}
	estimates, err := o.pricing.EstimateCosts(ctx, legs)
	if err != nil {
		return fmt.Errorf("expected costs: %w", err)
	}
	var known []domain.LegCost
	for i, c := range estimates {
		if c != nil {
			known = append(known, *c)
		} else if crossBorder && !strings.EqualFold(p.Environment, "TEST") {
			return fmt.Errorf("%w: %s", domain.ErrCostUnknown, legs[i].Leg)
		}
	}
	p.ExpectedCosts = known
	if len(known) < len(legs) {
		return nil
	}
	if err := p.SetMargin(known, fxMargin); err != nil {
		return err
	}
	if *p.Margin < 0 && !price.AllowBelowCost {
		return domain.ErrBelowCost
	}
	return nil
}

// setPrice fixes the payment's fee before anything is collected, so a payment
// without a price never charges the payer. With a quote the fee is the quote's,
// and the quote is used up; its margin was checked when it was made, so the
// price returned is nil.
func (o *PaymentOrchestratorImpl) setPrice(ctx context.Context, p *domain.Payment, q *domain.Quote) (price *domain.PricingResponse, err error) {
	now := time.Now().UTC()
	if q != nil {
		if p.CorridorID != q.CorridorID {
			return nil, fmt.Errorf("%w: its corridor changed", domain.ErrQuoteMismatch)
		}
		if err := o.quotes.UseQuote(ctx, q.ID, p.ID, now); err != nil {
			return nil, err
		}
		p.FeeAmount, p.TaxAmount, p.TaxCountry, p.Economics, p.QuoteID = q.FeeAmount, q.TaxAmount, q.TaxCountry, q.Economics, &q.ID
	} else if price, err = o.price(ctx, p); err != nil {
		return nil, err
	}
	if p.FeeAmount >= p.Amount {
		return nil, domain.ErrAmountTooSmall
	}
	p.PricedAt = &now
	return price, nil
}

// quoteFor returns the quote a payment request names, after checking that the
// request has exactly its terms. A used quote passes: the request may be a
// retry, and setPrice refuses it for a new payment.
func (o *PaymentOrchestratorImpl) quoteFor(ctx context.Context, req *domain.PaymentRequest) (*domain.Quote, error) {
	if req.QuoteID == uuid.Nil {
		return nil, nil
	}
	if o.quotes == nil {
		return nil, domain.ErrQuoteInvalid
	}
	q, err := o.quotes.GetQuote(ctx, req.QuoteID, req.MerchantID, req.Environment)
	if err != nil {
		return nil, fmt.Errorf("get quote: %w", err)
	}
	if q == nil || !sameSession(q.CheckoutSessionID, req.SessionID) || (q.PaymentID == nil && !time.Now().Before(q.ExpiresAt)) {
		return nil, domain.ErrQuoteInvalid
	}
	settlement := req.SettlementCurrency
	if settlement == "" {
		settlement = req.Currency
	}
	for _, f := range []struct {
		name string
		same bool
	}{
		{"amount", req.Amount == q.PayerAmount},
		{"currency", strings.EqualFold(req.Currency, q.PayerCurrency)},
		{"settlementCurrency", strings.EqualFold(settlement, q.MerchantCurrency)},
		{"payerCountry", strings.EqualFold(req.PayerCountry, q.PayerCountry)},
		// The corridor picks a cross-border payment's method.
		{"paymentMethod", q.CrossBorder() || domain.MethodEnabled([]string{q.PaymentMethod}, req.PaymentMethod)},
		{"fxLockId", req.FxLockID == ""}, // the quote has its own
	} {
		if !f.same {
			return nil, fmt.Errorf("%w: %s", domain.ErrQuoteMismatch, f.name)
		}
	}
	return q, nil
}

func sameSession(a, b *uuid.UUID) bool {
	return a == nil && b == nil || a != nil && b != nil && *a == *b
}

// priceFailure is the reason stored on a payment that could not be priced.
func priceFailure(err error) string {
	for _, known := range []error{domain.ErrNoPrice, domain.ErrAmountTooSmall, domain.ErrBelowCost, domain.ErrCostUnknown, domain.ErrQuoteInvalid, domain.ErrQuoteMismatch} {
		if errors.Is(err, known) {
			return known.Error()
		}
	}
	return "Pricing unavailable"
}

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
	p := &domain.Payment{
		ID: uuid.Must(uuid.NewV7()), MerchantID: merchantID, Environment: env, Amount: req.Amount,
		Currency: strings.ToUpper(req.Currency), PaymentMethod: req.PaymentMethod, PayerCountry: strings.ToUpper(req.PayerCountry),
	}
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
	fee, err := o.price(ctx, p)
	if err != nil {
		return nil, err
	}
	q := &domain.Quote{
		ID: p.ID, MerchantID: merchantID, Environment: env,
		PayerAmount: p.Amount, PayerCurrency: p.Currency, PayerCountry: p.PayerCountry, PaymentMethod: p.PaymentMethod,
		MerchantAmount: p.Amount, MerchantCurrency: settlement, FeeAmount: fee,
		CorridorID: p.CorridorID, ExpiresAt: time.Now().Add(o.quoteTTL).UTC(),
	}
	if q.CrossBorder() {
		lock, err := o.fx.LockRate(ctx, domain.FXRequest{Official: p.OfficialRates, CorridorID: p.CorridorID, Environment: p.Environment, Source: p.Currency, Target: settlement, Amount: p.Amount})
		if err != nil {
			return nil, err
		}
		q.MerchantAmount, q.FxRate, q.FxPivot, q.FxMargin = lock.ConvertedAmount, lock.Rate, lock.Pivot, lock.SpreadCost
		q.FxLockID, q.ExpiresAt, q.OfficialRates = lock.LockID, lock.ExpiresAt, lock.OfficialRates
	}
	if q.MerchantAmount = money.AfterFee(q.MerchantAmount, p.Amount, fee); q.MerchantAmount <= 0 {
		return nil, domain.ErrAmountTooSmall
	}
	if err := o.quotes.CreateQuote(ctx, q); err != nil {
		return nil, fmt.Errorf("store quote: %w", err)
	}
	return q, nil
}

// price returns the platform fee of a payment, in its currency.
func (o *PaymentOrchestratorImpl) price(ctx context.Context, p *domain.Payment) (int64, error) {
	var volume int64
	if o.volumeWindow > 0 {
		v, err := o.repo.SucceededVolume(ctx, p.MerchantID, p.Environment, p.Currency, time.Now().Add(-o.volumeWindow))
		if err != nil {
			return 0, fmt.Errorf("volume for pricing: %w", err)
		}
		volume = v
	}
	fee, err := o.pricing.CalculateFee(ctx, p.MerchantID, p.PaymentMethod, p.Amount, p.Currency, volume)
	if err != nil {
		return 0, err
	}
	return fee.PlatformCut, nil
}

// setPrice fixes the payment's fee before anything is collected, so a payment
// without a price never charges the payer. With a quote the fee is the quote's,
// and the quote is used up.
func (o *PaymentOrchestratorImpl) setPrice(ctx context.Context, p *domain.Payment, q *domain.Quote) error {
	now := time.Now().UTC()
	fee := int64(0)
	if q != nil {
		if p.CorridorID != q.CorridorID {
			return fmt.Errorf("%w: its corridor changed", domain.ErrQuoteMismatch)
		}
		if err := o.quotes.UseQuote(ctx, q.ID, p.ID, now); err != nil {
			return err
		}
		fee, p.QuoteID = q.FeeAmount, &q.ID
	} else {
		var err error
		if fee, err = o.price(ctx, p); err != nil {
			return err
		}
	}
	if fee >= p.Amount {
		return domain.ErrAmountTooSmall
	}
	p.FeeAmount, p.PricedAt = fee, &now
	return nil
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
	if q == nil || (q.PaymentID == nil && !time.Now().Before(q.ExpiresAt)) {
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

// priceFailure is the reason stored on a payment that could not be priced.
func priceFailure(err error) string {
	for _, known := range []error{domain.ErrNoPrice, domain.ErrAmountTooSmall, domain.ErrQuoteInvalid, domain.ErrQuoteMismatch} {
		if errors.Is(err, known) {
			return known.Error()
		}
	}
	return "Pricing unavailable"
}

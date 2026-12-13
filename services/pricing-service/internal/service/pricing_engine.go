package service

import (
	"context"
	"fmt"
	"strings"

	"payment-gateway/pricing-service/internal/domain"
)

type PricingEngineImpl struct {
	repo  domain.PriceFinder
	taxes TaxFinder
}

// TaxFinder is what the fee needs from the settings.
type TaxFinder interface {
	Taxes(ctx context.Context, country string) ([]domain.Tax, error)
}

func NewPricingEngine(repo domain.PriceFinder, taxes TaxFinder) *PricingEngineImpl {
	return &PricingEngineImpl{repo: repo, taxes: taxes}
}

// CalculateFee prices a payment from the price list, in integers:
// fee = round_half_up(amount × rate_bps / 10000) + fixed_fee, kept between the
// price's least and highest fee, plus the taxes of the merchant's country. It
// never exceeds the amount.
func (e *PricingEngineImpl) CalculateFee(ctx context.Context, req domain.CalculateFeeRequest) (*domain.CalculateFeeResponse, error) {
	currency := strings.ToUpper(strings.TrimSpace(req.Currency))
	switch {
	case req.Amount <= 0:
		return nil, fmt.Errorf("%w: amount must be positive", domain.ErrInvalidRequest)
	case len(currency) != 3:
		return nil, fmt.Errorf("%w: currency %q", domain.ErrInvalidRequest, req.Currency)
	case req.RollingVolume < 0:
		return nil, fmt.Errorf("%w: rolling volume must not be negative", domain.ErrInvalidRequest)
	}

	price, err := e.repo.FindPrice(ctx, req.MerchantID, strings.ToLower(req.CorridorID), currency, strings.ToUpper(strings.TrimSpace(req.PaymentMethod)), req.RollingVolume)
	if err != nil {
		return nil, fmt.Errorf("find price: %w", err)
	}
	if price == nil {
		return nil, fmt.Errorf("%w for %s", domain.ErrNoPrice, currency)
	}

	fee := percentOf(req.Amount, price.RateBps) + price.FixedFee
	if fee < price.MinFee {
		fee = price.MinFee
	}
	if price.MaxFee > 0 && fee > price.MaxFee {
		fee = price.MaxFee
	}
	if fee > req.Amount {
		fee = req.Amount // a fee never exceeds the payment
	}
	rules := []string{fmt.Sprintf("price:%s rate_bps=%d fixed=%d min=%d max=%d min_volume=%d",
		price.ID, price.RateBps, price.FixedFee, price.MinFee, price.MaxFee, price.MinVolume)}

	var tax int64
	if req.TaxCountry != "" {
		taxes, err := e.taxes.Taxes(ctx, req.TaxCountry)
		if err != nil {
			return nil, fmt.Errorf("taxes: %w", err)
		}
		for _, t := range taxes {
			tax += percentOf(fee, t.RateBps)
			rules = append(rules, fmt.Sprintf("tax:%s %s rate_bps=%d", t.Country, t.Name, t.RateBps))
		}
	}
	if fee+tax > req.Amount {
		tax = req.Amount - fee
	}

	return &domain.CalculateFeeResponse{
		TotalFee:       fee + tax,
		PlatformCut:    fee,
		Tax:            tax,
		MerchantCut:    req.Amount - fee - tax,
		AllowBelowCost: price.AllowBelowCost,
		AppliedRules:   rules,
	}, nil
}

// percentOf returns amount × bps / 10000, rounded half up, without floats.
// Split so large amounts cannot overflow int64.
func percentOf(amount, bps int64) int64 {
	whole := (amount / 10000) * bps
	rest := (amount%10000)*bps + 5000
	return whole + rest/10000
}

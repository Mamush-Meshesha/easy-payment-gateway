package service

import (
	"context"
	"fmt"
	"strings"

	"payment-gateway/pricing-service/internal/domain"
)

type PricingEngineImpl struct {
	repo domain.PriceFinder
}

func NewPricingEngine(repo domain.PriceFinder) *PricingEngineImpl {
	return &PricingEngineImpl{repo: repo}
}

// CalculateFee prices a payment from the price list, in integers:
// fee = round_half_up(amount × rate_bps / 10000) + fixed_fee, capped at the amount.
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

	price, err := e.repo.FindPrice(ctx, req.MerchantID, currency, strings.ToUpper(strings.TrimSpace(req.PaymentMethod)), req.RollingVolume)
	if err != nil {
		return nil, fmt.Errorf("find price: %w", err)
	}
	if price == nil {
		return nil, fmt.Errorf("%w for %s", domain.ErrNoPrice, currency)
	}

	fee := percentOf(req.Amount, price.RateBps) + price.FixedFee
	if fee > req.Amount {
		fee = req.Amount // a fee never exceeds the payment
	}

	return &domain.CalculateFeeResponse{
		TotalFee:    fee,
		PlatformCut: fee,
		MerchantCut: req.Amount - fee,
		AppliedRules: []string{fmt.Sprintf("price:%s rate_bps=%d fixed=%d min_volume=%d",
			price.ID, price.RateBps, price.FixedFee, price.MinVolume)},
	}, nil
}

// percentOf returns amount × bps / 10000, rounded half up, without floats.
// Split so large amounts cannot overflow int64.
func percentOf(amount, bps int64) int64 {
	whole := (amount / 10000) * bps
	rest := (amount%10000)*bps + 5000
	return whole + rest/10000
}

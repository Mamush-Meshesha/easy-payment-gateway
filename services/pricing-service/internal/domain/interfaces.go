package domain

import "context"

// PriceFinder is what fee calculation needs.
type PriceFinder interface {
	// FindPrice returns the most specific price for the request (merchant over
	// default, named method over any, highest tier reached), or nil if none.
	FindPrice(ctx context.Context, merchantID, currency, paymentMethod string, volume int64) (*Price, error)
}

type PricingRepository interface {
	PriceFinder

	// Price list administration. Each change and its history entry are
	// written in one transaction.
	ListPrices(ctx context.Context, f PriceFilter) ([]Price, error)
	CreatePrice(ctx context.Context, p *Price, reason string) error
	UpdatePrice(ctx context.Context, id string, rateBps, fixedFee int64, actor, reason string) (*Price, error)
	DeletePrice(ctx context.Context, id, actor, reason string) error
	ListPriceChanges(ctx context.Context, currency string, limit int) ([]PriceChange, error)
}

type PricingEngine interface {
	CalculateFee(ctx context.Context, req CalculateFeeRequest) (*CalculateFeeResponse, error)
}

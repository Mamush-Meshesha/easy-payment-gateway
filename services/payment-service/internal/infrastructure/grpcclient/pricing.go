package grpcclient

import (
	"context"
	"fmt"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	grpcauth "payment-gateway/go-grpc-auth"
	"payment-gateway/payment-service/internal/domain"
	pbPricing "payment-gateway/pricing-service/pb"
)

type PricingClientImpl struct {
	client pbPricing.PricingServiceClient
}

func NewPricingClient(target string) (domain.PricingClient, error) {
	creds, err := grpcauth.LoadTLSCredentials(caCert, clientCert, clientKey)
	if err != nil {
		return nil, fmt.Errorf("failed to load client credentials: %w", err)
	}
	conn, err := grpc.Dial(target, grpc.WithTransportCredentials(creds))
	if err != nil {
		return nil, err
	}
	return &PricingClientImpl{client: pbPricing.NewPricingServiceClient(conn)}, nil
}

const pricingTimeout = 3 * time.Second

func (c *PricingClientImpl) CalculateFee(ctx context.Context, r domain.FeeRequest) (*domain.PricingResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, pricingTimeout)
	defer cancel()
	res, err := c.client.CalculateFee(ctx, &pbPricing.CalculateFeeRequest{
		MerchantId: r.MerchantID.String(), CorridorId: r.CorridorID, PaymentMethod: r.PaymentMethod,
		Amount: r.Amount, Currency: r.Currency, RollingVolume: r.RollingVolume, TaxCountry: r.TaxCountry,
	})
	if status.Code(err) == codes.FailedPrecondition {
		return nil, fmt.Errorf("%w: %s", domain.ErrNoPrice, status.Convert(err).Message())
	}
	if err != nil {
		return nil, err
	}
	return &domain.PricingResponse{TotalFee: res.TotalFee, Tax: res.Tax, AllowBelowCost: res.AllowBelowCost}, nil
}

func (c *PricingClientImpl) EstimateCosts(ctx context.Context, legs []domain.LegCost) ([]*domain.LegCost, error) {
	ctx, cancel := context.WithTimeout(ctx, pricingTimeout)
	defer cancel()
	req := &pbPricing.EstimateCostsRequest{}
	for _, l := range legs {
		req.Items = append(req.Items, &pbPricing.CostItem{Leg: l.Leg, Partner: l.Partner, Currency: l.Currency, Amount: l.Amount})
	}
	res, err := c.client.EstimateCosts(ctx, req)
	if err != nil {
		return nil, err
	}
	if len(res.Costs) != len(legs) {
		return nil, fmt.Errorf("pricing-service answered %d costs for %d legs", len(res.Costs), len(legs))
	}
	out := make([]*domain.LegCost, len(legs))
	for i, cost := range res.Costs {
		if cost.Known {
			out[i] = &domain.LegCost{Leg: legs[i].Leg, Partner: cost.Partner, Currency: legs[i].Currency, Amount: cost.Amount}
		}
	}
	return out, nil
}

func (c *PricingClientImpl) SplitRevenue(ctx context.Context, corridorID string, fee int64) ([]domain.PartnerShare, error) {
	ctx, cancel := context.WithTimeout(ctx, pricingTimeout)
	defer cancel()
	res, err := c.client.SplitRevenue(ctx, &pbPricing.SplitRevenueRequest{CorridorId: corridorID, Fee: fee})
	if err != nil {
		return nil, err
	}
	var out []domain.PartnerShare
	for _, p := range res.Parts {
		out = append(out, domain.PartnerShare{Party: p.Party, Amount: p.Amount})
	}
	return out, nil
}

package grpc

import (
	"context"
	"errors"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"payment-gateway/pricing-service/internal/domain"
	pb "payment-gateway/pricing-service/pb"
)

// Price list administration; the gRPC policy limits these to admin-service.

func adminError(err error) error {
	switch {
	case errors.Is(err, domain.ErrInvalidRequest):
		return status.Error(codes.InvalidArgument, err.Error())
	case errors.Is(err, domain.ErrPriceNotFound):
		return status.Error(codes.NotFound, err.Error())
	case errors.Is(err, domain.ErrPriceExists):
		return status.Error(codes.AlreadyExists, err.Error())
	default:
		return status.Error(codes.Internal, err.Error())
	}
}

func toPB(p *domain.Price) *pb.Price {
	if p == nil {
		return nil
	}
	return &pb.Price{
		Id: p.ID, MerchantId: p.MerchantID, Currency: p.Currency, PaymentMethod: p.PaymentMethod,
		MinVolume: p.MinVolume, RateBps: p.RateBps, FixedFee: p.FixedFee,
		UpdatedAt: p.UpdatedAt.UnixMilli(), UpdatedBy: p.UpdatedBy,
		CorridorId: p.CorridorID, MinFee: p.MinFee, MaxFee: p.MaxFee, AllowBelowCost: p.AllowBelowCost,
	}
}

func (h *PricingGrpcHandler) ListPrices(ctx context.Context, req *pb.ListPricesRequest) (*pb.ListPricesResponse, error) {
	prices, err := h.admin.List(ctx, req.Currency, req.MerchantId)
	if err != nil {
		return nil, adminError(err)
	}
	out := &pb.ListPricesResponse{Prices: make([]*pb.Price, 0, len(prices))}
	for i := range prices {
		out.Prices = append(out.Prices, toPB(&prices[i]))
	}
	return out, nil
}

func (h *PricingGrpcHandler) CreatePrice(ctx context.Context, req *pb.CreatePriceRequest) (*pb.Price, error) {
	p, err := h.admin.Create(ctx, domain.Price{
		MerchantID: req.MerchantId, Currency: req.Currency, PaymentMethod: req.PaymentMethod,
		MinVolume: req.MinVolume, RateBps: req.RateBps, FixedFee: req.FixedFee, UpdatedBy: req.ActorId,
		CorridorID: req.CorridorId, MinFee: req.MinFee, MaxFee: req.MaxFee, AllowBelowCost: req.AllowBelowCost,
	}, req.Reason)
	if err != nil {
		return nil, adminError(err)
	}
	return toPB(p), nil
}

func (h *PricingGrpcHandler) UpdatePrice(ctx context.Context, req *pb.UpdatePriceRequest) (*pb.Price, error) {
	p, err := h.admin.Update(ctx, req.Id, domain.Charges{
		RateBps: req.RateBps, FixedFee: req.FixedFee, MinFee: req.MinFee, MaxFee: req.MaxFee, AllowBelowCost: req.AllowBelowCost,
	}, req.ActorId, req.Reason)
	if err != nil {
		return nil, adminError(err)
	}
	return toPB(p), nil
}

func (h *PricingGrpcHandler) DeletePrice(ctx context.Context, req *pb.DeletePriceRequest) (*pb.DeletePriceResponse, error) {
	if err := h.admin.Delete(ctx, req.Id, req.ActorId, req.Reason); err != nil {
		return nil, adminError(err)
	}
	return &pb.DeletePriceResponse{}, nil
}

func (h *PricingGrpcHandler) ListPriceChanges(ctx context.Context, req *pb.ListPriceChangesRequest) (*pb.ListPriceChangesResponse, error) {
	changes, err := h.admin.Changes(ctx, req.Currency, int(req.Limit))
	if err != nil {
		return nil, adminError(err)
	}
	out := &pb.ListPriceChangesResponse{Changes: make([]*pb.PriceChange, 0, len(changes))}
	for _, c := range changes {
		out.Changes = append(out.Changes, &pb.PriceChange{
			Id: c.ID, PriceId: c.PriceID, Action: c.Action, Before: toPB(c.Before), After: toPB(c.After),
			ActorId: c.ActorID, Reason: c.Reason, ChangedAt: c.ChangedAt.UnixMilli(),
		})
	}
	return out, nil
}

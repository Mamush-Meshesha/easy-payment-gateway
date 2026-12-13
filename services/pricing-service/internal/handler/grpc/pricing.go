package grpc

import (
	"context"
	"errors"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"payment-gateway/pricing-service/internal/domain"
	"payment-gateway/pricing-service/internal/service"
	pb "payment-gateway/pricing-service/pb"
)

type PricingGrpcHandler struct {
	pb.UnimplementedPricingServiceServer
	engine   domain.PricingEngine
	admin    *service.PriceAdmin
	settings *service.Settings
}

func NewPricingGrpcHandler(engine domain.PricingEngine, admin *service.PriceAdmin, settings *service.Settings) *PricingGrpcHandler {
	return &PricingGrpcHandler{engine: engine, admin: admin, settings: settings}
}

func (h *PricingGrpcHandler) CalculateFee(ctx context.Context, req *pb.CalculateFeeRequest) (*pb.CalculateFeeResponse, error) {
	resp, err := h.engine.CalculateFee(ctx, domain.CalculateFeeRequest{
		MerchantID:    req.MerchantId,
		PaymentMethod: req.PaymentMethod,
		Amount:        req.Amount,
		Currency:      req.Currency,
		RollingVolume: req.RollingVolume,
		CorridorID:    req.CorridorId,
		TaxCountry:    req.TaxCountry,
	})
	switch {
	case errors.Is(err, domain.ErrNoPrice):
		return nil, status.Error(codes.FailedPrecondition, err.Error())
	case errors.Is(err, domain.ErrInvalidRequest):
		return nil, status.Error(codes.InvalidArgument, err.Error())
	case err != nil:
		return nil, status.Error(codes.Internal, err.Error())
	}

	return &pb.CalculateFeeResponse{
		TotalFee:     resp.TotalFee,
		PlatformCut:  resp.PlatformCut,
		MerchantCut:  resp.MerchantCut,
		AppliedRules: resp.AppliedRules,
		Tax:          resp.Tax, AllowBelowCost: resp.AllowBelowCost,
	}, nil
}

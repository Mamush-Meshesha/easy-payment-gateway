package grpc

import (
	"context"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"payment-gateway/fx-service/internal/engine"
	pb "payment-gateway/fx-service/proto"
	authcontext "payment-gateway/go-grpc-auth"
)

type FxGrpcServer struct {
	pb.UnimplementedFxServiceServer
	engine *engine.FXEngine
}

func NewFxGrpcServer() *FxGrpcServer {
	return &FxGrpcServer{
		engine: engine.NewFXEngine(),
	}
}

func (s *FxGrpcServer) GetEngine() *engine.FXEngine {
	return s.engine
}

func (s *FxGrpcServer) GetExchangeRate(ctx context.Context, req *pb.GetExchangeRateRequest) (*pb.GetExchangeRateResponse, error) {
	rc, _ := authcontext.GetRequestContext(ctx)
	if rc == nil {
		rc, _ = authcontext.ExtractRequestContext(ctx)
	}

	if req.SourceCurrency == "" || req.TargetCurrency == "" {
		return nil, status.Error(codes.InvalidArgument, "source and target currencies are required")
	}

	effectiveRate, _, err := s.engine.GetRate(req.SourceCurrency, req.TargetCurrency)
	if err != nil {
		return nil, status.Errorf(codes.NotFound, "unsupported currency pair: %v", err)
	}

	return &pb.GetExchangeRateResponse{
		Rate:      effectiveRate,
		Timestamp: time.Now().Unix(),
		Provider:  "nbe-interbank-fx",
	}, nil
}

func (s *FxGrpcServer) LockExchangeRate(ctx context.Context, req *pb.LockExchangeRateRequest) (*pb.LockExchangeRateResponse, error) {
	rc, _ := authcontext.GetRequestContext(ctx)
	if rc == nil {
		rc, _ = authcontext.ExtractRequestContext(ctx)
	}

	if req.SourceCurrency == "" || req.TargetCurrency == "" {
		return nil, status.Error(codes.InvalidArgument, "source and target currencies are required")
	}

	quote, err := s.engine.LockRate(req.SourceCurrency, req.TargetCurrency, req.Amount)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to lock rate: %v", err)
	}

	return &pb.LockExchangeRateResponse{
		LockId:    quote.LockID,
		Rate:      quote.EffectiveRate,
		ExpiresAt: quote.ExpiresAt.Unix(),
	}, nil
}


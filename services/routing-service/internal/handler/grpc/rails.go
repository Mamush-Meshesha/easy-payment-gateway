package grpc

import (
	"context"
	"errors"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"payment-gateway/routing-service/internal/engine"
	pb "payment-gateway/routing-service/proto"
)

func railStatus(err error) error {
	switch {
	case errors.Is(err, engine.ErrNoRail):
		return status.Error(codes.NotFound, err.Error())
	case errors.Is(err, engine.ErrSchemeDisabled):
		return status.Error(codes.FailedPrecondition, err.Error())
	case errors.Is(err, engine.ErrAmountOutOfRange):
		return status.Error(codes.OutOfRange, err.Error())
	case errors.Is(err, engine.ErrInvalidRail):
		return status.Error(codes.InvalidArgument, err.Error())
	}
	return status.Error(codes.Internal, "rail store error")
}

func (s *RoutingGrpcServer) ResolveRails(ctx context.Context, req *pb.ResolveRailsRequest) (*pb.ResolveRailsResponse, error) {
	st, err := s.store()
	if err != nil {
		return nil, err
	}
	scheme, rails, err := st.ResolveRails(engine.RailRequest{
		Method: req.Method, ProviderID: req.ProviderId, Country: req.Country, Currency: req.Currency,
		Direction: req.Direction, Amount: req.Amount, Environment: req.Environment,
	})
	if err != nil {
		return nil, railStatus(err)
	}
	out := &pb.ResolveRailsResponse{Scheme: scheme}
	for _, r := range rails {
		out.Rails = append(out.Rails, &pb.RailChoice{Rail: r.Rail, Healthy: r.Healthy})
	}
	return out, nil
}

func (s *RoutingGrpcServer) RecordRailResult(ctx context.Context, req *pb.RecordRailResultRequest) (*pb.RecordRailResultResponse, error) {
	st, err := s.store()
	if err != nil {
		return nil, err
	}
	if err := st.RecordRailResult(engine.RailResult{
		Rail: req.Rail, Direction: req.Direction, Environment: req.Environment,
		OK: req.Ok, Latency: time.Duration(req.LatencyMs) * time.Millisecond,
	}); err != nil {
		return nil, railStatus(err)
	}
	return &pb.RecordRailResultResponse{}, nil
}

func (s *RoutingGrpcServer) GetDisputeRules(ctx context.Context, req *pb.GetDisputeRulesRequest) (*pb.GetDisputeRulesResponse, error) {
	st, err := s.store()
	if err != nil {
		return nil, err
	}
	sc, err := st.DisputeRules(req.Method, req.ProviderId, req.Country, req.Currency)
	if err != nil {
		return nil, railStatus(err)
	}
	return &pb.GetDisputeRulesResponse{Scheme: sc.Code, ResponseDays: sc.DisputeResponseDays}, nil
}

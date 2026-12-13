package grpc

import (
	"context"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	authcontext "payment-gateway/go-grpc-auth"
	"payment-gateway/routing-service/internal/engine"
	pb "payment-gateway/routing-service/proto"
)

type RoutingGrpcServer struct {
	pb.UnimplementedRoutingServiceServer
	engine    *engine.RoutingEngine
	corridors *engine.CorridorStore // nil: corridor RPCs answer Unavailable
}

func NewRoutingGrpcServer(corridors *engine.CorridorStore) *RoutingGrpcServer {
	return &RoutingGrpcServer{
		engine:    engine.NewRoutingEngine(),
		corridors: corridors,
	}
}

func (s *RoutingGrpcServer) GetEngine() *engine.RoutingEngine {
	return s.engine
}

func (s *RoutingGrpcServer) DetermineRoute(ctx context.Context, req *pb.DetermineRouteRequest) (*pb.DetermineRouteResponse, error) {
	rc, _ := authcontext.GetRequestContext(ctx)
	if rc == nil {
		rc, _ = authcontext.ExtractRequestContext(ctx)
	}

	if req.Bin == "" {
		return nil, status.Error(codes.InvalidArgument, "BIN is required")
	}

	route := s.engine.DetermineOptimalRoute(req.Bin, req.Currency, req.Amount, req.MerchantId)

	return &pb.DetermineRouteResponse{
		ProviderId:   route.ProviderID,
		RouteReason:  route.RouteReason,
		EstimatedFee: route.EstimatedFee,
	}, nil
}

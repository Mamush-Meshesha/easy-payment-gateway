package grpcserver

import (
	"context"
	"log"
	"net"
	"strings"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/reflection"
	"google.golang.org/grpc/status"

	grpcauth "payment-gateway/go-grpc-auth"
	rpb "payment-gateway/reconciliation-service/proto"
	"payment-gateway/settlement-service/internal/domain"
	pb "payment-gateway/settlement-service/proto"
)

type SettlementReadGrpcServer struct {
	pb.UnimplementedSettlementReadServiceServer
	repo domain.PayoutRepository
}

func NewSettlementReadGrpcServer(repo domain.PayoutRepository) *SettlementReadGrpcServer {
	return &SettlementReadGrpcServer{repo: repo}
}

// GetSettlements lists the merchant's payouts in the request's environment, newest first.
func (s *SettlementReadGrpcServer) GetSettlements(ctx context.Context, req *pb.GetSettlementsRequest) (*pb.GetSettlementsResponse, error) {
	if err := grpcauth.RequireMerchant(ctx, req.MerchantId); err != nil {
		return nil, status.Error(codes.PermissionDenied, "unauthorized access to merchant data")
	}

	merchantID, err := uuid.Parse(req.MerchantId)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, "invalid merchant id")
	}

	limit := int(req.Limit)
	if limit == 0 {
		limit = 50
	}
	offset := int(req.Offset)

	// Payouts are listed for the caller's environment only; TEST and LIVE never mix.
	reqCtx, _ := grpcauth.GetRequestContext(ctx)
	if reqCtx == nil || (reqCtx.Environment != "TEST" && reqCtx.Environment != "LIVE") {
		return nil, status.Error(codes.InvalidArgument, "environment must be TEST or LIVE")
	}

	payouts, total, err := s.repo.ListMerchantPayouts(ctx, merchantID, reqCtx.Environment, limit, offset)
	if err != nil {
		return nil, status.Error(codes.Internal, "failed to get settlements")
	}

	var pbSettlements []*pb.Settlement
	for _, p := range payouts {
		pbSettlements = append(pbSettlements, &pb.Settlement{
			Id:                 p.ID.String(),
			MerchantId:         p.MerchantID.String(),
			Amount:             p.Amount,
			Currency:           p.Currency,
			Status:             string(p.Status),
			DestinationAccount: maskAccount(p.DestinationToken),
			CreatedAt:          p.CreatedAt.Format("2006-01-02T15:04:05Z07:00"),
			UpdatedAt:          p.UpdatedAt.Format("2006-01-02T15:04:05Z07:00"),
		})
	}

	return &pb.GetSettlementsResponse{
		Settlements: pbSettlements,
		Total:       int32(total),
	}, nil
}

func StartGrpcServer(repo domain.PayoutRepository, port string) {
	lis, err := net.Listen("tcp", port)
	if err != nil {
		log.Fatalf("failed to listen: %v", err)
	}

	s, err := grpcauth.NewServerFromEnv(grpcauth.GlobalPolicy)
	if err != nil {
		log.Fatalf("gRPC server: %v", err)
	}

	pb.RegisterSettlementReadServiceServer(s, NewSettlementReadGrpcServer(repo))
	rpb.RegisterMovementSourceServer(s, &MovementGrpcServer{repo: repo})
	reflection.Register(s)

	log.Printf("Settlement Read gRPC server listening at %v", lis.Addr())
	if err := s.Serve(lis); err != nil {
		log.Fatalf("failed to serve: %v", err)
	}
}

// maskAccount keeps the last 4 characters of a destination, enough to recognise it.
func maskAccount(v string) string {
	const visible = 4
	if len(v) <= visible {
		return strings.Repeat("•", len(v))
	}
	return "••••" + v[len(v)-visible:]
}

package grpcserver

import (
	"context"
	"errors"
	"log"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"payment-gateway/payment-service/internal/domain"
	pb "payment-gateway/payment-service/proto"
)

const maxStatuses = 500

// PaymentComplianceGrpcServer serves compliance-service (the only caller the
// service policy allows).
type PaymentComplianceGrpcServer struct {
	pb.UnimplementedPaymentComplianceServiceServer
	repo         domain.PaymentRepository
	orchestrator domain.PaymentOrchestrator
}

func NewPaymentComplianceGrpcServer(repo domain.PaymentRepository, o domain.PaymentOrchestrator) *PaymentComplianceGrpcServer {
	return &PaymentComplianceGrpcServer{repo: repo, orchestrator: o}
}

func (s *PaymentComplianceGrpcServer) ResolveReview(ctx context.Context, req *pb.ResolveReviewRequest) (*pb.ResolveReviewResponse, error) {
	id, err := uuid.Parse(req.PaymentId)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, "payment_id must be a UUID")
	}
	// A collection that has begun is finished, also when the caller stops waiting.
	state, err := s.orchestrator.ResolveReview(context.WithoutCancel(ctx), id, req.Release)
	switch {
	case errors.Is(err, domain.ErrPaymentNotFound):
		return nil, status.Error(codes.NotFound, "payment not found")
	case errors.Is(err, domain.ErrOptimisticLockFailed):
		return nil, status.Error(codes.Aborted, "the payment changed at the same time")
	case err != nil:
		log.Printf("[ERROR] resolve review of %s: %v", id, err)
		return nil, status.Error(codes.Unavailable, "the decision could not be applied yet")
	}
	return &pb.ResolveReviewResponse{Status: string(state)}, nil
}

func (s *PaymentComplianceGrpcServer) GetPaymentStatuses(ctx context.Context, req *pb.GetPaymentStatusesRequest) (*pb.GetPaymentStatusesResponse, error) {
	if len(req.PaymentIds) > maxStatuses {
		return nil, status.Errorf(codes.InvalidArgument, "at most %d payments at once", maxStatuses)
	}
	ids := make([]uuid.UUID, 0, len(req.PaymentIds))
	for _, v := range req.PaymentIds {
		id, err := uuid.Parse(v)
		if err != nil {
			return nil, status.Error(codes.InvalidArgument, "payment_ids must be UUIDs")
		}
		ids = append(ids, id)
	}
	states, err := s.repo.GetPaymentStatuses(ctx, ids)
	if err != nil {
		log.Printf("[ERROR] payment statuses: %v", err)
		return nil, status.Error(codes.Internal, "statuses could not be read")
	}
	res := &pb.GetPaymentStatusesResponse{}
	for id, state := range states {
		res.Payments = append(res.Payments, &pb.PaymentStatusEntry{PaymentId: id.String(), Status: string(state)})
	}
	return res, nil
}

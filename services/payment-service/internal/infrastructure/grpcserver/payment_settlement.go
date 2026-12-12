package grpcserver

import (
	"context"
	"errors"
	"log"
	"strings"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"payment-gateway/payment-service/internal/domain"
	pb "payment-gateway/payment-service/proto"
)

const maxPayoutsDue = 100

// PaymentSettlementGrpcServer serves settlement-service (the only caller the
// service policy allows).
type PaymentSettlementGrpcServer struct {
	pb.UnimplementedPaymentSettlementServiceServer
	repo domain.SettlementRepository
}

func NewPaymentSettlementGrpcServer(repo domain.SettlementRepository) *PaymentSettlementGrpcServer {
	return &PaymentSettlementGrpcServer{repo: repo}
}

func validEnvironment(env string) error {
	if env != "TEST" && env != "LIVE" {
		return status.Error(codes.InvalidArgument, "environment must be TEST or LIVE")
	}
	return nil
}

func (s *PaymentSettlementGrpcServer) ListPayoutsDue(ctx context.Context, req *pb.ListPayoutsDueRequest) (*pb.ListPayoutsDueResponse, error) {
	if err := validEnvironment(req.Environment); err != nil {
		return nil, err
	}
	if req.Limit < 1 || req.Limit > maxPayoutsDue {
		return nil, status.Errorf(codes.InvalidArgument, "limit must be 1 to %d", maxPayoutsDue)
	}
	after := uuid.Nil
	if req.AfterPaymentId != "" {
		id, err := uuid.Parse(req.AfterPaymentId)
		if err != nil {
			return nil, status.Error(codes.InvalidArgument, "invalid after_payment_id")
		}
		after = id
	}
	due, err := s.repo.ListPayoutsDue(ctx, req.Environment, after, int(req.Limit))
	if err != nil {
		return nil, settlementError(err)
	}
	out := &pb.ListPayoutsDueResponse{}
	for _, d := range due {
		p := &pb.PayoutDue{
			PaymentId: d.PaymentID.String(), MerchantId: d.MerchantID.String(), Amount: d.Amount, Currency: d.Currency,
			Attempt: d.Attempt, TimeoutMin: d.TimeoutMin,
		}
		if d.RetryAt != nil {
			p.RetryAt = d.RetryAt.UTC().Format(time.RFC3339)
		}
		out.Payouts = append(out.Payouts, p)
	}
	return out, nil
}

func (s *PaymentSettlementGrpcServer) GetUnpaidAmount(ctx context.Context, req *pb.GetUnpaidAmountRequest) (*pb.GetUnpaidAmountResponse, error) {
	if err := validEnvironment(req.Environment); err != nil {
		return nil, err
	}
	merchantID, err := uuid.Parse(req.MerchantId)
	if err != nil || req.Currency == "" {
		return nil, status.Error(codes.InvalidArgument, "merchant_id and currency are required")
	}
	amount, err := s.repo.UnpaidAmount(ctx, merchantID, req.Environment, strings.ToUpper(req.Currency))
	if err != nil {
		return nil, settlementError(err)
	}
	return &pb.GetUnpaidAmountResponse{Amount: amount}, nil
}

func (s *PaymentSettlementGrpcServer) RecordPayout(ctx context.Context, req *pb.RecordPayoutRequest) (*pb.RecordPayoutResponse, error) {
	id, err := uuid.Parse(req.PaymentId)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, "invalid payment_id")
	}
	if _, ok := domain.SettlementStatusForPayout(req.Status); !ok || req.Fee < 0 || req.Attempt < 1 {
		return nil, status.Error(codes.InvalidArgument, "status must be PENDING, COMPLETED or FAILED, attempt at least 1, and fee not negative")
	}
	if err := s.repo.RecordPayout(ctx, domain.PayoutUpdate{
		PaymentID: id, Attempt: req.Attempt, Status: req.Status, ProviderCode: req.ProviderCode, ExternalRef: req.ExternalRef, Fee: req.Fee, FundsHeld: req.FundsHeld,
	}); err != nil {
		return nil, settlementError(err)
	}
	return &pb.RecordPayoutResponse{}, nil
}

func settlementError(err error) error {
	switch {
	case errors.Is(err, domain.ErrPaymentNotFound):
		return status.Error(codes.NotFound, "payment not found")
	case errors.Is(err, domain.ErrInvalidState):
		return status.Error(codes.FailedPrecondition, err.Error())
	}
	log.Printf("[ERROR] payment settlement: %v", err)
	return status.Error(codes.Internal, "internal error")
}

// PaymentDisputeGrpcServer serves dispute-service (the only caller the service
// policy allows).
type PaymentDisputeGrpcServer struct {
	pb.UnimplementedPaymentDisputeServiceServer
	orchestrator domain.PaymentOrchestrator
}

func NewPaymentDisputeGrpcServer(o domain.PaymentOrchestrator) *PaymentDisputeGrpcServer {
	return &PaymentDisputeGrpcServer{orchestrator: o}
}

func (s *PaymentDisputeGrpcServer) GetDisputeTerms(ctx context.Context, req *pb.GetDisputeTermsRequest) (*pb.GetDisputeTermsResponse, error) {
	id, err := uuid.Parse(req.PaymentId)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, "invalid payment_id")
	}
	t, err := s.orchestrator.DisputeTerms(ctx, id, req.Amount)
	switch {
	case err == nil:
	case errors.Is(err, domain.ErrPaymentNotFound):
		return nil, status.Error(codes.NotFound, "payment not found")
	case errors.Is(err, domain.ErrInvalidState), errors.Is(err, domain.ErrRefundAmount):
		return nil, status.Error(codes.FailedPrecondition, err.Error())
	default:
		log.Printf("[ERROR] dispute terms of %s: %v", id, err)
		return nil, status.Error(codes.Unavailable, "the hold cannot be priced now")
	}
	p := t.Payment
	out := &pb.GetDisputeTermsResponse{
		MerchantId: p.MerchantID.String(), Environment: p.Environment, Currency: p.Currency, Method: p.PaymentMethod, PayerCountry: p.PayerCountry,
		HoldAmount: t.Hold.MerchantAmount, HoldCurrency: t.Hold.MerchantCurrency, FxRate: t.Hold.FxRate, Covered: t.Hold.Covered,
	}
	if p.ProviderID != nil {
		out.ProviderId = p.ProviderID.String()
	}
	return out, nil
}

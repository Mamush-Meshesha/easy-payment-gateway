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
	after, err := pageStart(req.Environment, req.AfterPaymentId, req.Limit)
	if err != nil {
		return nil, err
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

// PaymentLiquidityGrpcServer serves liquidity-service (the only caller the
// service policy allows).
type PaymentLiquidityGrpcServer struct {
	pb.UnimplementedPaymentLiquidityServiceServer
	repo domain.LiquidityRepository
}

func NewPaymentLiquidityGrpcServer(repo domain.LiquidityRepository) *PaymentLiquidityGrpcServer {
	return &PaymentLiquidityGrpcServer{repo: repo}
}

func (s *PaymentLiquidityGrpcServer) ListSettlementsDue(ctx context.Context, req *pb.ListSettlementsDueRequest) (*pb.ListSettlementsDueResponse, error) {
	after, err := pageStart(req.Environment, req.AfterPaymentId, req.Limit)
	if err != nil {
		return nil, err
	}
	due, err := s.repo.ListSettlementsDue(ctx, req.Environment, after, int(req.Limit))
	if err != nil {
		return nil, settlementError(err)
	}
	out := &pb.ListSettlementsDueResponse{}
	for _, d := range due {
		out.Settlements = append(out.Settlements, &pb.SettlementDue{
			PaymentId: d.PaymentID.String(), CorridorId: d.CorridorID, SourceCurrency: d.SourceCurrency, SourceAmount: d.SourceAmount,
			TargetCurrency: d.TargetCurrency, TargetAmount: d.TargetAmount,
		})
	}
	return out, nil
}

func (s *PaymentLiquidityGrpcServer) CompleteSettlement(ctx context.Context, req *pb.CompleteSettlementRequest) (*pb.CompleteSettlementResponse, error) {
	id, err := uuid.Parse(req.PaymentId)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, "invalid payment_id")
	}
	if err := s.repo.CompleteSettlement(ctx, id, req.ProviderCode, req.Reference); err != nil {
		return nil, settlementError(err)
	}
	return &pb.CompleteSettlementResponse{}, nil
}

func (s *PaymentLiquidityGrpcServer) ExpectSettlement(ctx context.Context, req *pb.ExpectSettlementRequest) (*pb.ExpectSettlementResponse, error) {
	id, err := uuid.Parse(req.PaymentId)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, "invalid payment_id")
	}
	at, err := time.Parse(time.RFC3339, req.ExpectedAt)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, "invalid expected_at")
	}
	if err := s.repo.ExpectSettlement(ctx, id, at); err != nil {
		return nil, settlementError(err)
	}
	return &pb.ExpectSettlementResponse{}, nil
}

func (s *PaymentLiquidityGrpcServer) GetPayoutOutcomes(ctx context.Context, req *pb.GetPayoutOutcomesRequest) (*pb.GetPayoutOutcomesResponse, error) {
	if len(req.PaymentIds) == 0 || len(req.PaymentIds) > maxPayoutsDue {
		return nil, status.Errorf(codes.InvalidArgument, "1 to %d payment_ids are required", maxPayoutsDue)
	}
	ids := make([]uuid.UUID, 0, len(req.PaymentIds))
	for _, v := range req.PaymentIds {
		id, err := uuid.Parse(v)
		if err != nil {
			return nil, status.Error(codes.InvalidArgument, "invalid payment id")
		}
		ids = append(ids, id)
	}
	list, err := s.repo.PayoutOutcomes(ctx, ids)
	if err != nil {
		return nil, settlementError(err)
	}
	out := &pb.GetPayoutOutcomesResponse{}
	for _, o := range list {
		r := &pb.PayoutOutcome{PaymentId: o.PaymentID.String(), SettlementStatus: o.SettlementStatus}
		if o.PaidAt != nil {
			r.PaidAt = o.PaidAt.UTC().Format(time.RFC3339Nano)
		}
		out.Outcomes = append(out.Outcomes, r)
	}
	return out, nil
}

// pageStart checks a page request and returns the payment it starts after.
func pageStart(environment, after string, limit int32) (uuid.UUID, error) {
	if err := validEnvironment(environment); err != nil {
		return uuid.Nil, err
	}
	if limit < 1 || limit > maxPayoutsDue {
		return uuid.Nil, status.Errorf(codes.InvalidArgument, "limit must be 1 to %d", maxPayoutsDue)
	}
	if after == "" {
		return uuid.Nil, nil
	}
	id, err := uuid.Parse(after)
	if err != nil {
		return uuid.Nil, status.Error(codes.InvalidArgument, "invalid after_payment_id")
	}
	return id, nil
}

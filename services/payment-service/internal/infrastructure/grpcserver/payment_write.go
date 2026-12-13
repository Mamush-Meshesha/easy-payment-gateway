package grpcserver

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"slices"
	"strings"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	grpcauth "payment-gateway/go-grpc-auth"
	"payment-gateway/payment-service/internal/domain"
	pb "payment-gateway/payment-service/proto"
)

type PaymentWriteGrpcServer struct {
	pb.UnimplementedPaymentWriteServiceServer
	repo         domain.PaymentRepository
	orchestrator domain.PaymentOrchestrator
}

func NewPaymentWriteGrpcServer(repo domain.PaymentRepository, orchestrator domain.PaymentOrchestrator) *PaymentWriteGrpcServer {
	return &PaymentWriteGrpcServer{
		repo:         repo,
		orchestrator: orchestrator,
	}
}

func (s *PaymentWriteGrpcServer) ExecutePayment(ctx context.Context, req *pb.ExecutePaymentRequest) (*pb.ExecutePaymentResponse, error) {
	reqCtx, err := grpcauth.ExtractRequestContext(ctx)
	if err != nil {
		return nil, status.Error(codes.Unauthenticated, "missing request context")
	}

	// Tenant Isolation Check
	isSuperAdmin := false
	for _, role := range reqCtx.Roles {
		if role == "SUPER_ADMIN" {
			isSuperAdmin = true
			break
		}
	}

	if reqCtx.MerchantId != req.MerchantId && !isSuperAdmin {
		return nil, status.Error(codes.PermissionDenied, "tenant isolation violation")
	}

	merchantID, err := uuid.Parse(req.MerchantId)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, "invalid merchant_id")
	}

	// Default to LIVE for billing triggered payments, unless in test env
	// (simplified for now, ideally derived from merchant context)
	env := "LIVE"

	paymentReq := &domain.PaymentRequest{
		IdempotencyKey:    req.IdempotencyKey,
		MerchantID:        merchantID,
		Environment:       env,
		APIKey:            "",                 // Bypass API key validation since we are S2S via gRPC mTLS
		MerchantReference: req.IdempotencyKey, // Use idem key as ref
		Amount:            req.Amount,
		Currency:          req.Currency,
		CustomerID:        "",
		IPAddress:         "127.0.0.1",
		PaymentMethod:     "TOKEN",
		ProviderID:        uuid.Nil, // Should be resolved in orchestrator
	}

	// Construct a payload hash (simplified)
	payloadHash := "s2s_grpc_" + req.IdempotencyKey

	resp, err := s.orchestrator.ProcessPayment(ctx, paymentReq, payloadHash)
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}

	return &pb.ExecutePaymentResponse{
		PaymentId: resp.PaymentID.String(),
		Status:    string(resp.Status),
	}, nil
}

// ResolveReturn goes on with a failed return to a payer; super admins only.
func (s *PaymentWriteGrpcServer) ResolveReturn(ctx context.Context, req *pb.ResolveReturnRequest) (*pb.ResolveReturnResponse, error) {
	reqCtx, err := grpcauth.ExtractRequestContext(ctx)
	if err != nil || !slices.Contains(reqCtx.Roles, "SUPER_ADMIN") {
		return nil, status.Error(codes.PermissionDenied, "super admins only")
	}
	if err := validEnvironment(reqCtx.Environment); err != nil {
		return nil, err
	}
	id, err := uuid.Parse(req.PaymentId)
	reference := strings.TrimSpace(req.BankReference)
	if err != nil || (req.Action != "RETRY" && req.Action != "PAID") || (req.Action == "PAID") != (reference != "") {
		return nil, status.Error(codes.InvalidArgument, "a payment_id and RETRY, or PAID with the bank's reference, are required")
	}
	p, err := s.orchestrator.ResolveReturn(ctx, id, reqCtx.Environment, reference)
	switch {
	case errors.Is(err, domain.ErrPaymentNotFound):
		return nil, status.Error(codes.NotFound, "payment not found")
	case errors.Is(err, domain.ErrInvalidState):
		return nil, status.Error(codes.FailedPrecondition, "the payment has no failed return")
	case err != nil:
		log.Printf("[RETURN] resolve %s: %v", id, err)
		return nil, status.Error(codes.Unavailable, "the return could not be stored now; try again")
	}
	log.Printf("[RETURN] payment %s: %s by admin %s", id, req.Action, reqCtx.SubjectId)
	return &pb.ResolveReturnResponse{SettlementStatus: p.SettlementStatus}, nil
}

// RefundPayment refunds for a merchant user of the dashboard (dashboard-service
// checks the user's role at that merchant). Fails closed: the merchant and the
// environment are taken from the verified request context only.
func (s *PaymentWriteGrpcServer) RefundPayment(ctx context.Context, req *pb.RefundPaymentRequest) (*pb.RefundPaymentResponse, error) {
	merchantID, paymentID, env, err := refundScope(ctx, req.MerchantId, req.PaymentId, req.Amount)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(req.IdempotencyKey) == "" {
		return nil, status.Error(codes.InvalidArgument, "idempotency_key is required")
	}

	// Same key + different body must be detected, as on the HTTP API.
	sum := sha256.Sum256([]byte(fmt.Sprintf("%s|%d|%s|%d", paymentID, req.Amount, req.Reason, req.MaxMerchantAmount)))
	res, err := s.orchestrator.RefundForMerchant(ctx, merchantID, env, &domain.RefundRequest{
		IdempotencyKey: req.IdempotencyKey,
		PaymentID:      paymentID,
		Amount:         req.Amount,
		Reason:         req.Reason,

		MaxMerchantAmount: req.MaxMerchantAmount,
	}, hex.EncodeToString(sum[:]))
	if err != nil {
		return nil, refundError(err)
	}
	return &pb.RefundPaymentResponse{RefundId: res.RefundID.String(), Status: string(res.Status), Reason: res.Reason}, nil
}

// QuoteRefund prices a refund for the dashboard before the merchant confirms it.
func (s *PaymentWriteGrpcServer) QuoteRefund(ctx context.Context, req *pb.QuoteRefundRequest) (*pb.QuoteRefundResponse, error) {
	merchantID, paymentID, env, err := refundScope(ctx, req.MerchantId, req.PaymentId, req.Amount)
	if err != nil {
		return nil, err
	}
	q, err := s.orchestrator.QuoteRefund(ctx, merchantID, env, paymentID, req.Amount)
	if err != nil {
		return nil, refundError(err)
	}
	return &pb.QuoteRefundResponse{MerchantAmount: q.MerchantAmount, MerchantCurrency: q.MerchantCurrency, FxRate: q.FxRate, Covered: q.Covered}, nil
}

// refundScope takes the merchant and environment from the verified request
// context only, and parses the rest. Fails closed.
func refundScope(ctx context.Context, merchant, payment string, amount int64) (merchantID, paymentID uuid.UUID, env string, err error) {
	reqCtx, ok := grpcauth.GetRequestContext(ctx) // verified and injected by the auth interceptor
	switch {
	case !ok || reqCtx == nil:
		err = status.Error(codes.Unauthenticated, "missing request context")
	case reqCtx.MerchantId == "" || reqCtx.MerchantId != merchant:
		err = status.Error(codes.PermissionDenied, "refunds are made by the merchant that owns the payment")
	case reqCtx.Environment != "TEST" && reqCtx.Environment != "LIVE":
		err = status.Error(codes.InvalidArgument, "environment must be TEST or LIVE")
	case amount <= 0:
		err = status.Error(codes.InvalidArgument, "amount must be greater than 0")
	}
	if err != nil {
		return
	}
	if merchantID, err = uuid.Parse(merchant); err != nil {
		return uuid.Nil, uuid.Nil, "", status.Error(codes.InvalidArgument, "invalid merchant_id")
	}
	if paymentID, err = uuid.Parse(payment); err != nil {
		return uuid.Nil, uuid.Nil, "", status.Error(codes.InvalidArgument, "invalid payment_id")
	}
	return merchantID, paymentID, reqCtx.Environment, nil
}

func refundError(err error) error {
	msg := err.Error()
	switch {
	case errors.Is(err, domain.ErrPaymentNotFound):
		return status.Error(codes.NotFound, "payment not found")
	case errors.Is(err, domain.ErrIdempotencyMismatch):
		return status.Error(codes.AlreadyExists, "this idempotency key was already used for a different refund")
	case errors.Is(err, domain.ErrInvalidState), errors.Is(err, domain.ErrRefundNotCovered), errors.Is(err, domain.ErrRefundCost):
		return status.Error(codes.FailedPrecondition, msg)
	case errors.Is(err, domain.ErrFXQuote), errors.Is(err, domain.ErrCrossBorderUnavailable):
		return status.Error(codes.FailedPrecondition, "there is no exchange rate for this refund now, try again later")
	case errors.Is(err, domain.ErrOptimisticLockFailed), errors.Is(err, domain.ErrRefundAmount):
		return status.Error(codes.FailedPrecondition, "the amount is more than what is left to refund")
	default:
		log.Printf("[ERROR] dashboard refund failed: %v", err)
		return status.Error(codes.Internal, "refund failed")
	}
}

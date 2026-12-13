package grpcserver

import (
	"context"
	"testing"

	"payment-gateway/payment-service/internal/domain"
	pb "payment-gateway/payment-service/proto"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type refundOrchestrator struct {
	domain.PaymentOrchestrator
	gotMerchant uuid.UUID
	gotEnv      string
	gotReq      *domain.RefundRequest
	err         error
}

func (o *refundOrchestrator) RefundForMerchant(_ context.Context, m uuid.UUID, env string, req *domain.RefundRequest, _ string) (*domain.RefundResponse, error) {
	o.gotMerchant, o.gotEnv, o.gotReq = m, env, req
	if o.err != nil {
		return nil, o.err
	}
	return &domain.RefundResponse{RefundID: uuid.New(), Status: domain.RefundStateRequested}, nil
}

func TestRefundPayment_UsesContextMerchantAndEnvironment(t *testing.T) {
	m := uuid.New()
	orch := &refundOrchestrator{}
	srv := NewPaymentWriteGrpcServer(nil, orch)
	res, err := srv.RefundPayment(merchantCtx(m), &pb.RefundPaymentRequest{
		MerchantId: m.String(), PaymentId: uuid.NewString(), Amount: 500, Reason: "customer request", IdempotencyKey: "k1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if orch.gotMerchant != m || orch.gotEnv != "TEST" || orch.gotReq.Amount != 500 || orch.gotReq.IdempotencyKey != "k1" {
		t.Fatalf("wrong call: merchant=%v env=%q req=%+v", orch.gotMerchant, orch.gotEnv, orch.gotReq)
	}
	if res.Status != string(domain.RefundStateRequested) {
		t.Fatalf("status = %q", res.Status)
	}
}

func TestRefundPayment_RejectsBeforeAnyMoneyMoves(t *testing.T) {
	m := uuid.New()
	valid := func() *pb.RefundPaymentRequest {
		return &pb.RefundPaymentRequest{MerchantId: m.String(), PaymentId: uuid.NewString(), Amount: 1, IdempotencyKey: "k"}
	}
	cases := map[string]struct {
		ctx  context.Context
		req  func() *pb.RefundPaymentRequest
		code codes.Code
	}{
		"no request context":  {context.Background(), valid, codes.Unauthenticated},
		"another merchant":    {merchantCtx(uuid.New()), valid, codes.PermissionDenied},
		"missing idempotency": {merchantCtx(m), func() *pb.RefundPaymentRequest { r := valid(); r.IdempotencyKey = " "; return r }, codes.InvalidArgument},
		"zero amount":         {merchantCtx(m), func() *pb.RefundPaymentRequest { r := valid(); r.Amount = 0; return r }, codes.InvalidArgument},
		"payment id not uuid": {merchantCtx(m), func() *pb.RefundPaymentRequest { r := valid(); r.PaymentId = "x"; return r }, codes.InvalidArgument},
	}
	for name, c := range cases {
		orch := &refundOrchestrator{}
		_, err := NewPaymentWriteGrpcServer(nil, orch).RefundPayment(c.ctx, c.req())
		if status.Code(err) != c.code {
			t.Errorf("%s: want %v, got %v", name, c.code, err)
		}
		if orch.gotReq != nil {
			t.Errorf("%s: orchestrator must not be called", name)
		}
	}
}

func TestRefundPayment_MapsDomainErrors(t *testing.T) {
	m := uuid.New()
	for err, code := range map[error]codes.Code{
		domain.ErrPaymentNotFound:     codes.NotFound,
		domain.ErrIdempotencyMismatch: codes.AlreadyExists,
		domain.ErrInvalidState:        codes.FailedPrecondition,
	} {
		_, got := NewPaymentWriteGrpcServer(nil, &refundOrchestrator{err: err}).RefundPayment(merchantCtx(m), &pb.RefundPaymentRequest{
			MerchantId: m.String(), PaymentId: uuid.NewString(), Amount: 1, IdempotencyKey: "k",
		})
		if status.Code(got) != code {
			t.Errorf("%v: want %v, got %v", err, code, got)
		}
	}
}

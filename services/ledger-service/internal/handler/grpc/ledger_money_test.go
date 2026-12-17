package grpc

import (
	"context"
	"errors"
	"testing"
	"time"

	"payment-gateway/ledger-service/internal/domain"
	pb "payment-gateway/ledger-service/proto"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type stubLedgerService struct {
	domain.LedgerService

	reserveErr     error
	releaseErr     error
	completeErr    error
	payPayableErr  error
	statement      *domain.MerchantStatement
	statementErr   error

	lastMerchantID uuid.UUID
	lastEnv        string
	lastCurrency   string
	lastAmount     int64
	lastRef        string
	lastPayable    domain.PayablePayment
}

func (s *stubLedgerService) ReserveFunds(ctx context.Context, merchantID uuid.UUID, environment string, currency string, amount int64, referenceID string) error {
	s.lastMerchantID, s.lastEnv, s.lastCurrency, s.lastAmount, s.lastRef = merchantID, environment, currency, amount, referenceID
	return s.reserveErr
}

func (s *stubLedgerService) ReleaseReservedFunds(ctx context.Context, merchantID uuid.UUID, environment string, currency string, amount int64, originalReferenceID string) error {
	s.lastMerchantID, s.lastEnv, s.lastCurrency, s.lastAmount, s.lastRef = merchantID, environment, currency, amount, originalReferenceID
	return s.releaseErr
}

func (s *stubLedgerService) CompleteSettlement(ctx context.Context, merchantID uuid.UUID, environment string, currency string, amount int64, originalReferenceID string) error {
	s.lastMerchantID, s.lastEnv, s.lastCurrency, s.lastAmount, s.lastRef = merchantID, environment, currency, amount, originalReferenceID
	return s.completeErr
}

func (s *stubLedgerService) PayPayable(ctx context.Context, p domain.PayablePayment) error {
	s.lastPayable = p
	return s.payPayableErr
}

func (s *stubLedgerService) GetMerchantStatement(ctx context.Context, merchantID uuid.UUID, environment, currency string, from, to time.Time) (*domain.MerchantStatement, error) {
	s.lastMerchantID, s.lastEnv, s.lastCurrency = merchantID, environment, currency
	return s.statement, s.statementErr
}

func TestLedgerGrpc_ReserveReleaseCompleteSettlement(t *testing.T) {
	mid := uuid.New()
	svc := &stubLedgerService{}
	srv := NewLedgerGrpcServer(svc)

	// ReserveFunds happy path
	res, err := srv.ReserveFunds(context.Background(), &pb.ReserveFundsRequest{
		MerchantId: mid.String(), Environment: "LIVE", Currency: "ETB", Amount: 50000, ReferenceId: "payout-1",
	})
	if err != nil || res.Status != "SUCCESS" {
		t.Fatalf("ReserveFunds: got %+v, %v", res, err)
	}
	if svc.lastMerchantID != mid || svc.lastAmount != 50000 || svc.lastRef != "payout-1" {
		t.Fatalf("ReserveFunds args mismatch: %+v", svc)
	}

	// ReserveFunds invalid UUID
	if _, err := srv.ReserveFunds(context.Background(), &pb.ReserveFundsRequest{MerchantId: "not-a-uuid"}); status.Code(err) != codes.InvalidArgument {
		t.Errorf("expected InvalidArgument for bad UUID, got %v", err)
	}

	// Error mapping matrix for settlementError
	for _, tc := range []struct {
		name string
		err  error
		want codes.Code
	}{
		{"duplicate", domain.ErrDuplicatePosting, codes.AlreadyExists},
		{"insufficient", domain.ErrInsufficientFunds, codes.FailedPrecondition},
		{"missing_accounts", domain.ErrMissingAccounts, codes.FailedPrecondition},
		{"invalid_amount", domain.ErrInvalidAmount, codes.InvalidArgument},
		{"unknown", errors.New("db down"), codes.Internal},
	} {
		svc.reserveErr = tc.err
		_, err := srv.ReserveFunds(context.Background(), &pb.ReserveFundsRequest{MerchantId: mid.String(), Amount: 100})
		if status.Code(err) != tc.want {
			t.Errorf("ReserveFunds %s: got code %v, want %v", tc.name, status.Code(err), tc.want)
		}
	}
	svc.reserveErr = nil

	// ReleaseReservedFunds
	relRes, err := srv.ReleaseReservedFunds(context.Background(), &pb.ReleaseReservedFundsRequest{
		MerchantId: mid.String(), Environment: "LIVE", Currency: "ETB", Amount: 50000, OriginalReferenceId: "payout-1",
	})
	if err != nil || relRes.Status != "SUCCESS" {
		t.Fatalf("ReleaseReservedFunds: got %+v, %v", relRes, err)
	}
	if _, err := srv.ReleaseReservedFunds(context.Background(), &pb.ReleaseReservedFundsRequest{MerchantId: "bad"}); status.Code(err) != codes.InvalidArgument {
		t.Errorf("ReleaseReservedFunds bad UUID: got %v", err)
	}
	svc.releaseErr = domain.ErrInsufficientFunds
	if _, err := srv.ReleaseReservedFunds(context.Background(), &pb.ReleaseReservedFundsRequest{MerchantId: mid.String()}); status.Code(err) != codes.FailedPrecondition {
		t.Errorf("ReleaseReservedFunds insufficient: got %v", err)
	}

	// CompleteSettlement
	compRes, err := srv.CompleteSettlement(context.Background(), &pb.CompleteSettlementRequest{
		MerchantId: mid.String(), Environment: "TEST", Currency: "KES", Amount: 12000, OriginalReferenceId: "payout-2",
	})
	if err != nil || compRes.Status != "SUCCESS" {
		t.Fatalf("CompleteSettlement: got %+v, %v", compRes, err)
	}
	if _, err := srv.CompleteSettlement(context.Background(), &pb.CompleteSettlementRequest{MerchantId: "bad"}); status.Code(err) != codes.InvalidArgument {
		t.Errorf("CompleteSettlement bad UUID: got %v", err)
	}
	svc.completeErr = domain.ErrDuplicatePosting
	if _, err := srv.CompleteSettlement(context.Background(), &pb.CompleteSettlementRequest{MerchantId: mid.String()}); status.Code(err) != codes.AlreadyExists {
		t.Errorf("CompleteSettlement duplicate: got %v", err)
	}
}

func TestLedgerGrpc_PayPayable(t *testing.T) {
	svc := &stubLedgerService{}
	srv := NewLedgerGrpcServer(svc)

	req := &pb.PayPayableRequest{
		PaymentId: "pay-tax-1", Environment: "LIVE", AccountGroup: "TAX_PAYABLE", Holder: "ET_ERCA",
		Currency: "ETB", Amount: 7500, BankReference: "SWIFT-99",
	}
	if _, err := srv.PayPayable(context.Background(), req); err != nil {
		t.Fatalf("PayPayable happy path failed: %v", err)
	}
	if svc.lastPayable.Holder != "ET_ERCA" || svc.lastPayable.Amount != 7500 {
		t.Fatalf("unexpected PayablePayment: %+v", svc.lastPayable)
	}

	for _, tc := range []struct {
		err  error
		want codes.Code
	}{
		{domain.ErrInvalidEntry, codes.InvalidArgument},
		{domain.ErrInsufficientFunds, codes.FailedPrecondition},
		{domain.ErrDuplicatePosting, codes.AlreadyExists},
		{errors.New("boom"), codes.Internal},
	} {
		svc.payPayableErr = tc.err
		if _, err := srv.PayPayable(context.Background(), req); status.Code(err) != tc.want {
			t.Errorf("PayPayable err %v: got %v, want %v", tc.err, status.Code(err), tc.want)
		}
	}
}

func TestLedgerGrpc_GetMerchantStatement(t *testing.T) {
	mid := uuid.New()
	svc := &stubLedgerService{
		statement: &domain.MerchantStatement{
			Opening: 1000, Closing: 4500, PaymentsNet: 5000, PaymentsCount: 3,
			Fees: 250, Refunds: 500, Reserved: 1000, Released: 200, PaidOut: 800, Other: -200,
		},
	}
	srv := NewLedgerGrpcServer(svc)

	from := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC).Format(time.RFC3339)
	to := time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC).Format(time.RFC3339)

	resp, err := srv.GetMerchantStatement(context.Background(), &pb.GetMerchantStatementRequest{
		MerchantId: mid.String(), Environment: "live", Currency: "etb", From: from, To: to,
	})
	if err != nil {
		t.Fatalf("GetMerchantStatement failed: %v", err)
	}
	if svc.lastEnv != "LIVE" || svc.lastCurrency != "ETB" {
		t.Errorf("expected uppercase env/currency, got %s/%s", svc.lastEnv, svc.lastCurrency)
	}
	if resp.OpeningBalance != 1000 || resp.ClosingBalance != 4500 || resp.PaymentsCount != 3 || resp.PaidOut != 800 {
		t.Fatalf("unexpected statement response: %+v", resp)
	}

	// Bad UUID & bad timestamps
	if _, err := srv.GetMerchantStatement(context.Background(), &pb.GetMerchantStatementRequest{MerchantId: "bad", From: from, To: to}); status.Code(err) != codes.InvalidArgument {
		t.Errorf("expected InvalidArgument for bad merchant_id, got %v", err)
	}
	if _, err := srv.GetMerchantStatement(context.Background(), &pb.GetMerchantStatementRequest{MerchantId: mid.String(), From: "bad", To: to}); status.Code(err) != codes.InvalidArgument {
		t.Errorf("expected InvalidArgument for bad from time, got %v", err)
	}

	svc.statementErr = domain.ErrInvalidEntry
	if _, err := srv.GetMerchantStatement(context.Background(), &pb.GetMerchantStatementRequest{MerchantId: mid.String(), From: from, To: to}); status.Code(err) != codes.InvalidArgument {
		t.Errorf("expected InvalidArgument for ErrInvalidEntry, got %v", err)
	}
	svc.statementErr = errors.New("db error")
	if _, err := srv.GetMerchantStatement(context.Background(), &pb.GetMerchantStatementRequest{MerchantId: mid.String(), From: from, To: to}); status.Code(err) != codes.Internal {
		t.Errorf("expected Internal for generic error, got %v", err)
	}
}


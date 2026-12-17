package grpcclient

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	pbLedger "payment-gateway/ledger-service/proto"
	pbMerchant "payment-gateway/payment-service/proto"
	pbPayment "payment-gateway/payment-service/proto"
	"payment-gateway/settlement-service/internal/domain"
)

type fakeLedgerRPC struct {
	pbLedger.LedgerServiceClient
	reserveResp  *pbLedger.ReserveFundsResponse
	reserveErr   error
	releaseResp  *pbLedger.ReleaseReservedFundsResponse
	releaseErr   error
	completeResp *pbLedger.CompleteSettlementResponse
	completeErr  error
	stmtResp     *pbLedger.GetMerchantStatementResponse
	stmtErr      error
}

func (f *fakeLedgerRPC) ReserveFunds(ctx context.Context, in *pbLedger.ReserveFundsRequest, opts ...grpc.CallOption) (*pbLedger.ReserveFundsResponse, error) {
	return f.reserveResp, f.reserveErr
}
func (f *fakeLedgerRPC) ReleaseReservedFunds(ctx context.Context, in *pbLedger.ReleaseReservedFundsRequest, opts ...grpc.CallOption) (*pbLedger.ReleaseReservedFundsResponse, error) {
	return f.releaseResp, f.releaseErr
}
func (f *fakeLedgerRPC) CompleteSettlement(ctx context.Context, in *pbLedger.CompleteSettlementRequest, opts ...grpc.CallOption) (*pbLedger.CompleteSettlementResponse, error) {
	return f.completeResp, f.completeErr
}
func (f *fakeLedgerRPC) GetMerchantStatement(ctx context.Context, in *pbLedger.GetMerchantStatementRequest, opts ...grpc.CallOption) (*pbLedger.GetMerchantStatementResponse, error) {
	return f.stmtResp, f.stmtErr
}

type fakeMerchantRPC struct {
	pbMerchant.MerchantServiceClient
	destResp     *pbMerchant.GetPayoutDestinationResponse
	destErr      error
	validateResp *pbMerchant.ValidateApiKeyResponse
	validateErr  error
	merchantResp *pbMerchant.GetMerchantResponse
	merchantErr  error
}

func (f *fakeMerchantRPC) GetPayoutDestination(ctx context.Context, in *pbMerchant.GetPayoutDestinationRequest, opts ...grpc.CallOption) (*pbMerchant.GetPayoutDestinationResponse, error) {
	return f.destResp, f.destErr
}
func (f *fakeMerchantRPC) ValidateApiKey(ctx context.Context, in *pbMerchant.ValidateApiKeyRequest, opts ...grpc.CallOption) (*pbMerchant.ValidateApiKeyResponse, error) {
	return f.validateResp, f.validateErr
}
func (f *fakeMerchantRPC) GetMerchant(ctx context.Context, in *pbMerchant.GetMerchantRequest, opts ...grpc.CallOption) (*pbMerchant.GetMerchantResponse, error) {
	return f.merchantResp, f.merchantErr
}

type fakePaymentRPC struct {
	pbPayment.PaymentSettlementServiceClient
	dueResp    *pbPayment.ListPayoutsDueResponse
	dueErr     error
	unpaidResp *pbPayment.GetUnpaidAmountResponse
	unpaidErr  error
	recordErr  error
}

func (f *fakePaymentRPC) ListPayoutsDue(ctx context.Context, in *pbPayment.ListPayoutsDueRequest, opts ...grpc.CallOption) (*pbPayment.ListPayoutsDueResponse, error) {
	return f.dueResp, f.dueErr
}
func (f *fakePaymentRPC) GetUnpaidAmount(ctx context.Context, in *pbPayment.GetUnpaidAmountRequest, opts ...grpc.CallOption) (*pbPayment.GetUnpaidAmountResponse, error) {
	return f.unpaidResp, f.unpaidErr
}
func (f *fakePaymentRPC) RecordPayout(ctx context.Context, in *pbPayment.RecordPayoutRequest, opts ...grpc.CallOption) (*pbPayment.RecordPayoutResponse, error) {
	return &pbPayment.RecordPayoutResponse{}, f.recordErr
}

func TestLedgerClientImpl(t *testing.T) {
	mid := uuid.New()
	rpc := &fakeLedgerRPC{
		reserveResp:  &pbLedger.ReserveFundsResponse{Status: "SUCCESS"},
		releaseResp:  &pbLedger.ReleaseReservedFundsResponse{Status: "SUCCESS"},
		completeResp: &pbLedger.CompleteSettlementResponse{Status: "SUCCESS"},
		stmtResp:     &pbLedger.GetMerchantStatementResponse{OpeningBalance: 100, ClosingBalance: 500, PaymentsNet: 450, Fees: 50},
	}
	c := &LedgerClientImpl{client: rpc}

	if err := c.ReserveFunds(context.Background(), mid, "LIVE", "ETB", 1000, "ref-1"); err != nil {
		t.Fatalf("ReserveFunds: %v", err)
	}
	if err := c.ReleaseReservedFunds(context.Background(), mid, "LIVE", "ETB", 1000, "ref-1"); err != nil {
		t.Fatalf("ReleaseReservedFunds: %v", err)
	}
	if err := c.CompleteSettlement(context.Background(), mid, "LIVE", "ETB", 1000, "ref-1"); err != nil {
		t.Fatalf("CompleteSettlement: %v", err)
	}
	st, err := c.GetMerchantStatement(context.Background(), mid, "LIVE", "ETB", time.Now().Add(-time.Hour), time.Now())
	if err != nil || st.Closing != 500 || st.Fees != 50 {
		t.Fatalf("GetMerchantStatement: %+v, %v", st, err)
	}

	// Non-SUCCESS status fails explicitly
	rpc.reserveResp = &pbLedger.ReserveFundsResponse{Status: "FAILED"}
	if err := c.ReserveFunds(context.Background(), mid, "LIVE", "ETB", 1000, "ref-2"); err == nil {
		t.Error("expected error on non-SUCCESS ReserveFunds status")
	}

	// AlreadyExists treated as idempotent success; FailedPrecondition wraps ErrLedgerRefused
	rpc.reserveErr = status.Error(codes.AlreadyExists, "already posted")
	if err := c.ReserveFunds(context.Background(), mid, "LIVE", "ETB", 1000, "ref-1"); err != nil {
		t.Errorf("expected nil on AlreadyExists, got %v", err)
	}
	rpc.reserveErr = status.Error(codes.FailedPrecondition, "insufficient funds")
	if err := c.ReserveFunds(context.Background(), mid, "LIVE", "ETB", 1000, "ref-3"); !errors.Is(err, domain.ErrLedgerRefused) {
		t.Errorf("expected ErrLedgerRefused, got %v", err)
	}
}

func TestMerchantClientImpl(t *testing.T) {
	mid := uuid.New()
	rpc := &fakeMerchantRPC{
		destResp: &pbMerchant.GetPayoutDestinationResponse{
			Method: "MOBILE_MONEY", Country: "ET", ProviderId: "telebirr", DestinationToken: "251911223344", AccountName: "Acme",
		},
		validateResp: &pbMerchant.ValidateApiKeyResponse{IsValid: true, MerchantId: mid.String(), Environment: "live"},
		merchantResp: &pbMerchant.GetMerchantResponse{Id: mid.String(), Country: "et"},
	}
	c := &MerchantClientImpl{client: rpc}

	dest, err := c.GetPayoutDestination(context.Background(), mid, "ETB")
	if err != nil || dest.ProviderCode != "telebirr" || dest.Account != "251911223344" {
		t.Fatalf("GetPayoutDestination: %+v, %v", dest, err)
	}
	gotID, env, valid, err := c.ValidateApiKey(context.Background(), "sk_live_x")
	if err != nil || !valid || gotID != mid || env != "LIVE" {
		t.Fatalf("ValidateApiKey: id=%v env=%s valid=%v err=%v", gotID, env, valid, err)
	}
	country, err := c.GetMerchantCountry(context.Background(), mid)
	if err != nil || country != "ET" {
		t.Fatalf("GetMerchantCountry: %q, %v", country, err)
	}

	// Invalid API key returns valid=false without error
	rpc.validateResp = &pbMerchant.ValidateApiKeyResponse{IsValid: false}
	if _, _, ok, err := c.ValidateApiKey(context.Background(), "sk_bad"); err != nil || ok {
		t.Errorf("expected valid=false err=nil, got ok=%v err=%v", ok, err)
	}
}

func TestPaymentClient(t *testing.T) {
	pid, mid := uuid.New(), uuid.New()
	retryStr := time.Now().UTC().Add(time.Minute).Format(time.RFC3339)
	rpc := &fakePaymentRPC{
		dueResp: &pbPayment.ListPayoutsDueResponse{
			Payouts: []*pbPayment.PayoutDue{{
				PaymentId: pid.String(), MerchantId: mid.String(), Amount: 12000, Currency: "ETB", Attempt: 1, TimeoutMin: 5, RetryAt: retryStr,
			}},
		},
		unpaidResp: &pbPayment.GetUnpaidAmountResponse{Amount: 12000},
	}
	c := &PaymentClient{client: rpc}

	due, err := c.ListPayoutsDue(context.Background(), "LIVE", uuid.Nil, 10)
	if err != nil || len(due) != 1 || due[0].PaymentID != pid || due[0].RetryAt == nil {
		t.Fatalf("ListPayoutsDue: %+v, %v", due, err)
	}
	unpaid, err := c.UnpaidAmount(context.Background(), mid, "LIVE", "ETB")
	if err != nil || unpaid != 12000 {
		t.Fatalf("UnpaidAmount: %d, %v", unpaid, err)
	}
	p := &domain.Payout{PaymentID: &pid, PaymentAttempt: 1, Status: domain.StateCompleted, ProviderCode: "telebirr", ProviderReference: "PO-1"}
	if err := c.RecordPayout(context.Background(), p); err != nil {
		t.Fatalf("RecordPayout happy path: %v", err)
	}
	rpc.recordErr = status.Error(codes.FailedPrecondition, "already paid")
	if err := c.RecordPayout(context.Background(), p); !errors.Is(err, domain.ErrPayoutNotWanted) {
		t.Errorf("expected ErrPayoutNotWanted on FailedPrecondition, got %v", err)
	}
}


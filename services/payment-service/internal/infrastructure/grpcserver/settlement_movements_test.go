package grpcserver

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"payment-gateway/payment-service/internal/domain"
	pb "payment-gateway/payment-service/proto"
	rpb "payment-gateway/reconciliation-service/proto"
)

type stubLiquidityRepo struct {
	due         []domain.SettlementDue
	outcomes    []domain.PayoutOutcome
	err         error
	completedID uuid.UUID
	expectedAt  time.Time
}

func (s *stubLiquidityRepo) ListSettlementsDue(ctx context.Context, env string, after uuid.UUID, limit int) ([]domain.SettlementDue, error) {
	return s.due, s.err
}
func (s *stubLiquidityRepo) CompleteSettlement(ctx context.Context, id uuid.UUID, partner, ref string) error {
	s.completedID = id
	return s.err
}
func (s *stubLiquidityRepo) ExpectSettlement(ctx context.Context, id uuid.UUID, at time.Time) error {
	s.expectedAt = at
	return s.err
}
func (s *stubLiquidityRepo) PayoutOutcomes(ctx context.Context, ids []uuid.UUID) ([]domain.PayoutOutcome, error) {
	return s.outcomes, s.err
}

type stubSettlementRepo struct {
	due        []domain.PayoutDue
	unpaid     int64
	err        error
	lastUpdate domain.PayoutUpdate
}

func (s *stubSettlementRepo) ListPayoutsDue(ctx context.Context, env string, after uuid.UUID, limit int) ([]domain.PayoutDue, error) {
	return s.due, s.err
}
func (s *stubSettlementRepo) UnpaidAmount(ctx context.Context, mid uuid.UUID, env, cur string) (int64, error) {
	return s.unpaid, s.err
}
func (s *stubSettlementRepo) OwedInBalance(ctx context.Context, mid uuid.UUID, env, cur string) (int64, error) {
	return 0, nil
}
func (s *stubSettlementRepo) RecordPayout(ctx context.Context, u domain.PayoutUpdate) error {
	s.lastUpdate = u
	return s.err
}
func (s *stubSettlementRepo) ListReturnsDue(ctx context.Context, after uuid.UUID, limit int) ([]uuid.UUID, error) {
	return nil, nil
}

type stubDisputeOrch struct {
	domain.PaymentOrchestrator
	terms *domain.DisputeTerms
	err   error
}

func (s *stubDisputeOrch) DisputeTerms(ctx context.Context, id uuid.UUID, amount int64) (*domain.DisputeTerms, error) {
	return s.terms, s.err
}

type stubMovementRepo struct {
	movements  []domain.Movement
	reconciled []domain.ReconciledPayment
	err        error
}

func (s *stubMovementRepo) ListMovements(ctx context.Context, env string, after time.Time, afterID string, before time.Time, limit int) ([]domain.Movement, error) {
	return s.movements, s.err
}
func (s *stubMovementRepo) MarkReconciled(ctx context.Context, payments []domain.ReconciledPayment) error {
	s.reconciled = payments
	return s.err
}

func TestPaymentLiquidityGrpcServer(t *testing.T) {
	pid := uuid.New()
	now := time.Now().UTC().Truncate(time.Second)
	repo := &stubLiquidityRepo{
		due:      []domain.SettlementDue{{PaymentID: pid, CorridorID: "KE-ET", SourceCurrency: "KES", SourceAmount: 10000, TargetCurrency: "ETB", TargetAmount: 9500}},
		outcomes: []domain.PayoutOutcome{{PaymentID: pid, SettlementStatus: domain.SettlementPaidOut, PaidAt: &now}},
	}
	srv := NewPaymentLiquidityGrpcServer(repo)

	// ListSettlementsDue
	listResp, err := srv.ListSettlementsDue(context.Background(), &pb.ListSettlementsDueRequest{Environment: "LIVE", Limit: 10})
	if err != nil || len(listResp.Settlements) != 1 || listResp.Settlements[0].PaymentId != pid.String() {
		t.Fatalf("ListSettlementsDue: %+v, %v", listResp, err)
	}
	if _, err := srv.ListSettlementsDue(context.Background(), &pb.ListSettlementsDueRequest{Environment: "BAD", Limit: 10}); status.Code(err) != codes.InvalidArgument {
		t.Errorf("bad env: got %v", err)
	}

	// CompleteSettlement
	if _, err := srv.CompleteSettlement(context.Background(), &pb.CompleteSettlementRequest{PaymentId: pid.String(), ProviderCode: "papss", Reference: "REF-1"}); err != nil {
		t.Fatalf("CompleteSettlement failed: %v", err)
	}
	if repo.completedID != pid {
		t.Errorf("expected completedID=%s, got %s", pid, repo.completedID)
	}
	if _, err := srv.CompleteSettlement(context.Background(), &pb.CompleteSettlementRequest{PaymentId: "bad"}); status.Code(err) != codes.InvalidArgument {
		t.Errorf("bad payment_id: got %v", err)
	}

	// ExpectSettlement
	expectedStr := now.Add(2 * time.Hour).Format(time.RFC3339)
	if _, err := srv.ExpectSettlement(context.Background(), &pb.ExpectSettlementRequest{PaymentId: pid.String(), ExpectedAt: expectedStr}); err != nil {
		t.Fatalf("ExpectSettlement failed: %v", err)
	}
	if _, err := srv.ExpectSettlement(context.Background(), &pb.ExpectSettlementRequest{PaymentId: pid.String(), ExpectedAt: "not-a-time"}); status.Code(err) != codes.InvalidArgument {
		t.Errorf("bad expected_at: got %v", err)
	}

	// GetPayoutOutcomes
	outResp, err := srv.GetPayoutOutcomes(context.Background(), &pb.GetPayoutOutcomesRequest{PaymentIds: []string{pid.String()}})
	if err != nil || len(outResp.Outcomes) != 1 || outResp.Outcomes[0].SettlementStatus != domain.SettlementPaidOut {
		t.Fatalf("GetPayoutOutcomes: %+v, %v", outResp, err)
	}
	if _, err := srv.GetPayoutOutcomes(context.Background(), &pb.GetPayoutOutcomesRequest{}); status.Code(err) != codes.InvalidArgument {
		t.Errorf("empty payment_ids: got %v", err)
	}
	if _, err := srv.GetPayoutOutcomes(context.Background(), &pb.GetPayoutOutcomesRequest{PaymentIds: []string{"bad"}}); status.Code(err) != codes.InvalidArgument {
		t.Errorf("invalid uuid in payment_ids: got %v", err)
	}

	// Error mapping
	repo.err = domain.ErrInvalidState
	if _, err := srv.CompleteSettlement(context.Background(), &pb.CompleteSettlementRequest{PaymentId: pid.String()}); status.Code(err) != codes.FailedPrecondition {
		t.Errorf("ErrInvalidState: got %v", err)
	}
	repo.err = domain.ErrPaymentNotFound
	if _, err := srv.CompleteSettlement(context.Background(), &pb.CompleteSettlementRequest{PaymentId: pid.String()}); status.Code(err) != codes.NotFound {
		t.Errorf("ErrPaymentNotFound: got %v", err)
	}
}

func TestPaymentSettlementAndDisputeGrpcServers(t *testing.T) {
	pid, mid, provID := uuid.New(), uuid.New(), uuid.New()
	sRepo := &stubSettlementRepo{
		due:    []domain.PayoutDue{{PaymentID: pid, MerchantID: mid, Amount: 20000, Currency: "ETB", Attempt: 1}},
		unpaid: 20000,
	}
	sSrv := NewPaymentSettlementGrpcServer(sRepo)

	dueResp, err := sSrv.ListPayoutsDue(context.Background(), &pb.ListPayoutsDueRequest{Environment: "TEST", Limit: 5})
	if err != nil || len(dueResp.Payouts) != 1 {
		t.Fatalf("ListPayoutsDue: %+v, %v", dueResp, err)
	}
	unpaidResp, err := sSrv.GetUnpaidAmount(context.Background(), &pb.GetUnpaidAmountRequest{Environment: "TEST", MerchantId: mid.String(), Currency: "etb"})
	if err != nil || unpaidResp.Amount != 20000 {
		t.Fatalf("GetUnpaidAmount: %+v, %v", unpaidResp, err)
	}
	if _, err := sSrv.RecordPayout(context.Background(), &pb.RecordPayoutRequest{
		PaymentId: pid.String(), Attempt: 1, Status: domain.LegCompleted, ProviderCode: "telebirr", ExternalRef: "PO-1", Fee: 100,
	}); err != nil {
		t.Fatalf("RecordPayout failed: %v", err)
	}
	if _, err := sSrv.RecordPayout(context.Background(), &pb.RecordPayoutRequest{PaymentId: pid.String(), Attempt: 0, Status: "BOGUS"}); status.Code(err) != codes.InvalidArgument {
		t.Errorf("RecordPayout invalid status/attempt: got %v", err)
	}

	// Dispute terms
	dOrch := &stubDisputeOrch{
		terms: &domain.DisputeTerms{
			Payment: &domain.Payment{
				ID: pid, MerchantID: mid, Environment: "LIVE", Currency: "KES", PaymentMethod: "MPESA", PayerCountry: "KE", ProviderID: &provID,
			},
			Hold: domain.RefundQuote{MerchantAmount: 9500, MerchantCurrency: "ETB", FxRate: "0.95", Covered: true},
		},
	}
	dSrv := NewPaymentDisputeGrpcServer(dOrch)
	termsResp, err := dSrv.GetDisputeTerms(context.Background(), &pb.GetDisputeTermsRequest{PaymentId: pid.String(), Amount: 10000})
	if err != nil || termsResp.HoldAmount != 9500 || termsResp.ProviderId != provID.String() || !termsResp.Covered {
		t.Fatalf("GetDisputeTerms: %+v, %v", termsResp, err)
	}
	if _, err := dSrv.GetDisputeTerms(context.Background(), &pb.GetDisputeTermsRequest{PaymentId: "bad"}); status.Code(err) != codes.InvalidArgument {
		t.Errorf("bad dispute payment_id: got %v", err)
	}
	dOrch.err = domain.ErrPaymentNotFound
	if _, err := dSrv.GetDisputeTerms(context.Background(), &pb.GetDisputeTermsRequest{PaymentId: pid.String()}); status.Code(err) != codes.NotFound {
		t.Errorf("dispute not found: got %v", err)
	}
	dOrch.err = domain.ErrRefundAmount
	if _, err := dSrv.GetDisputeTerms(context.Background(), &pb.GetDisputeTermsRequest{PaymentId: pid.String()}); status.Code(err) != codes.FailedPrecondition {
		t.Errorf("dispute invalid amount: got %v", err)
	}
	dOrch.err = errors.New("fx down")
	if _, err := dSrv.GetDisputeTerms(context.Background(), &pb.GetDisputeTermsRequest{PaymentId: pid.String()}); status.Code(err) != codes.Unavailable {
		t.Errorf("dispute generic error: got %v", err)
	}
}

func TestMovementGrpcServer(t *testing.T) {
	pid := uuid.New()
	now := time.Now().UTC().Truncate(time.Second)
	repo := &stubMovementRepo{
		movements: []domain.Movement{
			{ID: "mov-col", Kind: domain.MovementCollection, PaymentID: pid, Partner: "mpesa", Amount: 10000, Currency: "KES", Ref1: "R1", At: now, ChangedAt: now},
			{ID: "mov-ret", Kind: domain.MovementReturn, PaymentID: pid, Partner: "mpesa", Amount: 10000, Currency: "KES", Ref1: "RET1", At: now, ChangedAt: now},
		},
	}
	srv := NewMovementGrpcServer(repo)

	resp, err := srv.ListMovements(context.Background(), &rpb.ListMovementsRequest{Environment: "LIVE", Limit: 10})
	if err != nil || len(resp.Movements) != 2 {
		t.Fatalf("ListMovements: %+v, %v", resp, err)
	}
	// Collection includes own ID in references; Return omits own ID
	if resp.Movements[0].Out || len(resp.Movements[0].References) != 2 {
		t.Errorf("collection movement mismatch: %+v", resp.Movements[0])
	}
	if !resp.Movements[1].Out || len(resp.Movements[1].References) != 1 || resp.Movements[1].References[0] != "RET1" {
		t.Errorf("return movement mismatch: %+v", resp.Movements[1])
	}
	if _, err := srv.ListMovements(context.Background(), &rpb.ListMovementsRequest{Environment: "LIVE", Limit: 10, After: "bad"}); status.Code(err) != codes.InvalidArgument {
		t.Errorf("bad after time: got %v", err)
	}
	if _, err := srv.ListMovements(context.Background(), &rpb.ListMovementsRequest{Environment: "BAD", Limit: 10}); status.Code(err) != codes.InvalidArgument {
		t.Errorf("bad env: got %v", err)
	}

	// MarkReconciled
	if _, err := srv.MarkReconciled(context.Background(), &rpb.MarkReconciledRequest{
		Payments: []*rpb.ReconciledPayment{{
			PaymentId: pid.String(),
			At:        now.Format(time.RFC3339Nano),
			Costs:     []*rpb.LegCost{{Leg: domain.LegCollection, Amount: 150, Currency: "KES"}},
		}},
	}); err != nil {
		t.Fatalf("MarkReconciled failed: %v", err)
	}
	if len(repo.reconciled) != 1 || len(repo.reconciled[0].Costs) != 1 {
		t.Fatalf("unexpected reconciled slice: %+v", repo.reconciled)
	}
	// Bad cost leg rejected
	if _, err := srv.MarkReconciled(context.Background(), &rpb.MarkReconciledRequest{
		Payments: []*rpb.ReconciledPayment{{
			PaymentId: pid.String(),
			At:        now.Format(time.RFC3339Nano),
			Costs:     []*rpb.LegCost{{Leg: "INVALID", Amount: 10, Currency: "KES"}},
		}},
	}); status.Code(err) != codes.InvalidArgument {
		t.Errorf("bad cost leg: got %v", err)
	}
}

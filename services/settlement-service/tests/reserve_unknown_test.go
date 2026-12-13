package tests

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"payment-gateway/settlement-service/internal/domain"
	"payment-gateway/settlement-service/internal/service"

	"github.com/google/uuid"
)

// A ledger timeout during reserve must not fail the payout (the funds may be
// held). It goes to RESERVE_UNKNOWN; the worker retries the idempotent reserve
// and the payout continues, never stuck.
func TestReserveTimeout_WorkerContinuesPayout(t *testing.T) {
	repo := &mockPayoutRepo{payouts: make(map[uuid.UUID]*domain.Payout)}
	ledger := &mockLedger{reserveError: errors.New("rpc error: code = DeadlineExceeded")}
	provider := &mockProvider{result: domain.PayoutResult{Status: domain.ProviderStatusSuccess, ProviderReference: "R1"}}
	svc := service.NewSettlementService(repo, ledger, &mockMerchant{}, provider, "TEST")
	worker := service.NewPayoutStatusWorker(repo, svc)

	payout, err := svc.CreateSettlement(context.Background(), uuid.New(), "ETB", 1000, "idem-ru1")
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.ProcessSettlement(context.Background(), payout.ID); err == nil {
		t.Fatal("expected an error while the outcome is unknown")
	}
	if payout.Status != domain.StateReserveUnknown {
		t.Fatalf("status = %s, want RESERVE_UNKNOWN", payout.Status)
	}

	// Ledger still unreachable: stays RESERVE_UNKNOWN.
	worker.RunOnce(context.Background())
	if payout.Status != domain.StateReserveUnknown {
		t.Fatalf("status = %s, want RESERVE_UNKNOWN while the ledger is down", payout.Status)
	}

	// Ledger back (the reserve had or had not happened; it is idempotent).
	ledger.reserveError = nil
	worker.RunOnce(context.Background())
	if payout.Status != domain.StateCompleted || !ledger.reserved || !ledger.completed || ledger.released {
		t.Fatalf("status = %s ledger = %+v, want COMPLETED", payout.Status, ledger)
	}
}

// When the ledger answers the retry with a refusal, nothing is held, so the
// payout fails without a release.
func TestReserveTimeout_ThenRefusedFails(t *testing.T) {
	repo := &mockPayoutRepo{payouts: make(map[uuid.UUID]*domain.Payout)}
	ledger := &mockLedger{reserveError: errors.New("connection reset")}
	svc := service.NewSettlementService(repo, ledger, &mockMerchant{}, &mockProvider{}, "TEST")
	worker := service.NewPayoutStatusWorker(repo, svc)

	payout, _ := svc.CreateSettlement(context.Background(), uuid.New(), "ETB", 1000, "idem-ru2")
	_ = svc.ProcessSettlement(context.Background(), payout.ID)

	ledger.reserveError = fmt.Errorf("%w: insufficient funds", domain.ErrLedgerRefused)
	worker.RunOnce(context.Background())
	if payout.Status != domain.StateFailed || ledger.released {
		t.Fatalf("status = %s released = %v, want FAILED without release", payout.Status, ledger.released)
	}
}

// A definite refusal on the first call fails at once.
func TestReserveRefused_FailsImmediately(t *testing.T) {
	repo := &mockPayoutRepo{payouts: make(map[uuid.UUID]*domain.Payout)}
	ledger := &mockLedger{reserveError: fmt.Errorf("%w: insufficient funds", domain.ErrLedgerRefused)}
	svc := service.NewSettlementService(repo, ledger, &mockMerchant{}, &mockProvider{}, "TEST")

	payout, _ := svc.CreateSettlement(context.Background(), uuid.New(), "ETB", 1000, "idem-ru3")
	if err := svc.ProcessSettlement(context.Background(), payout.ID); !errors.Is(err, domain.ErrLedgerRefused) {
		t.Fatalf("err = %v, want ErrLedgerRefused", err)
	}
	if payout.Status != domain.StateFailed {
		t.Fatalf("status = %s, want FAILED", payout.Status)
	}
}

// A crash between RESERVING and the ledger answer leaves RESERVING; the worker
// resolves it the same way.
func TestStuckReserving_ResolvedByWorker(t *testing.T) {
	repo := &mockPayoutRepo{payouts: make(map[uuid.UUID]*domain.Payout)}
	ledger := &mockLedger{}
	provider := &mockProvider{result: domain.PayoutResult{Status: domain.ProviderStatusSuccess}}
	svc := service.NewSettlementService(repo, ledger, &mockMerchant{}, provider, "TEST")

	payout, _ := svc.CreateSettlement(context.Background(), uuid.New(), "ETB", 1000, "idem-ru4")
	payout.Status = domain.StateReserving
	service.NewPayoutStatusWorker(repo, svc).RunOnce(context.Background())
	if payout.Status != domain.StateCompleted {
		t.Fatalf("status = %s, want COMPLETED", payout.Status)
	}
}

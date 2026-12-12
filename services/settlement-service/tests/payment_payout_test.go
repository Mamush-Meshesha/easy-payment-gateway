package tests

import (
	"context"
	"errors"
	"testing"
	"time"

	"payment-gateway/settlement-service/internal/domain"
	"payment-gateway/settlement-service/internal/service"

	"github.com/google/uuid"
)

// fakePayments mimics payment-service: a payment is due until its payout was reported.
type fakePayments struct {
	due    []domain.PayoutDue
	told   map[uuid.UUID]string
	fees   map[uuid.UUID]int64
	unpaid int64
	err    error
	refuse bool
}

func (f *fakePayments) ListPayoutsDue(_ context.Context, env string, after uuid.UUID, limit int) ([]domain.PayoutDue, error) {
	var out []domain.PayoutDue
	past := after == uuid.Nil
	for _, d := range f.due {
		if past && f.told[d.PaymentID] == "" && len(out) < limit {
			out = append(out, d)
		}
		past = past || d.PaymentID == after
	}
	return out, nil
}

func (f *fakePayments) UnpaidAmount(context.Context, uuid.UUID, string, string) (int64, error) {
	return f.unpaid, f.err
}

func (f *fakePayments) RecordPayout(_ context.Context, p *domain.Payout) error {
	if f.err != nil {
		return f.err
	}
	if f.refuse {
		return domain.ErrPayoutNotWanted
	}
	f.told[*p.PaymentID] = p.Status.LegStatus()
	f.fees[*p.PaymentID] = p.Fee
	return nil
}

type paymentFixture struct {
	repo     *mockPayoutRepo
	ledger   *mockLedger
	merchant *mockMerchant
	prov     *mockProvider
	pay      *fakePayments
	svc      service.SettlementService
	worker   *service.PaymentPayoutWorker
}

func newPaymentFixture(result domain.PayoutResult, payments int) *paymentFixture {
	f := &paymentFixture{
		repo: &mockPayoutRepo{payouts: map[uuid.UUID]*domain.Payout{}}, ledger: &mockLedger{}, merchant: &mockMerchant{},
		prov: &mockProvider{result: result}, pay: &fakePayments{told: map[uuid.UUID]string{}, fees: map[uuid.UUID]int64{}},
	}
	for i := 0; i < payments; i++ {
		f.pay.due = append(f.pay.due, domain.PayoutDue{PaymentID: uuid.New(), MerchantID: uuid.New(), Amount: 81977, Currency: "KES", Attempt: 1})
	}
	f.svc = service.NewSettlementService(f.repo, f.ledger, f.merchant, f.prov, "TEST", service.WithPayments(f.pay))
	f.worker = service.NewPaymentPayoutWorker(f.repo, f.pay, f.svc, "TEST")
	return f
}

func TestPaymentPayout_OnePayoutPerSettledPayment(t *testing.T) {
	f := newPaymentFixture(domain.PayoutResult{Status: domain.ProviderStatusSuccess, ProviderReference: "r1", Fee: 120}, 3)
	f.worker.Batch = 2 // more than one page
	f.pay.err = errors.New("payment-service down")
	f.worker.RunOnce(context.Background())
	if f.ledger.reserved {
		t.Fatal("nothing may be sent before payment-service accepted the payout")
	}
	f.pay.err = nil
	f.worker.RunOnce(context.Background())
	f.worker.RunOnce(context.Background())

	if len(f.repo.payouts) != 3 {
		t.Fatalf("%d payouts for 3 payments", len(f.repo.payouts))
	}
	for _, d := range f.pay.due {
		if f.pay.told[d.PaymentID] != domain.LegCompleted || f.pay.fees[d.PaymentID] != 120 {
			t.Errorf("payment %s told %q fee %d", d.PaymentID, f.pay.told[d.PaymentID], f.pay.fees[d.PaymentID])
		}
	}
	if f.prov.lastReq.Amount != 81977 || f.prov.lastReq.Currency != "KES" {
		t.Errorf("paid %+v", f.prov.lastReq)
	}
}

func TestPaymentPayout_ReportsProgressAndFailure(t *testing.T) {
	f := newPaymentFixture(domain.PayoutResult{Status: domain.ProviderStatusPending, ProviderReference: "r1"}, 1)
	id := f.pay.due[0].PaymentID
	f.worker.RunOnce(context.Background())
	if f.pay.told[id] != domain.LegPending {
		t.Fatalf("told %q", f.pay.told[id])
	}
	f.prov.query = domain.PayoutResult{Status: domain.ProviderStatusFailed}
	service.NewPayoutStatusWorker(f.repo, f.svc).RunOnce(context.Background())
	f.worker.RunOnce(context.Background())
	if f.pay.told[id] != domain.LegFailed || !f.ledger.released {
		t.Fatalf("told %q released %v", f.pay.told[id], f.ledger.released)
	}
}

func TestPaymentPayout_WaitsForADestination(t *testing.T) {
	f := newPaymentFixture(domain.PayoutResult{Status: domain.ProviderStatusSuccess}, 1)
	f.merchant.err = errors.New("no destination")
	f.worker.RunOnce(context.Background())
	if len(f.repo.payouts) != 0 || len(f.pay.told) != 0 || f.ledger.reserved {
		t.Fatal("nothing may happen without a destination")
	}
	f.merchant.err = nil
	f.worker.RunOnce(context.Background())
	if f.pay.told[f.pay.due[0].PaymentID] != domain.LegCompleted {
		t.Fatal("paid once the merchant has a destination")
	}
}

// A manual withdrawal cannot take what cross-border payments are owed.
func TestManualWithdrawal_LeavesPaymentsTheirMoney(t *testing.T) {
	f := newPaymentFixture(domain.PayoutResult{Status: domain.ProviderStatusPending}, 1)
	ctx, m := context.Background(), f.pay.due[0].MerchantID
	f.ledger.statement.Closing, f.pay.unpaid = 100000, 81977

	if _, err := f.svc.CreateSettlement(ctx, m, "KES", 18024, "w1"); !errors.Is(err, domain.ErrOwedToPayments) {
		t.Fatalf("got %v", err)
	}
	if _, err := f.svc.CreateSettlement(ctx, m, "KES", 18023, "w2"); err != nil {
		t.Fatal(err)
	}
	// Once the payout holds its money, the balance no longer contains it.
	f.worker.RunOnce(ctx)
	f.ledger.statement.Closing = 18023
	if _, err := f.svc.CreateSettlement(ctx, m, "KES", 18023, "w3"); err != nil {
		t.Fatal(err)
	}
	f.pay.err = errors.New("down")
	if _, err := f.svc.CreateSettlement(ctx, m, "KES", 1, "w4"); err == nil {
		t.Fatal("refused when payment-service cannot answer")
	}
}

// payment-service refuses a payout of a payment that is being returned.
func TestPaymentPayout_RefusedIsNeverSent(t *testing.T) {
	f := newPaymentFixture(domain.PayoutResult{Status: domain.ProviderStatusSuccess}, 1)
	f.pay.refuse = true
	f.worker.RunOnce(context.Background())
	f.pay.refuse = false
	f.worker.RunOnce(context.Background())
	for _, p := range f.repo.payouts {
		if p.Status != domain.StateFailed || f.ledger.reserved || f.prov.lastReq.Amount != 0 || len(f.pay.told) != 0 {
			t.Fatalf("payout %s, reserved %v, told %v", p.Status, f.ledger.reserved, f.pay.told)
		}
	}
}

func TestPaymentPayout_RetryWaitsForTimeOrANewDestination(t *testing.T) {
	f := newPaymentFixture(domain.PayoutResult{Status: domain.ProviderStatusFailed}, 1)
	ctx, id := context.Background(), f.pay.due[0].PaymentID
	f.worker.RunOnce(ctx)
	if f.pay.told[id] != domain.LegFailed {
		t.Fatalf("told %q", f.pay.told[id])
	}
	again := func(attempt int32, retryAt *time.Time) int {
		f.pay.told = map[uuid.UUID]string{}
		f.pay.due[0].Attempt, f.pay.due[0].RetryAt = attempt, retryAt
		f.worker.RunOnce(ctx)
		return len(f.repo.payouts)
	}
	later, past := time.Now().Add(time.Hour), time.Now().Add(-time.Second)
	if n := again(2, &later); n != 1 {
		t.Fatalf("%d payouts: retried too early", n)
	}
	if n := again(2, &past); n != 2 {
		t.Fatalf("%d payouts: not retried in time", n)
	}
	if n := again(3, nil); n != 2 {
		t.Fatalf("%d payouts: retried without a reason", n)
	}
	f.merchant.dest = &domain.PayoutDestination{Method: domain.MethodMobileMoney, Country: "KE", ProviderCode: "mpesa", Account: "254799999999"}
	if n := again(3, nil); n != 3 || f.prov.lastReq.Account != "254799999999" {
		t.Fatalf("%d payouts, last to %s", n, f.prov.lastReq.Account)
	}
}

// Money of a refused payout gets back to the merchant even if the ledger was down.
func TestPayout_ReleaseIsFinishedLater(t *testing.T) {
	f := newPaymentFixture(domain.PayoutResult{Status: domain.ProviderStatusFailed}, 1)
	f.ledger.releaseError = errors.New("ledger down")
	f.worker.RunOnce(context.Background())
	f.ledger.releaseError = nil
	service.NewPayoutStatusWorker(f.repo, f.svc).RunOnce(context.Background())
	for _, p := range f.repo.payouts {
		if p.Status != domain.StateReleased || !f.ledger.released {
			t.Fatalf("payout %s", p.Status)
		}
	}
}

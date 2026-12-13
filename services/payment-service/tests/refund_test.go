package tests

import (
	"context"
	"errors"
	"testing"
	"time"

	"payment-gateway/payment-service/internal/domain"
	"payment-gateway/payment-service/internal/infrastructure/workers"
	"payment-gateway/payment-service/internal/repository"
	"payment-gateway/payment-service/internal/service"

	"github.com/google/uuid"
)

// refundLedger keeps the merchant's balance and counts each refund step once.
type refundLedger struct {
	recordingLedger
	balance              int64
	holdErr, payErr      error
	holds, pays, cancels int
}

func (l *refundLedger) GetBalances(_ context.Context, _ uuid.UUID, _, currency string) ([]domain.AccountBalance, error) {
	return []domain.AccountBalance{{AccountGroup: "MERCHANT_PAYABLE", Currency: currency, BalanceMinorUnits: l.balance}}, nil
}
func (l *refundLedger) HoldRefund(_ context.Context, r *domain.Refund) error {
	if l.holdErr != nil {
		return l.holdErr
	}
	l.holds++
	l.balance -= r.MerchantAmount
	return nil
}
func (l *refundLedger) PayRefund(context.Context, *domain.Refund) error {
	if l.payErr != nil {
		return l.payErr
	}
	l.pays++
	return nil
}
func (l *refundLedger) CancelRefund(_ context.Context, r *domain.Refund) error {
	l.cancels++
	l.balance += r.MerchantAmount
	return nil
}

type refundWorld struct {
	*xbApp
	led  *refundLedger
	orch domain.PaymentOrchestrator
	pay  domain.Payment
}

// newRefundWorld has a KES 1,000.00 payment paid out to the merchant in ETB, and
// ETB 2,000.00 of other money on its balance.
func newRefundWorld(t *testing.T) *refundWorld {
	a := newXBApp(t, &mockProvider{status: "SUCCESS", externalRef: "col-1"}, true)
	a.db.AutoMigrate(&domain.Refund{}, &domain.RefundStateHistory{})
	a.create(t, "k1", nil)
	a.settle(t)
	repo := repository.NewSettlementRepository(a.db)
	p, _ := a.only(t)
	for _, s := range []string{domain.LegPending, domain.LegCompleted} {
		if err := repo.RecordPayout(context.Background(), domain.PayoutUpdate{PaymentID: p.ID, Attempt: 1, Status: s}); err != nil {
			t.Fatal(err)
		}
	}
	w := &refundWorld{xbApp: a, led: &refundLedger{balance: 200000}}
	w.orch = service.NewPaymentOrchestrator(repository.NewPaymentRepository(a.db), &mockMerchant{valid: true}, nil,
		&mockRisk{action: "ALLOW"}, a.prov, w.led, &a.pricing, service.WithFX(a.fx), service.WithRouting(a.route), service.WithSettlement(repo), cleared())
	w.pay, _ = a.only(t)
	return w
}

func (w *refundWorld) refund(key string, amount, max int64) (*domain.RefundResponse, error) {
	return w.orch.RefundForMerchant(context.Background(), w.pay.MerchantID, w.pay.Environment,
		&domain.RefundRequest{IdempotencyKey: key, PaymentID: w.pay.ID, Amount: amount, MaxMerchantAmount: max}, key)
}

func (w *refundWorld) work() {
	r := workers.NewRefundWorker(w.db, w.orch)
	r.QueryAfter = -time.Second
	r.RunOnce(context.Background())
}

func (w *refundWorld) status(t *testing.T, id uuid.UUID) domain.RefundState {
	t.Helper()
	var r domain.Refund
	if err := w.db.First(&r, "id = ?", id).Error; err != nil {
		t.Fatal(err)
	}
	return r.Status
}

func TestCrossBorderRefund_CostsTheMerchantTodaysRate(t *testing.T) {
	w := newRefundWorld(t)
	q, err := w.orch.QuoteRefund(context.Background(), w.pay.MerchantID, w.pay.Environment, w.pay.ID, 40000)
	// The fake rate is 0.95 both ways: 400.00 KES cost 400.00/0.95, rounded up.
	if err != nil || q.MerchantAmount != 42106 || q.MerchantCurrency != "ETB" || q.FxRate != "0.95" || !q.Covered {
		t.Fatalf("quote %+v %v", q, err)
	}
	if _, err := w.refund("low", 40000, 42105); !errors.Is(err, domain.ErrRefundCost) || w.led.holds != 0 {
		t.Fatalf("above the merchant's maximum: %v", err)
	}
	res, err := w.refund("r1", 40000, 42106)
	if err != nil || res.Status != domain.RefundStateRefunded || res.MerchantAmount != 42106 || res.MerchantCurrency != "ETB" {
		t.Fatalf("%+v %v", res, err)
	}
	if w.led.holds != 1 || w.led.pays != 1 || w.led.balance != 200000-42106 || w.prov.refunds != 1 || w.prov.lastOrigRef != "col-1" {
		t.Fatalf("holds %d pays %d balance %d refunds %d", w.led.holds, w.led.pays, w.led.balance, w.prov.refunds)
	}
	// Repeating the request returns the same refund, also when nothing is left to refund.
	if rest, err := w.refund("r2", 60000, 0); err != nil || rest.Status != domain.RefundStateRefunded {
		t.Fatalf("%+v %v", rest, err)
	}
	if again, err := w.refund("r2", 60000, 0); err != nil || w.prov.refunds != 2 || again.Status != domain.RefundStateRefunded {
		t.Fatalf("repeat: %+v %v, %d refunds", again, err, w.prov.refunds)
	}
	if _, err := w.refund("r3", 1, 0); !errors.Is(err, domain.ErrRefundAmount) {
		t.Fatalf("more than was paid: %v", err)
	}
}

func TestCrossBorderRefund_NeedsFreeBalance(t *testing.T) {
	w := newRefundWorld(t)
	w.led.balance = 42105
	if _, err := w.refund("r1", 40000, 0); !errors.Is(err, domain.ErrRefundNotCovered) || w.prov.refunds != 0 {
		t.Fatalf("got %v", err)
	}
	// Another payment's credit is on the balance but owed to its payout.
	w.led.balance = 42106 + 95000 - 1
	w.create(t, "k2", nil)
	if _, err := w.refund("r2", 40000, 0); !errors.Is(err, domain.ErrRefundNotCovered) {
		t.Fatalf("spent another payout's money: %v", err)
	}
	// The ledger has the last word: refused there, nothing is sent and the amount is free again.
	w.led.balance, w.led.holdErr = 1000000, domain.ErrInsufficientBalance
	res, err := w.refund("r3", 40000, 0)
	if err != nil || res.Status != domain.RefundStateFailed || w.prov.refunds != 0 {
		t.Fatalf("%+v %v", res, err)
	}
	var p domain.Payment
	if w.db.First(&p, "id = ?", w.pay.ID); p.RefundedAmount != 0 {
		t.Fatalf("refunded_amount %d", p.RefundedAmount)
	}
}

func TestCrossBorderRefund_WaitsForThePayout(t *testing.T) {
	w := newRefundWorld(t)
	w.db.Model(&domain.Payment{}).Where("id = ?", w.pay.ID).Update("settlement_status", domain.SettlementSettled)
	if _, err := w.refund("r1", 1000, 0); !errors.Is(err, domain.ErrInvalidState) {
		t.Fatalf("got %v", err)
	}
}

func TestCrossBorderRefund_RefusedGivesTheMoneyBack(t *testing.T) {
	w := newRefundWorld(t)
	w.prov.status = "FAILED"
	res, err := w.refund("r1", 40000, 0)
	if err != nil || res.Status != domain.RefundStateFailed || w.led.cancels != 1 || w.led.balance != 200000 {
		t.Fatalf("%+v %v cancels %d balance %d", res, err, w.led.cancels, w.led.balance)
	}
}

func TestRefund_InterruptedIsFinishedWithoutPayingTwice(t *testing.T) {
	w := newRefundWorld(t)
	w.led.holdErr = errors.New("ledger down")
	res, err := w.refund("r1", 40000, 0)
	if err != nil || res.Status != domain.RefundStateRequested || w.prov.refunds != 0 {
		t.Fatalf("%+v %v", res, err)
	}
	w.led.holdErr, w.prov.err = nil, errors.New("timeout")
	w.work() // held and sent, no answer
	if s := w.status(t, res.RefundID); s != domain.RefundStateUnknown || w.prov.refunds != 1 {
		t.Fatalf("%s after %d refunds", s, w.prov.refunds)
	}
	w.prov.err, w.prov.queryStatus, w.led.payErr = nil, "SUCCESS", errors.New("ledger down")
	w.work()
	if s := w.status(t, res.RefundID); s != domain.RefundStateUnknown {
		t.Fatalf("%s although it is not booked", s)
	}
	w.led.payErr = nil
	w.work()
	w.work()
	if s := w.status(t, res.RefundID); s != domain.RefundStateRefunded || w.prov.refunds != 1 || w.led.holds != 1 || w.led.pays != 1 {
		t.Fatalf("%s: %d refunds %d holds %d pays", s, w.prov.refunds, w.led.holds, w.led.pays)
	}
}

func TestDisputeTerms(t *testing.T) {
	w := newRefundWorld(t)
	d, err := w.orch.DisputeTerms(context.Background(), w.pay.ID, 40000)
	if err != nil || d.Hold.MerchantAmount != 42106 || d.Hold.MerchantCurrency != "ETB" || !d.Hold.Covered || d.Payment.MerchantID != w.pay.MerchantID {
		t.Fatalf("%+v %v", d, err)
	}
	if _, err := w.orch.DisputeTerms(context.Background(), w.pay.ID, 100001); !errors.Is(err, domain.ErrRefundAmount) {
		t.Fatalf("more than was paid: %v", err)
	}
	w.db.Model(&domain.Payment{}).Where("id = ?", w.pay.ID).Update("settlement_status", domain.SettlementReturned)
	if _, err := w.orch.DisputeTerms(context.Background(), w.pay.ID, 100); !errors.Is(err, domain.ErrInvalidState) {
		t.Fatalf("a returned payment: %v", err)
	}
}

func TestCostInMerchantCurrency(t *testing.T) {
	for _, c := range []struct {
		amount   int64
		from, to string
		rate     string
		want     int64
	}{
		{100000, "ETB", "KES", "1.18", 84746}, // rounded up
		{100, "KES", "KES", "1", 100},
		{1000, "UGX", "KES", "28.5", 3509},  // UGX has no minor unit: 1000 UGX = 35.09 KES
		{3509, "KES", "UGX", "0.035", 1003}, // KES 35.09 = 1002.57 UGX
	} {
		if got, err := domain.CostInMerchantCurrency(c.amount, c.from, c.to, c.rate); err != nil || got != c.want {
			t.Errorf("%+v: %d %v", c, got, err)
		}
	}
	for _, bad := range []string{"", "0", "-1", "x"} {
		if _, err := domain.CostInMerchantCurrency(1, "ETB", "KES", bad); err == nil {
			t.Errorf("rate %q accepted", bad)
		}
	}
}

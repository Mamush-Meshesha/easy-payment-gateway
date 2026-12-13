package tests

import (
	"context"
	"testing"

	"github.com/glebarez/sqlite"
	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"gorm.io/gorm"

	"payment-gateway/ledger-service/internal/domain"
	grpchandler "payment-gateway/ledger-service/internal/handler/grpc"
	"payment-gateway/ledger-service/internal/repository"
	"payment-gateway/ledger-service/internal/service"
	pb "payment-gateway/ledger-service/proto"
)

// ledgerWorld is a ledger with its own in-memory database.
type ledgerWorld struct {
	db   *gorm.DB
	repo domain.LedgerRepository
	srv  pb.LedgerServiceServer
}

func newLedgerWorld(t *testing.T) *ledgerWorld {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+uuid.NewString()+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&domain.Account{}, &domain.JournalEntry{}, &domain.JournalLine{}, &domain.OutboxEvent{}); err != nil {
		t.Fatal(err)
	}
	repo := repository.NewLedgerRepository(db)
	return &ledgerWorld{db: db, repo: repo, srv: grpchandler.NewLedgerGrpcServer(service.NewLedgerService(repo))}
}

// balance of the account in a group and currency; owner nil = system account.
func (w *ledgerWorld) balance(t *testing.T, owner *uuid.UUID, group, currency string) int64 {
	t.Helper()
	q := w.db.Model(&domain.Account{}).Where("account_group = ? AND currency = ? AND environment = 'LIVE'", group, currency)
	if owner == nil {
		q = q.Where("owner_id IS NULL")
	} else {
		q = q.Where("owner_id = ?", *owner)
	}
	var accs []domain.Account
	if err := q.Find(&accs).Error; err != nil {
		t.Fatal(err)
	}
	if len(accs) > 1 {
		t.Fatalf("%d accounts for %s %s", len(accs), group, currency)
	}
	if len(accs) == 0 {
		return 0
	}
	return accs[0].Balance
}

func (w *ledgerWorld) merchantAccount(t *testing.T, merchant uuid.UUID, currency string) string {
	t.Helper()
	res, err := w.srv.GetOrCreateMerchantAccount(context.Background(), &pb.GetOrCreateMerchantAccountRequest{
		MerchantId: merchant.String(), Currency: currency, Environment: "LIVE", AccountGroup: "MERCHANT_PAYABLE",
	})
	if err != nil || res.AccountId == "" {
		t.Fatalf("merchant account: %v", err)
	}
	return res.AccountId
}

func (w *ledgerWorld) post(t *testing.T, ref, currency string, lines ...*pb.JournalLineRequest) *pb.RecordJournalEntryResponse {
	t.Helper()
	res, err := w.srv.RecordJournalEntry(context.Background(), &pb.RecordJournalEntryRequest{
		ReferenceType: "PAYMENT", ReferenceId: ref, Currency: currency, Environment: "LIVE", Lines: lines,
	})
	if err != nil {
		t.Fatal(err)
	}
	return res
}

const legacyReceivable = "11111111-1111-1111-1111-111111111111"

// A posting in one currency never changes another currency's system account
// (it used to rewrite the single receivable's currency).
func TestSystemAccounts_ArePerCurrency(t *testing.T) {
	w := newLedgerWorld(t)
	m := uuid.New()
	etb, usd := w.merchantAccount(t, m, "ETB"), w.merchantAccount(t, m, "USD")

	if r := w.post(t, "p1", "ETB", &pb.JournalLineRequest{AccountId: legacyReceivable, Direction: "DEBIT", Amount: 1000},
		&pb.JournalLineRequest{AccountId: etb, Direction: "CREDIT", Amount: 1000}); !r.Success {
		t.Fatal(r.Error)
	}
	if r := w.post(t, "p2", "USD", &pb.JournalLineRequest{AccountGroup: "PROVIDER_RECEIVABLE", Direction: "DEBIT", Amount: 50},
		&pb.JournalLineRequest{AccountId: usd, Direction: "CREDIT", Amount: 50}); !r.Success {
		t.Fatal(r.Error)
	}
	if got := w.balance(t, nil, "PROVIDER_RECEIVABLE", "ETB"); got != 1000 {
		t.Errorf("ETB receivable = %d", got)
	}
	if got := w.balance(t, nil, "PROVIDER_RECEIVABLE", "USD"); got != 50 {
		t.Errorf("USD receivable = %d", got)
	}

	// A merchant account in another currency is refused, not converted.
	if r := w.post(t, "p3", "USD", &pb.JournalLineRequest{AccountGroup: "PROVIDER_RECEIVABLE", Direction: "DEBIT", Amount: 5},
		&pb.JournalLineRequest{AccountId: etb, Direction: "CREDIT", Amount: 5}); r.Success {
		t.Error("currency mismatch must be refused")
	}
	if r := w.post(t, "p4", "ETB", &pb.JournalLineRequest{AccountGroup: "CASH_IN_HAND", Direction: "DEBIT", Amount: 5},
		&pb.JournalLineRequest{AccountId: etb, Direction: "CREDIT", Amount: 5}); r.Success {
		t.Error("unknown group must be refused")
	}
}

// Existing fixed-ID system accounts keep receiving postings in their currency.
func TestSystemAccounts_LegacyAccountIsReused(t *testing.T) {
	w := newLedgerWorld(t)
	legacy := domain.Account{ID: uuid.MustParse(legacyReceivable), Name: "Provider Receivable", Type: domain.AccountTypeAsset,
		AccountGroup: "PROVIDER_RECEIVABLE", Currency: "ETB", Environment: "LIVE", Status: domain.AccountStatusActive, Balance: 700}
	if err := w.db.Create(&legacy).Error; err != nil {
		t.Fatal(err)
	}
	etb := w.merchantAccount(t, uuid.New(), "ETB")
	if r := w.post(t, "p1", "ETB", &pb.JournalLineRequest{AccountId: legacyReceivable, Direction: "DEBIT", Amount: 300},
		&pb.JournalLineRequest{AccountId: etb, Direction: "CREDIT", Amount: 300}); !r.Success {
		t.Fatal(r.Error)
	}
	var got domain.Account
	w.db.First(&got, "id = ?", legacyReceivable)
	if got.Balance != 1000 || got.Currency != "ETB" {
		t.Errorf("legacy account %+v", got)
	}
}

func crossBorder(merchant uuid.UUID, payment string) *pb.RecordCrossBorderEntryRequest {
	return &pb.RecordCrossBorderEntryRequest{
		PaymentId: payment, MerchantId: merchant.String(), Environment: "LIVE",
		SourceCurrency: "KES", SourceAmount: 100000, PlatformFee: 2000,
		TargetCurrency: "ETB", TargetAmount: 95000, FxLockId: "fxlock_1",
	}
}

// KES 1,000.00 collected, KES 20.00 fee, locked rate gives ETB 950.00 for the
// whole amount: the merchant gets ETB 931.00 (98% of it). Each currency balances.
func TestCrossBorder_PostsTwoBalancedEntries(t *testing.T) {
	w := newLedgerWorld(t)
	m := uuid.New()
	ctx := context.Background()

	res, err := w.srv.RecordCrossBorderEntry(ctx, crossBorder(m, "pay-1"))
	if err != nil || !res.Success || res.MerchantCredit != 93100 {
		t.Fatalf("got %+v err=%v", res, err)
	}
	checks := []struct {
		owner      *uuid.UUID
		group, cur string
		want       int64
	}{
		{nil, "PROVIDER_RECEIVABLE", "KES", 100000},
		{nil, "PLATFORM_REVENUE", "KES", 2000},
		{nil, "FX_POSITION", "KES", -98000}, // KES the platform owes to its FX position
		{nil, "FX_POSITION", "ETB", 93100},  // ETB it advanced to the merchant
		{&m, "MERCHANT_PAYABLE", "ETB", 93100},
		{&m, "MERCHANT_PAYABLE", "KES", 0},
	}
	for _, c := range checks {
		if got := w.balance(t, c.owner, c.group, c.cur); got != c.want {
			t.Errorf("%s %s = %d, want %d", c.group, c.cur, got, c.want)
		}
	}

	// Retrying is safe; a different amount for the same payment is refused.
	again, _ := w.srv.RecordCrossBorderEntry(ctx, crossBorder(m, "pay-1"))
	if !again.Success || again.MerchantCredit != 93100 || w.balance(t, &m, "MERCHANT_PAYABLE", "ETB") != 93100 {
		t.Fatalf("retry %+v", again)
	}
	other := crossBorder(m, "pay-1")
	other.TargetAmount = 99000
	if r, _ := w.srv.RecordCrossBorderEntry(ctx, other); r.Success {
		t.Error("same payment with another amount must be refused")
	}
}

// Both entries commit together or not at all.
func TestCrossBorder_IsAtomic(t *testing.T) {
	w := newLedgerWorld(t)
	frozen := domain.Account{ID: domain.SystemAccountID("FX_POSITION", "ETB", "LIVE"), Name: "fx", Type: domain.AccountTypeAsset,
		AccountGroup: "FX_POSITION", Currency: "ETB", Environment: "LIVE", Status: domain.AccountStatusFrozen}
	if err := w.db.Create(&frozen).Error; err != nil {
		t.Fatal(err)
	}
	res, _ := w.srv.RecordCrossBorderEntry(context.Background(), crossBorder(uuid.New(), "pay-2"))
	if res.Success {
		t.Fatal("target side must fail on a frozen account")
	}
	var n int64
	w.db.Model(&domain.JournalEntry{}).Where("reference_id = ?", "pay-2").Count(&n)
	if n != 0 || w.balance(t, nil, "PROVIDER_RECEIVABLE", "KES") != 0 {
		t.Errorf("source side was posted alone: entries=%d", n)
	}
}

func TestCrossBorder_RejectsInvalidRequests(t *testing.T) {
	w := newLedgerWorld(t)
	m := uuid.New()
	for name, mut := range map[string]func(r *pb.RecordCrossBorderEntryRequest){
		"same currency":   func(r *pb.RecordCrossBorderEntryRequest) { r.TargetCurrency = "KES" },
		"fee = amount":    func(r *pb.RecordCrossBorderEntryRequest) { r.PlatformFee = r.SourceAmount },
		"no environment":  func(r *pb.RecordCrossBorderEntryRequest) { r.Environment = "" },
		"zero conversion": func(r *pb.RecordCrossBorderEntryRequest) { r.TargetAmount = 0 },
		"bad merchant":    func(r *pb.RecordCrossBorderEntryRequest) { r.MerchantId = "x" },
	} {
		req := crossBorder(m, "pay-"+name)
		mut(req)
		if r, _ := w.srv.RecordCrossBorderEntry(context.Background(), req); r.Success {
			t.Errorf("%s: accepted", name)
		}
	}
}

// Settlement reserves from the balance payments credit (MERCHANT_PAYABLE) and
// the wallet/dashboard read; it used to use an AVAILABLE account nothing funded.
func TestSettlement_ReservesFromMerchantPayable(t *testing.T) {
	w := newLedgerWorld(t)
	m := uuid.New()
	ctx := context.Background()
	if res, _ := w.srv.RecordCrossBorderEntry(ctx, crossBorder(m, "pay-3")); !res.Success {
		t.Fatal(res.Error)
	}
	if err := w.repo.ReserveFunds(ctx, m, "LIVE", "ETB", 50000, "po-1"); err != nil {
		t.Fatal(err)
	}
	if p, r := w.balance(t, &m, "MERCHANT_PAYABLE", "ETB"), w.balance(t, &m, "SETTLEMENT_RESERVE", "ETB"); p != 43100 || r != 50000 {
		t.Fatalf("after reserve: payable=%d reserve=%d", p, r)
	}
	if err := w.repo.ReserveFunds(ctx, m, "LIVE", "ETB", 50000, "po-2"); err == nil {
		t.Error("reserving more than the balance must fail")
	}
	if err := w.repo.ReleaseReservedFunds(ctx, m, "LIVE", "ETB", 50000, "po-1"); err != nil {
		t.Fatal(err)
	}
	if err := w.repo.ReserveFunds(ctx, m, "LIVE", "ETB", 93100, "po-3"); err != nil {
		t.Fatal(err)
	}
	if err := w.repo.CompleteSettlement(ctx, m, "LIVE", "ETB", 93100, "po-3"); err != nil {
		t.Fatal(err)
	}
	if p, r, s := w.balance(t, &m, "MERCHANT_PAYABLE", "ETB"), w.balance(t, &m, "SETTLEMENT_RESERVE", "ETB"), w.balance(t, &m, "SETTLED", "ETB"); p != 0 || r != 0 || s != 93100 {
		t.Errorf("after payout: payable=%d reserve=%d settled=%d", p, r, s)
	}
}

// A return undoes the payment for the merchant, the fee and the FX position,
// and owes the payer the full amount until the provider paid it.
func TestReturn_OwedThenPaid(t *testing.T) {
	w, m, ctx := newLedgerWorld(t), uuid.New(), context.Background()
	w.srv.RecordCrossBorderEntry(ctx, crossBorder(m, "pay-1"))
	step := func(s pb.RecordReturnRequest_Step) error {
		_, err := w.srv.RecordReturn(ctx, &pb.RecordReturnRequest{PaymentId: "pay-1", Step: s})
		return err
	}
	if err := step(pb.RecordReturnRequest_PAID); status.Code(err) != codes.NotFound {
		t.Fatalf("paid before owed: %v", err)
	}
	for i := 0; i < 2; i++ { // repeating is harmless
		if err := step(pb.RecordReturnRequest_OWED); err != nil {
			t.Fatal(err)
		}
	}
	check := func(receivable, owed int64) {
		t.Helper()
		for _, c := range []struct {
			owner      *uuid.UUID
			group, cur string
			want       int64
		}{
			{nil, "PROVIDER_RECEIVABLE", "KES", receivable}, {nil, "PAYER_RETURN_PAYABLE", "KES", owed},
			{nil, "PLATFORM_REVENUE", "KES", 0}, {nil, "FX_POSITION", "KES", 0}, {nil, "FX_POSITION", "ETB", 0},
			{&m, "MERCHANT_PAYABLE", "ETB", 0},
		} {
			if got := w.balance(t, c.owner, c.group, c.cur); got != c.want {
				t.Errorf("%s %s = %d, want %d", c.group, c.cur, got, c.want)
			}
		}
	}
	check(100000, 100000)
	for i := 0; i < 2; i++ {
		if err := step(pb.RecordReturnRequest_PAID); err != nil {
			t.Fatal(err)
		}
	}
	check(0, 0)
}

// Nothing is booked when the merchant no longer holds the credit.
func TestReturn_MerchantWithoutTheMoney(t *testing.T) {
	w, m, ctx := newLedgerWorld(t), uuid.New(), context.Background()
	w.srv.RecordCrossBorderEntry(ctx, crossBorder(m, "pay-1"))
	if err := w.repo.ReserveFunds(ctx, m, "LIVE", "ETB", 1, "other-payout"); err != nil {
		t.Fatal(err)
	}
	_, err := w.srv.RecordReturn(ctx, &pb.RecordReturnRequest{PaymentId: "pay-1", Step: pb.RecordReturnRequest_OWED})
	if status.Code(err) != codes.FailedPrecondition || w.balance(t, nil, "PAYER_RETURN_PAYABLE", "KES") != 0 || w.balance(t, nil, "PLATFORM_REVENUE", "KES") != 2000 {
		t.Fatalf("got %v", err)
	}
}

// An entry with a no_overdraft line is refused as a whole when not covered.
func TestJournalEntry_NoOverdraft(t *testing.T) {
	w, m := newLedgerWorld(t), uuid.New()
	w.srv.RecordCrossBorderEntry(context.Background(), crossBorder(m, "pay-1")) // ETB 93100 to the merchant
	acc := w.merchantAccount(t, m, "ETB")
	hold := func(ref string, amount int64) *pb.RecordJournalEntryResponse {
		return w.post(t, ref, "ETB",
			&pb.JournalLineRequest{AccountId: acc, Direction: "DEBIT", Amount: amount, NoOverdraft: true},
			&pb.JournalLineRequest{AccountGroup: "DISPUTE_HOLD", Direction: "CREDIT", Amount: amount})
	}
	if res := hold("h1", 93101); res.Success || !res.InsufficientFunds || w.balance(t, nil, "DISPUTE_HOLD", "ETB") != 0 {
		t.Fatalf("got %+v", res)
	}
	if res := hold("h1", 93100); !res.Success || w.balance(t, &m, "MERCHANT_PAYABLE", "ETB") != 0 {
		t.Fatalf("got %+v", res)
	}
}

// Payments open positions in two currencies; treasury's exchange closes them.
func TestFxTrade_ClosesThePosition(t *testing.T) {
	w, m, ctx := newLedgerWorld(t), uuid.New(), context.Background()
	w.srv.RecordCrossBorderEntry(ctx, crossBorder(m, "pay-1")) // KES 98000 in, ETB 93100 out
	positions := func() map[string]int64 {
		res, err := w.srv.ListFxPositions(ctx, &pb.ListFxPositionsRequest{Environment: "LIVE"})
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]int64{}
		for _, p := range res.Positions {
			out[p.Currency] = p.Balance
		}
		return out
	}
	if p := positions(); p["KES"] != -98000 || p["ETB"] != 93100 {
		t.Fatalf("opened %v", p)
	}
	trade := &pb.RecordFxTradeRequest{TradeId: uuid.NewString(), Environment: "LIVE", SoldCurrency: "KES", SoldAmount: 98000, BoughtCurrency: "ETB", BoughtAmount: 93000, BankReference: "DEAL-1"}
	for i := 0; i < 2; i++ { // repeating is harmless
		if _, err := w.srv.RecordFxTrade(ctx, trade); err != nil {
			t.Fatal(err)
		}
	}
	if p := positions(); p["KES"] != 0 || p["ETB"] != 100 || w.balance(t, nil, "TREASURY_FLOAT", "ETB") != 93000 || w.balance(t, nil, "TREASURY_FLOAT", "KES") != -98000 {
		t.Fatalf("closed %v", p)
	}
	trade.SoldAmount = 1
	if _, err := w.srv.RecordFxTrade(ctx, trade); status.Code(err) != codes.AlreadyExists {
		t.Fatalf("the same trade with other figures: %v", err)
	}
	for name, change := range map[string]func(*pb.RecordFxTradeRequest){
		"id": func(r *pb.RecordFxTradeRequest) { r.TradeId = "x" }, "environment": func(r *pb.RecordFxTradeRequest) { r.Environment = "" },
		"amount": func(r *pb.RecordFxTradeRequest) { r.BoughtAmount = 0 }, "currency": func(r *pb.RecordFxTradeRequest) { r.BoughtCurrency = "KES" },
		"reference": func(r *pb.RecordFxTradeRequest) { r.BankReference = " " },
	} {
		bad := &pb.RecordFxTradeRequest{TradeId: uuid.NewString(), Environment: "LIVE", SoldCurrency: "KES", SoldAmount: 1, BoughtCurrency: "ETB", BoughtAmount: 1, BankReference: "D"}
		change(bad)
		if _, err := w.srv.RecordFxTrade(ctx, bad); status.Code(err) != codes.InvalidArgument {
			t.Errorf("%s: %v", name, err)
		}
	}
}

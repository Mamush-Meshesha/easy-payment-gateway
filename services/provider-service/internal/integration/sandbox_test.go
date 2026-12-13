package integration_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"testing"
	"time"

	"payment-gateway/go-schemes"
	"payment-gateway/provider-service/internal/domain"
	"payment-gateway/provider-service/internal/integration"
)

func TestSandboxProvidersFromEnv(t *testing.T) {
	sps, err := integration.SandboxProvidersFromEnv(envOf(map[string]string{"SANDBOX_PROVIDERS": "sandbox_ke:KE:KES:150, sandbox_sn:sn:xof"}))
	if err != nil || len(sps) != 2 {
		t.Fatalf("got %v err=%v", sps, err)
	}
	if sps[0] != (integration.SandboxProvider{Code: "sandbox_ke", Country: "KE", Currency: "KES", FeeBps: 150}) ||
		sps[1] != (integration.SandboxProvider{Code: "sandbox_sn", Country: "SN", Currency: "XOF"}) {
		t.Fatalf("parsed %+v", sps)
	}
	for _, bad := range []string{"mpesa_ke:KE:KES", "sandbox_ke:KEN:KES", "sandbox_ke:KE:ZZZ", "sandbox_ke:KE", "sandbox_ke:KE:KES:x"} {
		if _, err := integration.SandboxProvidersFromEnv(envOf(map[string]string{"SANDBOX_PROVIDERS": bad})); err == nil {
			t.Errorf("%q must be rejected", bad)
		}
	}
}

// A sandbox serves TEST payments only: LIVE can neither enable it nor reach it.
func TestRegistry_SandboxIsTestOnly(t *testing.T) {
	reg, err := integration.RegistryFromEnv(envOf(map[string]string{"SANDBOX_PROVIDERS": "sandbox_ke:KE:KES"}))
	if err != nil {
		t.Fatal(err)
	}
	if a, err := reg.For("sandbox_ke", "TEST"); err != nil {
		t.Fatal(err)
	} else if _, ok := a.(*integration.SandboxAdapter); !ok {
		t.Fatalf("TEST sandbox_ke got %T", a)
	}
	if _, err := reg.For("sandbox_ke", "LIVE"); !errors.Is(err, domain.ErrProviderNotEnabled) {
		t.Fatalf("LIVE sandbox_ke: err=%v", err)
	}
	if _, err := integration.RegistryFromEnv(envOf(map[string]string{"PROVIDERS_ENABLED": "sandbox_ke", "SANDBOX_PROVIDERS": "sandbox_ke:KE:KES"})); err == nil {
		t.Fatal("enabling a sandbox for LIVE must fail at startup")
	}
}

func TestSandbox_AsyncOutcomes(t *testing.T) {
	ctx := context.Background()
	a := integration.NewSandboxAdapter(integration.SandboxProvider{Code: "sandbox_ke", Country: "KE", Currency: "KES", FeeBps: 150})

	cases := map[string]string{"0712345671": domain.StatusSuccess, "0712345670": domain.StatusFailed, "0712345679": domain.StatusPending}
	for phone, want := range cases {
		r, err := a.Collect(ctx, domain.CollectRequest{Ref: phone, Amount: 10000, Currency: "KES", Environment: "TEST",
			Payer: domain.Payer{Msisdn: phone, Country: "KE"}})
		if err != nil || r.Status != domain.StatusPending || r.ExternalRef == "" || r.Fee != 150 {
			t.Fatalf("collect %s: %+v err=%v", phone, r, err)
		}
		q, _ := a.QueryStatus(ctx, domain.QueryRequest{Operation: domain.OpCollect, ExternalRef: r.ExternalRef})
		if q.Status != want {
			t.Errorf("%s: query %s, want %s", phone, q.Status, want)
		}
	}

	p, err := a.Payout(ctx, domain.PayoutRequest{Ref: "po", Amount: 500, Currency: "KES", Payee: domain.Party{Msisdn: "0712345671", Country: "KE"}})
	if err != nil || p.Status != domain.StatusPending {
		t.Fatalf("payout %+v err=%v", p, err)
	}
	if q, _ := a.QueryStatus(ctx, domain.QueryRequest{Operation: domain.OpPayout, ExternalRef: p.ExternalRef}); q.Status != domain.StatusSuccess {
		t.Errorf("payout query %s", q.Status)
	}

	// Wrong currency or country is refused; an unknown reference is UNKNOWN.
	if r, _ := a.Collect(ctx, domain.CollectRequest{Ref: "x", Amount: 1, Currency: "ETB", Payer: domain.Payer{Msisdn: "0712345671", Country: "KE"}}); r.Status != domain.StatusFailed {
		t.Errorf("ETB on KES sandbox: %s", r.Status)
	}
	if r, _ := a.Collect(ctx, domain.CollectRequest{Ref: "x", Amount: 1, Currency: "KES", Payer: domain.Payer{Msisdn: "0911223344", Country: "ET"}}); r.Status != domain.StatusFailed {
		t.Errorf("ET payer on KE sandbox: %s", r.Status)
	}
	if q, err := a.QueryStatus(ctx, domain.QueryRequest{Operation: domain.OpCollect, Ref: "never-sent"}); err != nil || q.Status != domain.StatusNotFound {
		t.Fatalf("our reference that never arrived: %+v (%v)", q, err)
	}
	if q, _ := a.QueryStatus(ctx, domain.QueryRequest{Operation: domain.OpCollect, ExternalRef: "nope"}); q.Status != domain.StatusUnknown {
		t.Errorf("unknown ref: %s", q.Status)
	}
}

// The hub must be able to play every scheme of the catalog in every currency.
func TestSandboxHub_EveryScheme(t *testing.T) {
	ctx := context.Background()
	raw, err := os.ReadFile("../../../../packages/go-msisdn/testdata/samples.json")
	if err != nil {
		t.Fatal(err)
	}
	var samples map[string]struct{ Mobile string }
	if err := json.Unmarshal(raw, &samples); err != nil {
		t.Fatal(err)
	}
	hub := integration.NewSandboxHub()
	n := 0
	for _, s := range schemes.All() {
		for _, cur := range s.Currencies {
			n++
			ref := s.Code + "-" + cur
			party := domain.Party{Country: s.Country, Msisdn: samples[s.Country].Mobile}
			out := domain.PayoutRequest{Ref: "o-" + ref, Amount: 100, Currency: cur, Scheme: s.Code, Payee: party}
			if s.Type == schemes.TypeBank {
				out.Payee.Msisdn, out.Account = "", "0011223344551"
			}
			for op, r := range map[string]func() (domain.Result, error){
				domain.OpPayout: func() (domain.Result, error) { return hub.Payout(ctx, out) },
				domain.OpCollect: func() (domain.Result, error) {
					return hub.Collect(ctx, domain.CollectRequest{Ref: "c-" + ref, Amount: 100, Currency: cur, Scheme: s.Code, Payer: party})
				},
			} {
				res, err := r()
				if offered := slices.Contains(s.Capabilities, op); (res.Status != domain.StatusFailed) != offered {
					t.Errorf("%s %s %s: %s (%v), the catalog offers it: %v", op, s.Code, cur, res.Status, err, offered)
				}
			}
		}
	}
	if n < 160 {
		t.Errorf("only %d schemes tried", n)
	}
}

func TestSandboxHub_LastDigitDecides(t *testing.T) {
	ctx := context.Background()
	hub := integration.NewSandboxHub()
	hub.UseResultStore(integration.NewMemoryResults())
	for digit, want := range map[string]struct{ send, final string }{
		"1": {domain.StatusPending, domain.StatusSuccess},
		"0": {domain.StatusPending, domain.StatusFailed},
		"7": {domain.StatusPending, domain.StatusFailed},
		"9": {domain.StatusPending, domain.StatusPending},
		"6": {domain.StatusPending, domain.StatusPending}, // until the delay is over
		"5": {domain.StatusUnknown, domain.StatusSuccess},
	} {
		// The wallet comes from the number when no scheme is named.
		r, _ := hub.Payout(ctx, domain.PayoutRequest{Ref: "p" + digit, Amount: 100, Currency: "KES", Payee: domain.Party{Msisdn: "071234567" + digit, Country: "KE"}})
		q, _ := hub.QueryStatus(ctx, domain.QueryRequest{Operation: domain.OpPayout, Ref: "p" + digit, ExternalRef: r.ExternalRef})
		if r.Status != want.send || q.Status != want.final {
			t.Errorf("…%s: sent %s, final %s, want %+v", digit, r.Status, q.Status, want)
		}
	}
	// A bank account follows the same rule.
	bank := domain.PayoutRequest{Ref: "b", Amount: 100, Currency: "KES", Scheme: "bank_ke", Account: "0110123450", BankCode: "KCB", Payee: domain.Party{Country: "KE"}}
	r, err := hub.Payout(ctx, bank)
	if q, _ := hub.QueryStatus(ctx, domain.QueryRequest{Operation: domain.OpPayout, Ref: "b", ExternalRef: r.ExternalRef}); err != nil || q.Status != domain.StatusFailed {
		t.Errorf("bank account …0: %s err=%v", q.Status, err)
	}

	// Paid, but too late to refund.
	c, _ := hub.Collect(ctx, domain.CollectRequest{Ref: "late", Amount: 100, Currency: "KES", Payer: domain.Payer{Msisdn: "0712345674", Country: "KE"}})
	ref, _ := hub.Refund(ctx, domain.RefundRequest{Ref: "r", OriginalExternalRef: c.ExternalRef, Amount: 100, Currency: "KES"})
	if q, _ := hub.QueryStatus(ctx, domain.QueryRequest{Operation: domain.OpRefund, Ref: "r", ExternalRef: ref.ExternalRef}); q.Status != domain.StatusFailed {
		t.Errorf("late refund: %s", q.Status)
	}
}

func TestSandboxHub_Refuses(t *testing.T) {
	ctx := context.Background()
	hub := integration.NewSandboxHub()
	ke := domain.Party{Msisdn: "0712345671", Country: "KE"}
	for name, req := range map[string]domain.PayoutRequest{
		"unknown scheme":     {Scheme: "mpesa_zz", Currency: "KES", Payee: ke},
		"scheme elsewhere":   {Scheme: "mtn_momo_gh", Currency: "GHS", Payee: ke},
		"other currency":     {Scheme: "mpesa_ke", Currency: "UGX", Payee: ke},
		"bank, no account":   {Scheme: "bank_ke", Currency: "KES", Payee: ke},
		"impossible number":  {Scheme: "mpesa_ke", Currency: "KES", Payee: domain.Party{Msisdn: "12", Country: "KE"}},
		"no scheme, no hint": {Currency: "KES", Payee: domain.Party{Country: "KE"}},
	} {
		req.Ref, req.Amount = name, 100
		if r, err := hub.Payout(ctx, req); err == nil || r.Status != domain.StatusFailed {
			t.Errorf("%s: %+v err=%v", name, r, err)
		}
	}
	if _, err := integration.NewRegistry(nil).For(integration.SandboxHub, "LIVE"); !errors.Is(err, domain.ErrProviderNotEnabled) {
		t.Errorf("the hub served LIVE: %v", err)
	}
}

func TestTheSandboxWritesStatements(t *testing.T) {
	ctx := context.Background()
	a := integration.NewSandboxAdapter(integration.SandboxProvider{Code: "sandbox_ke", Country: "KE", Currency: "KES", FeeBps: 100})
	start := time.Now()
	for i, phone := range []string{"254711223341", "254711223313", "254711223323", "254711223333", "254711223340"} {
		if _, err := a.Collect(ctx, domain.CollectRequest{Ref: fmt.Sprint("p", i), Amount: 10_000, Currency: "KES", Payer: domain.Payer{Msisdn: phone, Country: "KE"}}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := a.Payout(ctx, domain.PayoutRequest{Ref: "out", Amount: 5_000, Currency: "KES", Payee: domain.Party{Msisdn: "254711223341", Country: "KE"}}); err != nil {
		t.Fatal(err)
	}

	st, err := a.Statement(ctx, "KES", start, time.Now().Add(time.Second))
	// One as it was, one short, one twice, and the payout; not the declined or the missing one.
	if err != nil || len(st.Lines) != 5 {
		t.Fatalf("got %d lines, err=%v", len(st.Lines), err)
	}
	net := int64(0)
	for _, l := range st.Lines {
		if l.Out {
			net -= l.Amount + l.Fee
		} else {
			net += l.Amount - l.Fee
		}
	}
	if want := int64(10_000 + 9_900 + 2*10_000 - 5_000 - 4*100 - 50); net != want || st.Closing-st.Opening != want {
		t.Errorf("lines give %d and balances %d, want %d", net, st.Closing-st.Opening, want)
	}

	later, err := a.Statement(ctx, "KES", time.Now().Add(time.Second), time.Now().Add(2*time.Second))
	if err != nil || len(later.Lines) != 0 || later.Opening != st.Closing {
		t.Errorf("the next statement must go on at %d: %+v, err=%v", st.Closing, later, err)
	}
	if _, err := a.Statement(ctx, "ETB", start, time.Now()); !errors.Is(err, domain.ErrNotSupported) {
		t.Errorf("another currency: got %v", err)
	}
}

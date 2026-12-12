package conformance

import (
	"context"
	"slices"
	"testing"

	"payment-gateway/provider-service/internal/domain"
)

// Every rail must pass every check it has a case for.
func TestAdaptersConform(t *testing.T) {
	files, err := loadCases()
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		t.Run(f.Provider+"/"+f.Scheme, func(t *testing.T) {
			rep, err := run(context.Background(), f)
			if err != nil {
				t.Fatal(err)
			}
			passed := 0
			for _, r := range rep.Results {
				switch r.Outcome {
				case Fail:
					t.Errorf("%s: %s", r.Check, r.Detail)
				case Missing:
					t.Logf("%s: missing", r.Check)
				case Pass:
					passed++
				}
			}
			if passed == 0 {
				t.Error("nothing was checked")
			}
		})
	}
}

func caseFor(t *testing.T, provider string) caseFile {
	t.Helper()
	files, err := loadCases()
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(files, func(f caseFile) bool { return f.Provider == provider })
	if i < 0 {
		t.Fatalf("no cases for %s", provider)
	}
	return files[i]
}

func report(t *testing.T, f caseFile) *Report {
	t.Helper()
	rep, err := run(context.Background(), f)
	if err != nil {
		t.Fatal(err)
	}
	return rep
}

func outcome(rep *Report, name string) Outcome {
	for _, r := range rep.Results {
		if r.Check == name {
			return r.Outcome
		}
	}
	return ""
}

// recorded marks every case as captured from the partner and fills the gaps
// with a copy of a passing case.
func recorded(f caseFile, fill map[string]string) caseFile {
	for missing, from := range fill {
		f.Cases[missing] = f.Cases[from]
	}
	for name, c := range f.Cases {
		c.RecordedAt = "2027-01-10"
		f.Cases[name] = c
	}
	return f
}

func TestOnlyRecordedCasesCertify(t *testing.T) {
	f := caseFor(t, "mpesa")
	if got := report(t, f).Certified; len(got) != 0 {
		t.Fatalf("documentation cases certified %v", got)
	}
	// One capability is complete, the others still have gaps.
	if got := report(t, recorded(f, map[string]string{"collect_duplicate": "collect_success"})).Certified; !slices.Equal(got, []string{domain.OpCollect}) {
		t.Errorf("certified %v, want COLLECT only", got)
	}
	// One case still from documentation is enough to withhold it.
	one := f.Cases["collect_declined"]
	one.RecordedAt = ""
	f.Cases["collect_declined"] = one
	if got := report(t, f).Certified; len(got) != 0 {
		t.Errorf("certified %v with an unrecorded case", got)
	}

	sandbox := recorded(caseFor(t, "sandbox_hub"), map[string]string{"refund_after_window": "payout_declined"})
	if got := report(t, sandbox).Certified; len(got) != 0 {
		t.Errorf("our own sandbox was certified for %v", got)
	}
}

// The kit has to notice when a partner's answer and the adapter disagree.
func TestKitCatchesFaults(t *testing.T) {
	for name, c := range map[string]struct {
		check  string
		break_ func(*caseFile)
	}{
		"paid less than asked": {"collect_success", func(f *caseFile) {
			tc := f.Cases["collect_success"]
			tc.Amount = 20000
			tc.HTTP[0].Expect = nil
			f.Cases["collect_success"] = tc
		}},
		"declined but reported paid": {"collect_declined", func(f *caseFile) { f.Cases["collect_declined"] = f.Cases["collect_success"] }},
		"amount not in the request": {"refund_partial", func(f *caseFile) {
			tc := f.Cases["refund_partial"]
			tc.Amount = 5000
			f.Cases["refund_partial"] = tc
		}},
		"result of another request": {"payout_success", func(f *caseFile) {
			tc := f.Cases["payout_success"]
			tc.Result = `{"Result":{"ResultCode":0,"ConversationID":"AG_OTHER","TransactionID":"X"}}`
			f.Cases["payout_success"] = tc
		}},
		"unexpected endpoint": {"collect_success", func(f *caseFile) {
			tc := f.Cases["collect_success"]
			tc.HTTP[0].Path = "/elsewhere"
			f.Cases["collect_success"] = tc
		}},
	} {
		f := caseFor(t, "mpesa")
		c.break_(&f)
		if got := outcome(report(t, f), c.check); got != Fail {
			t.Errorf("%s: %s is %q, want FAIL", name, c.check, got)
		}
	}
}

// Cases can never point an adapter at a real partner.
func TestKitStaysLocal(t *testing.T) {
	f := caseFor(t, "mpesa")
	f.Config["MPESA_BASE_URL"] = "https://api.safaricom.et"
	if _, err := run(context.Background(), f); err == nil {
		t.Fatal("a real base URL must be refused")
	}
}

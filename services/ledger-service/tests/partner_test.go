package tests

import (
	"context"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"payment-gateway/ledger-service/internal/domain"
	pb "payment-gateway/ledger-service/proto"
)

func TestPartnerStatements(t *testing.T) {
	w, ctx := newLedgerWorld(t), context.Background()
	entry := func(ref, partner string, amount int64, debit, credit string) *pb.PartnerEntry {
		return &pb.PartnerEntry{ReferenceId: ref, Environment: "LIVE", Partner: partner, Currency: "KES", Amount: amount, DebitGroup: debit, CreditGroup: credit}
	}
	book := func(entries ...*pb.PartnerEntry) codes.Code {
		_, err := w.srv.RecordPartnerEntries(ctx, &pb.RecordPartnerEntriesRequest{Entries: entries})
		return status.Code(err)
	}
	lines := []*pb.PartnerEntry{
		entry("a", "mpesa", 1000, domain.GroupPartnerBalance, domain.GroupProviderReceivable),
		entry("a:fee", "mpesa", 15, domain.GroupPartnerCost, domain.GroupPartnerBalance),
		entry("b", "airtel", 300, domain.GroupPartnerBalance, domain.GroupPartnerSuspense),
	}
	for range 2 { // the second time changes nothing
		if c := book(lines...); c != codes.OK {
			t.Fatalf("got %v", c)
		}
	}
	for partner, want := range map[string]int64{"mpesa": 985, "airtel": 300, "nobody": 0} {
		res, err := w.srv.GetPartnerBalance(ctx, &pb.GetPartnerBalanceRequest{Environment: "LIVE", Partner: partner, Currency: "KES"})
		if err != nil || res.Balance != want {
			t.Errorf("%s: got %d, want %d (%v)", partner, res.GetBalance(), want, err)
		}
	}
	if got := w.balance(t, nil, domain.GroupProviderReceivable, "KES"); got != -1000 {
		t.Errorf("receivable: got %d", got)
	}
	for name, e := range map[string]*pb.PartnerEntry{
		"a merchant's money": entry("c", "mpesa", 1, domain.GroupPartnerBalance, domain.GroupMerchantPayable),
		"the fees":           entry("c", "mpesa", 1, domain.GroupPlatformRevenue, domain.GroupPartnerBalance),
		"one account":        entry("c", "mpesa", 1, domain.GroupPartnerCost, domain.GroupPartnerCost),
		"nothing":            entry("c", "mpesa", 0, domain.GroupPartnerBalance, domain.GroupPartnerCost),
		"no partner":         entry("c", "", 1, domain.GroupPartnerBalance, domain.GroupPartnerCost),
	} {
		if c := book(e); c != codes.InvalidArgument {
			t.Errorf("%s: got %v", name, c)
		}
	}
	if c := book(entry("a", "mpesa", 999, domain.GroupPartnerBalance, domain.GroupProviderReceivable)); c != codes.AlreadyExists {
		t.Errorf("other figures: got %v", c)
	}
}

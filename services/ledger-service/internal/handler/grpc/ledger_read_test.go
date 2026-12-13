package grpc

import (
	"context"
	"testing"
	"time"

	grpcauth "payment-gateway/go-grpc-auth"
	authpb "payment-gateway/go-grpc-auth/proto"
	"payment-gateway/ledger-service/internal/domain"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestEntryCursorRoundTrip(t *testing.T) {
	c := domain.EntryCursor{CreatedAt: time.Date(2026, 12, 10, 9, 30, 0, 123456789, time.UTC), ID: uuid.New()}
	got, err := domain.DecodeEntryCursor(c.Encode())
	if err != nil || !got.CreatedAt.Equal(c.CreatedAt) || got.ID != c.ID {
		t.Fatalf("round trip: got %+v, %v; want %+v", got, err, c)
	}
	for _, bad := range []string{"", "not-base64!", "bm8tc2VwYXJhdG9y", c.ID.String()} {
		if _, err := domain.DecodeEntryCursor(bad); err == nil {
			t.Errorf("cursor %q was accepted", bad)
		}
	}
}

func TestBalanceChangesFollowTheMerchantsAccounts(t *testing.T) {
	payable := domain.Account{ID: uuid.New(), Type: domain.AccountTypeLiability, AccountGroup: domain.GroupMerchantPayable}
	reserve := domain.Account{ID: uuid.New(), Type: domain.AccountTypeLiability, AccountGroup: domain.GroupSettlementReserve}
	owned := map[uuid.UUID]domain.Account{payable.ID: payable, reserve.ID: reserve}
	platform := uuid.New()

	// Payment: provider receivable debited, merchant payable credited 970, fee 30 to the platform.
	payment := []domain.JournalLine{
		{AccountID: platform, Direction: domain.DirectionDebit, Amount: 1000},
		{AccountID: payable.ID, Direction: domain.DirectionCredit, Amount: 970},
		{AccountID: uuid.New(), Direction: domain.DirectionCredit, Amount: 30},
	}
	got := balanceChanges(payment, owned)
	if len(got) != 1 || got[0].AccountGroup != domain.GroupMerchantPayable || got[0].Amount != 970 {
		t.Fatalf("payment changes: %+v", got)
	}

	// Payout reserve: available goes down, reserved goes up, in line order.
	reserveLines := []domain.JournalLine{
		{AccountID: payable.ID, Direction: domain.DirectionDebit, Amount: 500},
		{AccountID: reserve.ID, Direction: domain.DirectionCredit, Amount: 500},
	}
	got = balanceChanges(reserveLines, owned)
	if len(got) != 2 || got[0].Amount != -500 || got[1].AccountGroup != domain.GroupSettlementReserve || got[1].Amount != 500 {
		t.Fatalf("reserve changes: %+v", got)
	}

	// An entry that touches none of the merchant's accounts changes nothing for them.
	if got = balanceChanges(payment, map[uuid.UUID]domain.Account{}); len(got) != 0 {
		t.Fatalf("unrelated entry: %+v", got)
	}
}

func userCtx(merchantID string, roles ...string) context.Context {
	return grpcauth.InjectRequestContext(context.Background(), &authpb.RequestContext{AuthType: "USER", MerchantId: merchantID, Roles: roles})
}

func TestAuthorizeMerchantRead(t *testing.T) {
	own, other := uuid.NewString(), uuid.NewString()
	denied := func(ctx context.Context, requested string) bool {
		_, err := authorizeMerchantRead(ctx, requested)
		return status.Code(err) == codes.PermissionDenied
	}
	if id, err := authorizeMerchantRead(userCtx(own, "MERCHANT_OWNER"), own); err != nil || id.String() != own {
		t.Fatalf("own merchant: %v %v", id, err)
	}
	if !denied(userCtx(own, "MERCHANT_OWNER"), other) {
		t.Error("a user read another merchant's ledger")
	}
	if !denied(userCtx(own, "MERCHANT_OWNER"), "") {
		t.Error("a user read across merchants")
	}
	if _, err := authorizeMerchantRead(userCtx("", "SUPER_ADMIN"), ""); err != nil {
		t.Errorf("super admin across merchants: %v", err)
	}
	if !denied(context.Background(), own) {
		t.Error("a call without request context was allowed")
	}
}

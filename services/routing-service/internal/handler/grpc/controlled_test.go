package grpc_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"

	pb "payment-gateway/routing-service/proto"
)

func controlled(c *pb.Country) { c.FxRegime = "CONTROLLED" }

// A corridor with a controlled currency cannot be enabled without its approval.
func TestControlledCurrency_NeedsAnApprovedRoute(t *testing.T) {
	s, _, _ := corridorServerDB(t)
	ctx := context.Background()
	_, err := change(t, s, "ET", controlled)
	require.NoError(t, err)

	in := clone(keToEt)
	_, err = s.UpsertCorridor(ctx, in)
	require.Equal(t, codes.FailedPrecondition, code(err))
	assert.Contains(t, err.Error(), "Ethiopia")
	in.Enabled = false
	_, err = s.UpsertCorridor(ctx, in)
	require.NoError(t, err, "it can always be saved switched off")

	day := func(d int) string { return time.Now().UTC().AddDate(0, 0, d).Format(time.DateOnly) }
	in.Enabled, in.FxApprovalRef = true, " NBE/FXD/12 "
	for until, want := range map[string]codes.Code{day(-1): codes.FailedPrecondition, "30/06/2027": codes.InvalidArgument, day(0): codes.OK, "": codes.OK} {
		in.FxApprovedUntil = until
		c, err := s.UpsertCorridor(ctx, in)
		require.Equal(t, want, code(err), until)
		if err == nil {
			assert.Equal(t, "NBE/FXD/12", c.FxApprovalRef)
		}
	}
}

// LIVE payments stop when the approval ends or a country becomes controlled
// after the corridor was enabled; TEST money is not regulated.
func TestControlledCurrency_StopsLivePayments(t *testing.T) {
	s, _, db := corridorServerDB(t)
	ctx, merchant := context.Background(), uuid.NewString()
	for _, iso := range []string{"KE", "ET"} {
		_, err := change(t, s, iso, reviewed)
		require.NoError(t, err)
	}
	certify(t, db, "mpesa_ke", "KES", "mpesa", "COLLECT")
	certify(t, db, "telebirr_et", "ETB", "telebirr", "PAYOUT")
	c, err := s.UpsertCorridor(ctx, clone(keToEt))
	require.NoError(t, err)
	_, err = s.SetMerchantCorridor(ctx, &pb.SetMerchantCorridorRequest{MerchantId: merchant, CorridorId: c.Id, Enabled: true})
	require.NoError(t, err)
	pay := func(env string) codes.Code {
		_, err := s.ResolveCorridor(ctx, &pb.ResolveCorridorRequest{MerchantId: merchant, PayerCountry: "KE", SourceCurrency: "KES",
			SettlementCurrency: "ETB", Amount: 5000, PaymentId: uuid.NewString(), Environment: env, KycTier: 3})
		return code(err)
	}
	require.Equal(t, codes.OK, pay("LIVE"))
	_, err = change(t, s, "ET", controlled)
	require.NoError(t, err)
	assert.Equal(t, codes.FailedPrecondition, pay("LIVE"))
	assert.Equal(t, codes.OK, pay("TEST"))

	c.FxApprovalRef = "NBE/1"
	_, err = s.UpsertCorridor(ctx, c)
	require.NoError(t, err)
	assert.Equal(t, codes.OK, pay("LIVE"))
	require.NoError(t, db.Exec("UPDATE corridors SET fx_approved_until = '2020-01-01'").Error)
	assert.Equal(t, codes.FailedPrecondition, pay("LIVE"))
}

// The quote must carry the official rate of a country's own currency.
func TestOfficialRates_ComeWithTheCorridor(t *testing.T) {
	s, _, _ := corridorServerDB(t)
	ctx, merchant := context.Background(), uuid.NewString()
	c, err := s.UpsertCorridor(ctx, clone(keToEt))
	require.NoError(t, err)
	_, err = s.SetMerchantCorridor(ctx, &pb.SetMerchantCorridorRequest{MerchantId: merchant, CorridorId: c.Id, Enabled: true})
	require.NoError(t, err)
	official := func() []*pb.OfficialRateSource {
		res, err := s.ResolveCorridor(ctx, &pb.ResolveCorridorRequest{MerchantId: merchant, PayerCountry: "KE", SourceCurrency: "KES",
			SettlementCurrency: "ETB", Amount: 5000, PaymentId: uuid.NewString(), Environment: "TEST"})
		require.NoError(t, err)
		return res.OfficialRates
	}
	assert.Empty(t, official())
	_, err = change(t, s, "ET", func(c *pb.Country) { c.OfficialRateSource = " NBE " })
	require.NoError(t, err)
	got := official()
	require.Len(t, got, 1)
	assert.Equal(t, []string{"ETB", "nbe"}, []string{got[0].Currency, got[0].Source})
	_, err = change(t, s, "ET", func(c *pb.Country) { c.Currencies = []string{"USD", "ETB"} })
	require.NoError(t, err)
	assert.Empty(t, official(), "a foreign currency used in the country has no official rate of its own")
}

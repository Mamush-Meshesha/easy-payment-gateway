package grpc_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"

	"payment-gateway/routing-service/internal/engine"
	pb "payment-gateway/routing-service/proto"
)

func TestPayerOptions(t *testing.T) {
	s, _, db := corridorServerDB(t)
	ctx := context.Background()
	merchant := uuid.NewString()
	options := func(environment string) map[string]*pb.PayerOption {
		res, err := s.ListPayerOptions(ctx, &pb.ListPayerOptionsRequest{MerchantId: merchant, HomeCountry: "ET", Currency: "ETB", Environment: environment, KycTier: 3})
		require.NoError(t, err)
		out := map[string]*pb.PayerOption{}
		for _, o := range res.Options {
			out[o.Country] = o
		}
		return out
	}
	codesOf := func(o *pb.PayerOption) (out []string) {
		for _, m := range o.Methods {
			out = append(out, m.Code)
		}
		return
	}

	// At home: the country's schemes, and no corridor.
	list := options("TEST")
	require.Len(t, list, 1)
	assert.Empty(t, list["ET"].CorridorId)
	assert.Equal(t, "Ethiopia", list["ET"].CountryName)
	assert.Contains(t, codesOf(list["ET"]), "telebirr_et")

	enable := func(c *pb.Corridor) string {
		c, err := s.UpsertCorridor(ctx, c)
		require.NoError(t, err)
		_, err = s.SetMerchantCorridor(ctx, &pb.SetMerchantCorridorRequest{MerchantId: merchant, CorridorId: c.Id, Enabled: true})
		require.NoError(t, err)
		return c.Id
	}
	// No scheme of Kenya has this rail, so nobody could pay.
	enable(keToEt)
	require.Len(t, options("TEST"), 1)

	// The corridor's rail decides which schemes are offered.
	setRails(t, db, "mpesa_ke", "KES", nil, engine.SchemeRail{Rail: "mpesa", Capabilities: []string{engine.CapCollect}, Enabled: true})
	list = options("TEST")
	require.Len(t, list, 2)
	assert.Equal(t, []string{"mpesa_ke"}, codesOf(list["KE"]))
	assert.Equal(t, []string{"mpesa"}, list["KE"].Methods[0].Rails)
	assert.Equal(t, "KES", list["KE"].Currency)
	assert.NotEmpty(t, list["KE"].CorridorId)
	assert.NotContains(t, options("LIVE"), "KE", "no country is LIVE")

	// The sandbox plays every scheme.
	sandbox := clone(keToEt)
	sandbox.CollectProvider = "sandbox_ke"
	enable(sandbox)
	assert.Contains(t, codesOf(options("TEST")["KE"]), "airtel_money_ke")

	// What is switched off is not offered.
	off := proto.Clone(sandbox).(*pb.Corridor)
	off.Enabled = false
	enable(off)
	assert.Len(t, options("TEST"), 1)
}

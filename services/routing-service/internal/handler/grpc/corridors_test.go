package grpc_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"

	"payment-gateway/routing-service/internal/engine"
	routing_grpc "payment-gateway/routing-service/internal/handler/grpc"
	pb "payment-gateway/routing-service/proto"
)

func corridorServer(t *testing.T) (*routing_grpc.RoutingGrpcServer, *engine.CorridorStore) {
	t.Helper()
	s, st, _ := corridorServerDB(t)
	return s, st
}

func corridorServerDB(t *testing.T) (*routing_grpc.RoutingGrpcServer, *engine.CorridorStore, *gorm.DB) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+uuid.NewString()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, engine.MigrateCorridors(db))
	require.NoError(t, engine.MigrateCountries(db))
	require.NoError(t, engine.MigrateSchemes(db))
	st := engine.NewCorridorStore(db)
	return routing_grpc.NewRoutingGrpcServer(st), st, db
}

func clone(c *pb.Corridor) *pb.Corridor { return proto.Clone(c).(*pb.Corridor) }

func code(err error) codes.Code { return status.Code(err) }

var keToEt = &pb.Corridor{
	SrcCountry: "KE", DstCountry: "ET", SrcCurrency: "KES", DstCurrency: "ETB",
	CollectProvider: "mpesa", PayoutProvider: "telebirr", Enabled: true,
	MinAmount: 1000, MaxAmount: 100000, DailyLimit: 150000,
}

func TestCorridor_ResolveChecksEverythingAndFailsClosed(t *testing.T) {
	s, _ := corridorServer(t)
	ctx := context.Background()
	merchant := uuid.NewString()

	c, err := s.UpsertCorridor(ctx, keToEt)
	require.NoError(t, err)
	assert.Equal(t, engine.CorridorID("KE", "ET", "KES", "ETB").String(), c.Id, "ID is stable per key")

	resolve := func(payment string, amount int64) error {
		_, err := s.ResolveCorridor(ctx, &pb.ResolveCorridorRequest{
			MerchantId: merchant, PayerCountry: "KE", Environment: "TEST", SourceCurrency: "KES",
			SettlementCurrency: "ETB", Amount: amount, PaymentId: payment,
		})
		return err
	}

	assert.Equal(t, codes.PermissionDenied, code(resolve("p0", 5000)), "merchants start without corridors")

	_, err = s.SetMerchantCorridor(ctx, &pb.SetMerchantCorridorRequest{MerchantId: merchant, CorridorId: c.Id, Enabled: true})
	require.NoError(t, err)

	resp, err := s.ResolveCorridor(ctx, &pb.ResolveCorridorRequest{
		MerchantId: merchant, PayerCountry: "KE", Environment: "TEST", SourceCurrency: "KES",
		SettlementCurrency: "ETB", Amount: 80000, PaymentId: "p1",
	})
	require.NoError(t, err)
	assert.Equal(t, "mpesa", resp.Corridor.CollectProvider)
	assert.Equal(t, "telebirr", resp.Corridor.PayoutProvider)

	assert.NoError(t, resolve("p1", 80000), "retrying the same payment does not count twice")
	assert.Equal(t, codes.OutOfRange, code(resolve("p2", 500)), "below minimum")
	assert.Equal(t, codes.OutOfRange, code(resolve("p3", 100001)), "above maximum")
	assert.Equal(t, codes.OutOfRange, code(resolve("p4", 80000)), "80k + 80k > 150k daily limit")
	assert.NoError(t, resolve("p5", 70000), "80k + 70k fits exactly")

	_, err = s.ResolveCorridor(ctx, &pb.ResolveCorridorRequest{
		MerchantId: merchant, PayerCountry: "SN", Environment: "TEST", SourceCurrency: "XOF",
		SettlementCurrency: "ETB", Amount: 5000, PaymentId: "p6",
	})
	assert.Equal(t, codes.NotFound, code(err))

	off := clone(keToEt)
	off.Enabled = false
	_, err = s.UpsertCorridor(ctx, off)
	require.NoError(t, err)
	assert.Equal(t, codes.FailedPrecondition, code(resolve("p7", 5000)), "disabled corridor")
}

func TestCorridor_DailyLimitResetsNextDay(t *testing.T) {
	s, st := corridorServer(t)
	ctx := context.Background()
	merchant := uuid.NewString()
	day := time.Date(2026, 12, 9, 23, 0, 0, 0, time.UTC)
	st.SetClock(func() time.Time { return day })

	c, err := s.UpsertCorridor(ctx, keToEt)
	require.NoError(t, err)
	_, err = s.SetMerchantCorridor(ctx, &pb.SetMerchantCorridorRequest{MerchantId: merchant, CorridorId: c.Id, Enabled: true})
	require.NoError(t, err)

	req := func(p string) *pb.ResolveCorridorRequest {
		return &pb.ResolveCorridorRequest{MerchantId: merchant, PayerCountry: "KE", Environment: "TEST", SourceCurrency: "KES",
			SettlementCurrency: "ETB", Amount: 100000, PaymentId: p}
	}
	_, err = s.ResolveCorridor(ctx, req("a"))
	require.NoError(t, err)
	_, err = s.ResolveCorridor(ctx, req("b"))
	assert.Equal(t, codes.OutOfRange, code(err))

	day = day.Add(2 * time.Hour)
	_, err = s.ResolveCorridor(ctx, req("b"))
	assert.NoError(t, err)
}

func TestCorridor_UpsertValidatesAndListFiltersByMerchant(t *testing.T) {
	s, _ := corridorServer(t)
	ctx := context.Background()

	bad := clone(keToEt)
	bad.SrcCurrency = "KSH"
	_, err := s.UpsertCorridor(ctx, bad)
	assert.Equal(t, codes.InvalidArgument, code(err))

	bad = clone(keToEt)
	bad.MinAmount, bad.MaxAmount = 10, 5
	_, err = s.UpsertCorridor(ctx, bad)
	assert.Equal(t, codes.InvalidArgument, code(err))

	_, err = s.SetMerchantCorridor(ctx, &pb.SetMerchantCorridorRequest{MerchantId: uuid.NewString(), CorridorId: uuid.NewString(), Enabled: true})
	assert.Equal(t, codes.NotFound, code(err))

	a, err := s.UpsertCorridor(ctx, keToEt)
	require.NoError(t, err)
	snToEt := clone(keToEt)
	snToEt.SrcCountry, snToEt.SrcCurrency, snToEt.CollectProvider = "sn", "xof", "sandbox_sn"
	_, err = s.UpsertCorridor(ctx, snToEt)
	require.NoError(t, err)

	all, err := s.ListCorridors(ctx, &pb.ListCorridorsRequest{})
	require.NoError(t, err)
	assert.Len(t, all.Corridors, 2)

	merchant := uuid.NewString()
	_, err = s.SetMerchantCorridor(ctx, &pb.SetMerchantCorridorRequest{MerchantId: merchant, CorridorId: a.Id, Enabled: true})
	require.NoError(t, err)
	mine, err := s.ListCorridors(ctx, &pb.ListCorridorsRequest{MerchantId: merchant})
	require.NoError(t, err)
	require.Len(t, mine.Corridors, 1)
	assert.Equal(t, "KE", mine.Corridors[0].SrcCountry)
}

func TestCorridor_UnconfiguredStoreIsUnavailable(t *testing.T) {
	s := routing_grpc.NewRoutingGrpcServer(nil)
	_, err := s.ResolveCorridor(context.Background(), &pb.ResolveCorridorRequest{MerchantId: uuid.NewString()})
	assert.Equal(t, codes.Unavailable, code(err))
}

func TestCorridor_ListShowsTodaysUsage(t *testing.T) {
	s, st := corridorServer(t)
	ctx := context.Background()
	merchant := uuid.NewString()
	day := time.Date(2026, 12, 9, 23, 0, 0, 0, time.UTC)
	st.SetClock(func() time.Time { return day })

	c, err := s.UpsertCorridor(ctx, keToEt)
	require.NoError(t, err)
	_, err = s.SetMerchantCorridor(ctx, &pb.SetMerchantCorridorRequest{MerchantId: merchant, CorridorId: c.Id, Enabled: true})
	require.NoError(t, err)
	_, err = s.ResolveCorridor(ctx, &pb.ResolveCorridorRequest{MerchantId: merchant, PayerCountry: "KE", Environment: "TEST", SourceCurrency: "KES",
		SettlementCurrency: "ETB", Amount: 40000, PaymentId: "p1"})
	require.NoError(t, err)

	list, err := s.ListCorridors(ctx, &pb.ListCorridorsRequest{})
	require.NoError(t, err)
	require.Len(t, list.Corridors, 1)
	assert.Equal(t, int64(40000), list.Corridors[0].UsedToday)

	day = day.Add(2 * time.Hour) // next UTC day: nothing used yet
	list, err = s.ListCorridors(ctx, &pb.ListCorridorsRequest{})
	require.NoError(t, err)
	assert.Equal(t, int64(0), list.Corridors[0].UsedToday)
}

// A quote checks the daily limit without taking a part of it.
func TestCorridor_CheckOnlyReservesNothing(t *testing.T) {
	s, _, db := corridorServerDB(t)
	ctx := context.Background()
	merchant := uuid.NewString()
	for _, iso := range []string{"KE", "ET"} {
		_, err := change(t, s, iso, reviewed)
		require.NoError(t, err)
	}
	c, err := s.UpsertCorridor(ctx, clone(keToEt))
	require.NoError(t, err)
	_, err = s.SetMerchantCorridor(ctx, &pb.SetMerchantCorridorRequest{MerchantId: merchant, CorridorId: c.Id, Enabled: true})
	require.NoError(t, err)
	resolve := func(amount int64, checkOnly bool) error {
		_, err := s.ResolveCorridor(ctx, &pb.ResolveCorridorRequest{MerchantId: merchant, PaymentId: uuid.NewString(), PayerCountry: "KE",
			SourceCurrency: "KES", SettlementCurrency: "ETB", Amount: amount, Environment: "TEST", CheckOnly: checkOnly})
		return err
	}
	for range 3 {
		require.NoError(t, resolve(100000, true))
	}
	var n int64
	db.Model(&engine.CorridorUsage{}).Count(&n)
	assert.Zero(t, n)
	require.NoError(t, resolve(100000, false))
	assert.Equal(t, codes.OutOfRange, code(resolve(100000, true)), "above what is left today")
}

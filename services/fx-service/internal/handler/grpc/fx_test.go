package grpc_test

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"

	"payment-gateway/fx-service/internal/engine"
	fx_grpc "payment-gateway/fx-service/internal/handler/grpc"
	pb "payment-gateway/fx-service/proto"
)

var cfg = engine.Config{MaxRateAge: 24 * time.Hour, LockTTL: 15 * time.Minute}

func newEngine(t *testing.T) (*engine.FXEngine, *gorm.DB) {
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, engine.Migrate(db))
	e := engine.NewFXEngine(db, cfg)
	_, err = e.SetSpread(engine.Spread{CorridorID: corridor, SourceCurrency: "USD", TargetCurrency: "ETB", SpreadBps: 180})
	require.NoError(t, err)
	return e, db
}

const corridor = "ec07b206-b58b-53f1-9907-fe599aab132d" // USD→ETB at 1.8%

func code(err error) codes.Code { st, _ := status.FromError(err); return st.Code() }

func TestFxService_RatesComeFromTheStore(t *testing.T) {
	e, _ := newEngine(t)
	server := fx_grpc.NewFxGrpcServer(e)
	ctx := context.Background()

	// No rate configured: nothing is invented.
	_, err := server.GetExchangeRate(ctx, &pb.GetExchangeRateRequest{SourceCurrency: "USD", TargetCurrency: "ETB"})
	assert.Equal(t, codes.NotFound, code(err))

	_, err = server.SetExchangeRate(ctx, &pb.SetExchangeRateRequest{SourceCurrency: "USD", TargetCurrency: "ETB", Rate: "124.50", Source: "nbe-indicative"})
	require.NoError(t, err)

	resp, err := server.GetExchangeRate(ctx, &pb.GetExchangeRateRequest{SourceCurrency: "usd", TargetCurrency: "ETB"})
	require.NoError(t, err)
	assert.Equal(t, "124.5", resp.RateDecimal) // the base rate
	assert.Equal(t, "nbe-indicative", resp.Provider)

	inv, err := server.GetExchangeRate(ctx, &pb.GetExchangeRateRequest{SourceCurrency: "ETB", TargetCurrency: "USD"})
	require.NoError(t, err)
	assert.InDelta(t, 1/124.50, inv.Rate, 1e-9)

	same, err := server.GetExchangeRate(ctx, &pb.GetExchangeRateRequest{SourceCurrency: "ETB", TargetCurrency: "ETB"})
	require.NoError(t, err)
	assert.Equal(t, "1", same.RateDecimal)

	_, err = server.GetExchangeRate(ctx, &pb.GetExchangeRateRequest{TargetCurrency: "ETB"})
	assert.Equal(t, codes.InvalidArgument, code(err))
}

func TestFxService_RejectsBadRates(t *testing.T) {
	e, _ := newEngine(t)
	server := fx_grpc.NewFxGrpcServer(e)
	for _, r := range []string{"", "0", "-1", "abc", "1/3", "1e2"} {
		_, err := server.SetExchangeRate(context.Background(), &pb.SetExchangeRateRequest{SourceCurrency: "USD", TargetCurrency: "ETB", Rate: r, Source: "x"})
		assert.Equal(t, codes.InvalidArgument, code(err), "rate %q", r)
	}
	_, err := server.SetExchangeRate(context.Background(), &pb.SetExchangeRateRequest{SourceCurrency: "USD", TargetCurrency: "ZZZ", Rate: "1", Source: "x"})
	assert.Equal(t, codes.NotFound, code(err))
}

func TestFxService_StaleRateRefused(t *testing.T) {
	e, _ := newEngine(t)
	server := fx_grpc.NewFxGrpcServer(e)
	now := time.Now()
	e.SetClock(func() time.Time { return now })
	_, err := e.SetRate("USD", "ETB", "124.50", "manual", "admin-1")
	require.NoError(t, err)

	e.SetClock(func() time.Time { return now.Add(25 * time.Hour) })
	_, err = server.GetExchangeRate(context.Background(), &pb.GetExchangeRateRequest{SourceCurrency: "USD", TargetCurrency: "ETB"})
	assert.Equal(t, codes.FailedPrecondition, code(err))
	_, err = server.LockExchangeRate(context.Background(), &pb.LockExchangeRateRequest{CorridorId: corridor, Environment: "TEST", SourceCurrency: "USD", TargetCurrency: "ETB", Amount: 1000})
	assert.Equal(t, codes.FailedPrecondition, code(err))
}

func TestFxService_LockIsPersistedAndExact(t *testing.T) {
	e, db := newEngine(t)
	server := fx_grpc.NewFxGrpcServer(e)
	_, err := e.SetRate("USD", "ETB", "124.50", "manual", "admin-1")
	require.NoError(t, err)

	lockResp, err := server.LockExchangeRate(context.Background(), &pb.LockExchangeRateRequest{CorridorId: corridor, Environment: "TEST", SourceCurrency: "USD", TargetCurrency: "ETB", Amount: 1000})
	require.NoError(t, err)
	assert.True(t, strings.HasPrefix(lockResp.LockId, "fxlock_"))
	assert.Equal(t, int64(122259), lockResp.ConvertedAmount) // $10.00 → 1222.59 ETB
	assert.WithinDuration(t, time.Now().Add(15*time.Minute), time.Unix(lockResp.ExpiresAt, 0), 10*time.Second)

	// A new engine on the same database (a restart) still honours the lock,
	// even after the rate changes.
	_, err = e.SetRate("USD", "ETB", "130", "manual", "admin-1")
	require.NoError(t, err)
	restarted := engine.NewFXEngine(db, cfg)
	lock, err := restarted.VerifyLock(lockResp.LockId, "USD", "ETB")
	require.NoError(t, err)
	assert.Equal(t, "122.259", lock.EffectiveRate)
	assert.Equal(t, int64(122259), lock.ConvertedMinor)

	_, err = restarted.VerifyLock(lockResp.LockId, "EUR", "ETB")
	assert.ErrorIs(t, err, engine.ErrRateLockMismatch)

	restarted.SetClock(func() time.Time { return time.Now().Add(16 * time.Minute) })
	_, err = restarted.VerifyLock(lockResp.LockId, "USD", "ETB")
	assert.ErrorIs(t, err, engine.ErrRateLockNotFound)
}

func TestConvert_UsesCurrencyDecimals(t *testing.T) {
	r, _ := engine.ParseRate("655.957")
	got, err := engine.Convert(100, "EUR", "XOF", r) // €1.00 → 655 XOF (0 decimals, rounded down)
	require.NoError(t, err)
	assert.Equal(t, int64(655), got)

	r, _ = engine.ParseRate("0.0016")
	got, err = engine.Convert(100000, "XOF", "EUR", r) // 100000 XOF → €160.00
	require.NoError(t, err)
	assert.Equal(t, int64(16000), got)
}

func TestConfigFromEnv(t *testing.T) {
	env := func(m map[string]string) func(string) string { return func(k string) string { return m[k] } }

	c, err := engine.ConfigFromEnv(env(nil))
	require.NoError(t, err)
	assert.Equal(t, engine.Config{MaxRateAge: 72 * time.Hour, LockTTL: 15 * time.Minute, MinSources: 2, BandBps: 200, Pivot: "USD"}, c)
	for _, bad := range []map[string]string{{"FX_PIVOT": "ZZZ"}, {"FX_MAX_RATE_AGE": "nope"}, {"FX_LOCK_TTL": "-1m"}, {"FX_MIN_SOURCES": "0"}, {"FX_MIN_SOURCES": "x"}, {"FX_OUTLIER_BAND_BPS": "10000"}} {
		_, err = engine.ConfigFromEnv(env(bad))
		assert.Error(t, err, "%v", bad)
	}
}

// A lock funds exactly one payment.
func TestFxService_ConsumeLockOnce(t *testing.T) {
	e, _ := newEngine(t)
	server := fx_grpc.NewFxGrpcServer(e)
	ctx := context.Background()
	_, err := e.SetRate("USD", "ETB", "124.50", "manual", "admin-1")
	require.NoError(t, err)
	lock, err := server.LockExchangeRate(ctx, &pb.LockExchangeRateRequest{CorridorId: corridor, Environment: "TEST", SourceCurrency: "USD", TargetCurrency: "ETB", Amount: 1000})
	require.NoError(t, err)
	assert.Equal(t, int64(124500-122259), lock.SpreadCost) // margin at 1.8%

	consume := func(ref string, amount int64) (*pb.ConsumeExchangeRateLockResponse, error) {
		return server.ConsumeExchangeRateLock(ctx, &pb.ConsumeExchangeRateLockRequest{
			LockId: lock.LockId, CorridorId: corridor, SourceCurrency: "USD", TargetCurrency: "ETB", Amount: amount, Reference: ref})
	}

	_, err = consume("pay-1", 999)
	assert.Equal(t, codes.InvalidArgument, code(err), "amount must match the quote")

	got, err := consume("pay-1", 1000)
	require.NoError(t, err)
	assert.Equal(t, int64(122259), got.ConvertedAmount)

	again, err := consume("pay-1", 1000) // retry by the same payment
	require.NoError(t, err)
	assert.Equal(t, got.ConvertedAmount, again.ConvertedAmount)

	_, err = consume("pay-2", 1000)
	assert.Equal(t, codes.AlreadyExists, code(err), "a second payment cannot use the lock")

	// Once bound, the rate holds for that payment after the lock expires.
	e.SetClock(func() time.Time { return time.Now().Add(time.Hour) })
	_, err = consume("pay-1", 1000)
	assert.NoError(t, err)
}

func TestFxService_ExpiredLockCannotBeConsumed(t *testing.T) {
	e, _ := newEngine(t)
	_, err := e.SetRate("USD", "ETB", "124.50", "manual", "admin-1")
	require.NoError(t, err)
	lock, err := e.LockRate(context.Background(), engine.LockRequest{CorridorID: corridor, Environment: "TEST", Source: "USD", Target: "ETB", Amount: 1000})
	require.NoError(t, err)
	e.SetClock(func() time.Time { return time.Now().Add(16 * time.Minute) })
	_, err = e.ConsumeLock(lock.LockID, corridor, "USD", "ETB", 1000, "pay-1")
	assert.ErrorIs(t, err, engine.ErrRateLockNotFound)
}

func TestFxService_ConcurrentConsumeOnlyOneWins(t *testing.T) {
	e, _ := newEngine(t)
	_, err := e.SetRate("USD", "ETB", "124.50", "manual", "admin-1")
	require.NoError(t, err)
	lock, err := e.LockRate(context.Background(), engine.LockRequest{CorridorID: corridor, Environment: "TEST", Source: "USD", Target: "ETB", Amount: 1000})
	require.NoError(t, err)

	results := make(chan error, 10)
	for i := 0; i < 10; i++ {
		go func(i int) {
			_, err := e.ConsumeLock(lock.LockID, corridor, "USD", "ETB", 1000, fmt.Sprintf("pay-%d", i))
			results <- err
		}(i)
	}
	wins := 0
	for i := 0; i < 10; i++ {
		if err := <-results; err == nil {
			wins++
		}
	}
	assert.Equal(t, 1, wins)
}

func TestFxService_ListsRatesWithSpreadAndAge(t *testing.T) {
	e, _ := newEngine(t)
	now := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	e.SetClock(func() time.Time { return now })
	_, err := e.SetRate("USD", "ETB", "100", "manual", "admin-1")
	require.NoError(t, err)
	now = now.Add(25 * time.Hour)
	_, err = e.SetRate("KES", "ETB", "0.9", "feed", "")
	require.NoError(t, err)

	out, err := fx_grpc.NewFxGrpcServer(e).ListExchangeRates(context.Background(), &pb.ListExchangeRatesRequest{})
	require.NoError(t, err)
	require.Len(t, out.Spreads, 1)
	require.Equal(t, int64(180), out.Spreads[0].SpreadBps)
	require.Equal(t, int64(24*60*60), out.MaxRateAgeSeconds)
	require.Len(t, out.Rates, 2)

	kes, usd := out.Rates[0], out.Rates[1] // ordered by pair
	require.Equal(t, "KES", kes.SourceCurrency)
	require.False(t, kes.Stale)
	require.Empty(t, kes.UpdatedBy)
	require.Equal(t, "USD", usd.SourceCurrency)
	require.Equal(t, "100", usd.Rate)
	require.True(t, usd.Stale, "set 25h ago with a 24h maximum age")
	require.Equal(t, "admin-1", usd.UpdatedBy)
}

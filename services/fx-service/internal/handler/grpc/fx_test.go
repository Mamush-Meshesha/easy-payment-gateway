package grpc_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	fx_grpc "payment-gateway/fx-service/internal/handler/grpc"
	pb "payment-gateway/fx-service/proto"
	grpcauth "payment-gateway/go-grpc-auth"
	pbAuth "payment-gateway/go-grpc-auth/proto"
)

func TestFxService_ExchangeRatesAndLocks(t *testing.T) {
	server := fx_grpc.NewFxGrpcServer()
	ctx := grpcauth.InjectRequestContext(context.Background(), &pbAuth.RequestContext{
		CallerService: "payment-service",
	})

	t.Run("GetExchangeRate for USD to ETB incorporates floating rate with spread", func(t *testing.T) {
		resp, err := server.GetExchangeRate(ctx, &pb.GetExchangeRateRequest{
			SourceCurrency: "USD",
			TargetCurrency: "ETB",
		})
		require.NoError(t, err)
		assert.Greater(t, resp.Rate, 100.0) // Floating rate is ~122.25 with 1.8% spread
		assert.Equal(t, "nbe-interbank-fx", resp.Provider)
		assert.WithinDuration(t, time.Now(), time.Unix(resp.Timestamp, 0), 5*time.Second)
	})

	t.Run("GetExchangeRate for inverted pair ETB to USD calculates reciprocal", func(t *testing.T) {
		resp, err := server.GetExchangeRate(ctx, &pb.GetExchangeRateRequest{
			SourceCurrency: "ETB",
			TargetCurrency: "USD",
		})
		require.NoError(t, err)
		assert.Less(t, resp.Rate, 0.01) // reciprocal of ~124.5 is ~0.008
		assert.Greater(t, resp.Rate, 0.005)
	})

	t.Run("GetExchangeRate for identical currency returns 1.0", func(t *testing.T) {
		resp, err := server.GetExchangeRate(ctx, &pb.GetExchangeRateRequest{
			SourceCurrency: "ETB",
			TargetCurrency: "ETB",
		})
		require.NoError(t, err)
		assert.Equal(t, 1.0, resp.Rate)
	})

	t.Run("LockExchangeRate guarantees rate with 15-minute TTL", func(t *testing.T) {
		lockResp, err := server.LockExchangeRate(ctx, &pb.LockExchangeRateRequest{
			SourceCurrency: "USD",
			TargetCurrency: "ETB",
			Amount:         1000, // $10.00
		})
		require.NoError(t, err)
		assert.True(t, strings.HasPrefix(lockResp.LockId, "fxlock_"))
		assert.Greater(t, lockResp.Rate, 100.0)

		// Verify expiration is ~15 minutes into the future
		expectedExpiry := time.Now().Add(15 * time.Minute)
		actualExpiry := time.Unix(lockResp.ExpiresAt, 0)
		assert.WithinDuration(t, expectedExpiry, actualExpiry, 10*time.Second)

		// Verify lock in engine
		quote, err := server.GetEngine().VerifyLock(lockResp.LockId, "USD", "ETB")
		require.NoError(t, err)
		assert.Equal(t, lockResp.LockId, quote.LockID)
		assert.Equal(t, int64(1000), quote.AmountMinor)
		assert.Greater(t, quote.ConvertedMinor, int64(100000)) // > 1000 ETB
	})

	t.Run("Missing currencies returns InvalidArgument", func(t *testing.T) {
		_, err := server.GetExchangeRate(ctx, &pb.GetExchangeRateRequest{
			SourceCurrency: "",
			TargetCurrency: "ETB",
		})
		require.Error(t, err)
		st, ok := status.FromError(err)
		require.True(t, ok)
		assert.Equal(t, codes.InvalidArgument, st.Code())
	})
}

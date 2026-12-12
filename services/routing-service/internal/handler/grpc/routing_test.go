package grpc_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	grpcauth "payment-gateway/go-grpc-auth"
	pbAuth "payment-gateway/go-grpc-auth/proto"
	routing_grpc "payment-gateway/routing-service/internal/handler/grpc"
	pb "payment-gateway/routing-service/proto"
)

func TestRoutingService_DetermineRoute(t *testing.T) {
	server := routing_grpc.NewRoutingGrpcServer(nil)
	ctx := grpcauth.InjectRequestContext(context.Background(), &pbAuth.RequestContext{
		CallerService: "payment-service",
	})

	t.Run("Domestic EthSwitch Card Routes to CBE Birr", func(t *testing.T) {
		resp, err := server.DetermineRoute(ctx, &pb.DetermineRouteRequest{
			Bin:        "604901",
			Currency:   "ETB",
			Amount:     10000,
			MerchantId: "merch_123",
		})
		require.NoError(t, err)
		assert.Equal(t, "cbebirr", resp.ProviderId)
		assert.Equal(t, "domestic_interbank_switch", resp.RouteReason)
		assert.Equal(t, int32(40), resp.EstimatedFee)
	})

	t.Run("Cross-border USD Card Routes to Stripe", func(t *testing.T) {
		resp, err := server.DetermineRoute(ctx, &pb.DetermineRouteRequest{
			Bin:        "424242",
			Currency:   "USD",
			Amount:     5000,
			MerchantId: "merch_123",
		})
		require.NoError(t, err)
		assert.Equal(t, "stripe", resp.ProviderId)
		assert.Equal(t, "cross_border_card_optimized", resp.RouteReason)
		assert.Equal(t, int32(250), resp.EstimatedFee)
	})

	t.Run("Merchant Custom Override Takes Precedence", func(t *testing.T) {
		server.GetEngine().SetMerchantOverride("merch_custom", "awashpay")

		resp, err := server.DetermineRoute(ctx, &pb.DetermineRouteRequest{
			Bin:        "424242",
			Currency:   "ETB",
			Amount:     5000,
			MerchantId: "merch_custom",
		})
		require.NoError(t, err)
		assert.Equal(t, "awashpay", resp.ProviderId)
		assert.Equal(t, "merchant_rule_override", resp.RouteReason)
	})

	t.Run("Automated Failover on Provider Outage", func(t *testing.T) {
		// Normal EthSwitch route goes to cbebirr
		respNormal, err := server.DetermineRoute(ctx, &pb.DetermineRouteRequest{
			Bin:        "604901",
			Currency:   "ETB",
			Amount:     3000,
			MerchantId: "merch_failover_test",
		})
		require.NoError(t, err)
		assert.Equal(t, "cbebirr", respNormal.ProviderId)

		// Report outage on cbebirr
		server.GetEngine().ReportProviderOutage("cbebirr", true)

		// Subsequent request should fail over to telebirr
		respFailover, err := server.DetermineRoute(ctx, &pb.DetermineRouteRequest{
			Bin:        "604901",
			Currency:   "ETB",
			Amount:     3000,
			MerchantId: "merch_failover_test",
		})
		require.NoError(t, err)
		assert.Equal(t, "telebirr", respFailover.ProviderId)
		assert.Equal(t, "failover_due_to_primary_outage", respFailover.RouteReason)

		// Restore cbebirr
		server.GetEngine().ReportProviderOutage("cbebirr", false)
		respRestored, err := server.DetermineRoute(ctx, &pb.DetermineRouteRequest{
			Bin:        "604901",
			Currency:   "ETB",
			Amount:     3000,
			MerchantId: "merch_failover_test",
		})
		require.NoError(t, err)
		assert.Equal(t, "cbebirr", respRestored.ProviderId)
	})

	t.Run("Missing BIN returns InvalidArgument", func(t *testing.T) {
		_, err := server.DetermineRoute(ctx, &pb.DetermineRouteRequest{
			Bin:      "",
			Currency: "ETB",
		})
		require.Error(t, err)
		st, ok := status.FromError(err)
		require.True(t, ok)
		assert.Equal(t, codes.InvalidArgument, st.Code())
	})
}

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
	vault_grpc "payment-gateway/vault-service/internal/handler/grpc"
	pb "payment-gateway/vault-service/proto"
)

func TestVaultService_TokenizeAndDetokenize(t *testing.T) {
	server := vault_grpc.NewVaultGrpcServer()

	// Valid Visa Test Card (passes Luhn)
	validPan := "4242424242424242"

	t.Run("TokenizeCard with valid Luhn succeeds", func(t *testing.T) {
		ctx := grpcauth.InjectRequestContext(context.Background(), &pbAuth.RequestContext{
			CallerService: "payment-service",
		})

		resp, err := server.TokenizeCard(ctx, &pb.TokenizeCardRequest{
			Pan:      validPan,
			ExpMonth: "12",
			ExpYear:  "2028",
			Cvv:      "123",
		})

		require.NoError(t, err)
		assert.NotEmpty(t, resp.Token)
		assert.Equal(t, "4242", resp.Last4)
		assert.Equal(t, "visa", resp.Brand)
	})

	t.Run("TokenizeCard with invalid Luhn fails", func(t *testing.T) {
		ctx := grpcauth.InjectRequestContext(context.Background(), &pbAuth.RequestContext{
			CallerService: "payment-service",
		})

		// 4242424242424241 fails Luhn
		_, err := server.TokenizeCard(ctx, &pb.TokenizeCardRequest{
			Pan:      "4242424242424241",
			ExpMonth: "12",
			ExpYear:  "2028",
			Cvv:      "123",
		})

		require.Error(t, err)
		st, ok := status.FromError(err)
		require.True(t, ok)
		assert.Equal(t, codes.InvalidArgument, st.Code())
		assert.Contains(t, st.Message(), "Luhn check failed")
	})

	t.Run("DetokenizeCard restricted to provider-service", func(t *testing.T) {
		// First generate a token
		tokCtx := grpcauth.InjectRequestContext(context.Background(), &pbAuth.RequestContext{
			CallerService: "payment-service",
		})
		tokResp, err := server.TokenizeCard(tokCtx, &pb.TokenizeCardRequest{
			Pan:      validPan,
			ExpMonth: "10",
			ExpYear:  "2027",
			Cvv:      "999",
		})
		require.NoError(t, err)

		// 1. Unauthorized service (e.g., payment-service or merchant-service) should be rejected
		unauthCtx := grpcauth.InjectRequestContext(context.Background(), &pbAuth.RequestContext{
			CallerService: "payment-service",
		})
		_, err = server.DetokenizeCard(unauthCtx, &pb.DetokenizeCardRequest{
			Token: tokResp.Token,
		})
		require.Error(t, err)
		st, ok := status.FromError(err)
		require.True(t, ok)
		assert.Equal(t, codes.PermissionDenied, st.Code())

		// 2. Authorized service (provider-service) should succeed
		provCtx := grpcauth.InjectRequestContext(context.Background(), &pbAuth.RequestContext{
			CallerService: "provider-service",
		})
		detokResp, err := server.DetokenizeCard(provCtx, &pb.DetokenizeCardRequest{
			Token: tokResp.Token,
		})
		require.NoError(t, err)
		assert.Equal(t, validPan, detokResp.Pan)
		assert.Equal(t, "10", detokResp.ExpMonth)
		assert.Equal(t, "2027", detokResp.ExpYear)
		assert.Equal(t, "999", detokResp.Cvv)
	})

	t.Run("PAN Masking works safely", func(t *testing.T) {
		masked := vault_grpc.MaskPAN(validPan)
		assert.Equal(t, "************4242", masked)
	})
}

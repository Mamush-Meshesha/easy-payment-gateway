package grpcauth

import (
	"context"
	"testing"

	"google.golang.org/grpc/metadata"

	pb "payment-gateway/go-grpc-auth/proto"
)

func TestOutgoingRequestContext_RoundTripAndTenantCheck(t *testing.T) {
	out, err := WithOutgoingRequestContext(context.Background(), &pb.RequestContext{MerchantId: "m-1", AuthType: "USER", Environment: "TEST"})
	if err != nil {
		t.Fatal(err)
	}
	md, _ := metadata.FromOutgoingContext(out)
	in := metadata.NewIncomingContext(context.Background(), md)
	got, err := ExtractRequestContext(in)
	if err != nil || got == nil || got.MerchantId != "m-1" || got.Environment != "TEST" {
		t.Fatalf("got %+v, %v", got, err)
	}
	ctx := InjectRequestContext(context.Background(), got)
	if err := RequireMerchant(ctx, "m-1"); err != nil {
		t.Fatalf("own merchant refused: %v", err)
	}
	if RequireMerchant(ctx, "m-2") == nil {
		t.Fatal("another merchant was allowed")
	}
}

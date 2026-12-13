package grpcserver

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	grpcauth "payment-gateway/go-grpc-auth"
	authpb "payment-gateway/go-grpc-auth/proto"
	"payment-gateway/webhook-service/internal/domain"
	pb "payment-gateway/webhook-service/proto"
)

// deliveryRepo records how the server queried it; other methods are unused.
type deliveryRepo struct {
	domain.WebhookRepository
	env   string
	limit int
}

func (r *deliveryRepo) GetDeliveriesByMerchantID(_ context.Context, _ uuid.UUID, env string, limit, _ int) ([]domain.Delivery, error) {
	r.env, r.limit = env, limit
	return nil, nil
}

func (r *deliveryRepo) CountDeliveriesByMerchantID(context.Context, uuid.UUID, string) (int64, error) {
	return 0, nil
}

func ctxFor(merchantID uuid.UUID, env string) context.Context {
	return grpcauth.InjectRequestContext(context.Background(), &authpb.RequestContext{
		AuthType: "USER", MerchantId: merchantID.String(), Roles: []string{"MERCHANT_DEV"}, Environment: env,
	})
}

func TestGetWebhookDeliveries_ScopedToCallerAndEnvironment(t *testing.T) {
	m := uuid.New()
	repo := &deliveryRepo{}
	srv := NewWebhookReadServer(repo)

	if _, err := srv.GetWebhookDeliveries(ctxFor(m, "TEST"), &pb.GetWebhookDeliveriesRequest{MerchantId: m.String(), Limit: 1000}); err != nil {
		t.Fatal(err)
	}
	if repo.env != "TEST" || repo.limit != maxPageSize {
		t.Fatalf("want TEST and limit %d, got %q and %d", maxPageSize, repo.env, repo.limit)
	}

	_, err := srv.GetWebhookDeliveries(ctxFor(m, "TEST"), &pb.GetWebhookDeliveriesRequest{MerchantId: uuid.NewString()})
	if status.Code(err) != codes.PermissionDenied {
		t.Errorf("another merchant: want PermissionDenied, got %v", err)
	}
	_, err = srv.GetWebhookDeliveries(ctxFor(m, ""), &pb.GetWebhookDeliveriesRequest{MerchantId: m.String()})
	if status.Code(err) != codes.InvalidArgument {
		t.Errorf("no environment: want InvalidArgument, got %v", err)
	}
}

package grpcserver

import (
	"context"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	grpcauth "payment-gateway/go-grpc-auth"
	"payment-gateway/webhook-service/internal/domain"
	pb "payment-gateway/webhook-service/proto"
)

type WebhookReadServer struct {
	pb.UnimplementedWebhookReadServiceServer
	repo domain.WebhookRepository
}

func NewWebhookReadServer(repo domain.WebhookRepository) *WebhookReadServer {
	return &WebhookReadServer{repo: repo}
}

const (
	defaultPageSize = 50
	maxPageSize     = 100
)

// scope checks the caller may see this merchant and returns the environment
// from the verified request context. Fails closed: no environment, no data.
func scope(ctx context.Context, merchantIDStr string) (uuid.UUID, string, error) {
	if err := grpcauth.RequireMerchant(ctx, merchantIDStr); err != nil {
		return uuid.Nil, "", status.Error(codes.PermissionDenied, "unauthorized access to merchant data")
	}
	merchantID, err := uuid.Parse(merchantIDStr)
	if err != nil {
		return uuid.Nil, "", status.Error(codes.InvalidArgument, "invalid merchant id")
	}
	reqCtx, _ := grpcauth.GetRequestContext(ctx)
	if reqCtx == nil || (reqCtx.Environment != "TEST" && reqCtx.Environment != "LIVE") {
		return uuid.Nil, "", status.Error(codes.InvalidArgument, "environment must be TEST or LIVE")
	}
	return merchantID, reqCtx.Environment, nil
}

func (s *WebhookReadServer) GetWebhookDeliveries(ctx context.Context, req *pb.GetWebhookDeliveriesRequest) (*pb.GetWebhookDeliveriesResponse, error) {
	merchantID, env, err := scope(ctx, req.MerchantId)
	if err != nil {
		return nil, err
	}

	limit := int(req.Limit)
	if limit <= 0 {
		limit = defaultPageSize
	}
	if limit > maxPageSize {
		limit = maxPageSize
	}
	offset := int(req.Offset)
	if offset < 0 {
		offset = 0
	}

	deliveries, err := s.repo.GetDeliveriesByMerchantID(ctx, merchantID, env, limit, offset)
	if err != nil {
		return nil, status.Error(codes.Internal, "failed to list deliveries")
	}

	total, err := s.repo.CountDeliveriesByMerchantID(ctx, merchantID, env)
	if err != nil {
		return nil, status.Error(codes.Internal, "failed to count deliveries")
	}

	var pbDeliveries []*pb.WebhookDelivery
	for _, d := range deliveries {
		var nextRetryAt string
		if !d.NextRetryAt.IsZero() {
			nextRetryAt = d.NextRetryAt.Format(time.RFC3339)
		}

		var lastErr string
		if d.LastError != nil {
			lastErr = *d.LastError
		}

		pbDeliveries = append(pbDeliveries, &pb.WebhookDelivery{
			Id:                 d.ID.String(),
			MerchantId:         d.MerchantID.String(),
			EventId:            d.ID.String(),
			EventType:          d.EventType,
			Status:             string(d.Status),
			AttemptCount:       int32(d.AttemptCount),
			ResponseStatusCode: 0, // In domain model, we need to extract from attempts if needed, for now 0
			ResponseBody:       "",
			CreatedAt:          d.CreatedAt.Format(time.RFC3339),
			NextRetryAt:        nextRetryAt,
			LastError:          lastErr,
			Payload:            d.Payload,
		})
	}

	return &pb.GetWebhookDeliveriesResponse{
		Deliveries: pbDeliveries,
		Total:      int32(total),
	}, nil
}

func (s *WebhookReadServer) ReplayWebhookDelivery(ctx context.Context, req *pb.ReplayWebhookDeliveryRequest) (*pb.ReplayWebhookDeliveryResponse, error) {
	merchantID, env, err := scope(ctx, req.MerchantId)
	if err != nil {
		return nil, err
	}

	deliveryID, err := uuid.Parse(req.DeliveryId)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, "invalid delivery id")
	}

	if err := s.repo.ReplayDelivery(ctx, deliveryID, merchantID, env); err != nil {
		return nil, status.Error(codes.NotFound, "delivery not found")
	}

	return &pb.ReplayWebhookDeliveryResponse{
		Success: true,
		Message: "Webhook delivery queued for replay",
	}, nil
}

package grpcclient

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"payment-gateway/dispute-service/internal/domain"
	grpcauth "payment-gateway/go-grpc-auth"
	pbPayment "payment-gateway/payment-service/proto"
	pbRouting "payment-gateway/routing-service/proto"
)

const lookupTimeout = 10 * time.Second

func dial(target string) (*grpc.ClientConn, error) {
	creds, err := grpcauth.LoadTLSCredentials(caCert, clientCert, clientKey)
	if err != nil {
		return nil, fmt.Errorf("failed to load client credentials: %w", err)
	}
	return grpc.NewClient(target, grpc.WithTransportCredentials(creds))
}

type PaymentClient struct {
	client pbPayment.PaymentDisputeServiceClient
}

func NewPaymentClient(target string) (*PaymentClient, error) {
	conn, err := dial(target)
	if err != nil {
		return nil, err
	}
	return &PaymentClient{client: pbPayment.NewPaymentDisputeServiceClient(conn)}, nil
}

func (c *PaymentClient) DisputeTerms(paymentID uuid.UUID, amount int64) (*domain.Terms, error) {
	ctx, cancel := context.WithTimeout(context.Background(), lookupTimeout)
	defer cancel()
	res, err := c.client.GetDisputeTerms(ctx, &pbPayment.GetDisputeTermsRequest{PaymentId: paymentID.String(), Amount: amount})
	switch status.Code(err) {
	case codes.OK:
	case codes.NotFound, codes.FailedPrecondition, codes.InvalidArgument:
		return nil, fmt.Errorf("%w: %s", domain.ErrNotDisputable, status.Convert(err).Message())
	default:
		return nil, fmt.Errorf("payment-service GetDisputeTerms: %w", err)
	}
	merchantID, err := uuid.Parse(res.MerchantId)
	if err != nil {
		return nil, fmt.Errorf("payment-service GetDisputeTerms: merchant id: %w", err)
	}
	return &domain.Terms{
		MerchantID: merchantID, Environment: res.Environment, Currency: res.Currency, Method: res.Method,
		ProviderID: res.ProviderId, PayerCountry: res.PayerCountry,
		HoldAmount: res.HoldAmount, HoldCurrency: res.HoldCurrency, FxRate: res.FxRate, Covered: res.Covered,
	}, nil
}

type SchemeClient struct {
	client pbRouting.RoutingServiceClient
}

func NewSchemeClient(target string) (*SchemeClient, error) {
	conn, err := dial(target)
	if err != nil {
		return nil, err
	}
	return &SchemeClient{client: pbRouting.NewRoutingServiceClient(conn)}, nil
}

func (c *SchemeClient) DisputeRules(t *domain.Terms) (string, int, error) {
	ctx, cancel := context.WithTimeout(context.Background(), lookupTimeout)
	defer cancel()
	res, err := c.client.GetDisputeRules(ctx, &pbRouting.GetDisputeRulesRequest{
		Method: t.Method, ProviderId: t.ProviderID, Country: t.PayerCountry, Currency: t.Currency,
	})
	if status.Code(err) == codes.NotFound {
		return "", 0, domain.ErrNoSchemeRules
	}
	if err != nil {
		return "", 0, fmt.Errorf("routing-service GetDisputeRules: %w", err)
	}
	return res.Scheme, int(res.ResponseDays), nil
}

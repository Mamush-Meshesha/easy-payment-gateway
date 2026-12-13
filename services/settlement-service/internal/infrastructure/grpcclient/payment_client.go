package grpcclient

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	grpcauth "payment-gateway/go-grpc-auth"
	pbPayment "payment-gateway/payment-service/proto"
	"payment-gateway/settlement-service/internal/domain"
)

const paymentCallTimeout = 10 * time.Second

type PaymentClient struct {
	client pbPayment.PaymentSettlementServiceClient
}

func NewPaymentClient(target string) (domain.PaymentClient, error) {
	creds, err := grpcauth.LoadTLSCredentials(os.Getenv("MTLS_CA_CERT"), os.Getenv("MTLS_SERVER_CERT"), os.Getenv("MTLS_SERVER_KEY"))
	if err != nil {
		return nil, fmt.Errorf("failed to load client credentials: %w", err)
	}
	conn, err := grpc.NewClient(target, grpc.WithTransportCredentials(creds))
	if err != nil {
		return nil, err
	}
	return &PaymentClient{client: pbPayment.NewPaymentSettlementServiceClient(conn)}, nil
}

func (c *PaymentClient) ListPayoutsDue(ctx context.Context, environment string, after uuid.UUID, limit int) ([]domain.PayoutDue, error) {
	ctx, cancel := context.WithTimeout(ctx, paymentCallTimeout)
	defer cancel()
	res, err := c.client.ListPayoutsDue(ctx, &pbPayment.ListPayoutsDueRequest{
		Environment: environment, AfterPaymentId: after.String(), Limit: int32(limit),
	})
	if err != nil {
		return nil, fmt.Errorf("payment-service ListPayoutsDue: %w", err)
	}
	due := make([]domain.PayoutDue, 0, len(res.Payouts))
	for _, p := range res.Payouts {
		paymentID, err := uuid.Parse(p.PaymentId)
		if err != nil {
			return nil, fmt.Errorf("payment-service ListPayoutsDue: payment id: %w", err)
		}
		merchantID, err := uuid.Parse(p.MerchantId)
		if err != nil {
			return nil, fmt.Errorf("payment-service ListPayoutsDue: merchant id: %w", err)
		}
		d := domain.PayoutDue{PaymentID: paymentID, MerchantID: merchantID, Amount: p.Amount, Currency: p.Currency,
			Attempt: p.Attempt, Timeout: time.Duration(p.TimeoutMin) * time.Minute}
		if p.RetryAt != "" {
			at, err := time.Parse(time.RFC3339, p.RetryAt)
			if err != nil {
				return nil, fmt.Errorf("payment-service ListPayoutsDue: retry_at: %w", err)
			}
			d.RetryAt = &at
		}
		due = append(due, d)
	}
	return due, nil
}

func (c *PaymentClient) UnpaidAmount(ctx context.Context, merchantID uuid.UUID, environment, currency string) (int64, error) {
	ctx, cancel := context.WithTimeout(ctx, paymentCallTimeout)
	defer cancel()
	res, err := c.client.GetUnpaidAmount(ctx, &pbPayment.GetUnpaidAmountRequest{
		MerchantId: merchantID.String(), Environment: environment, Currency: currency,
	})
	if err != nil {
		return 0, fmt.Errorf("payment-service GetUnpaidAmount: %w", err)
	}
	return res.Amount, nil
}

func (c *PaymentClient) RecordPayout(ctx context.Context, p *domain.Payout) error {
	ctx, cancel := context.WithTimeout(ctx, paymentCallTimeout)
	defer cancel()
	_, err := c.client.RecordPayout(ctx, &pbPayment.RecordPayoutRequest{
		PaymentId: p.PaymentID.String(), Attempt: p.PaymentAttempt, Status: p.Status.LegStatus(),
		ProviderCode: p.SentTo(), ExternalRef: p.ProviderReference, Fee: p.Fee, FundsHeld: p.Status.HoldsFunds(),
	})
	switch status.Code(err) {
	case codes.OK:
	case codes.FailedPrecondition, codes.NotFound:
		return fmt.Errorf("%w: %s", domain.ErrPayoutNotWanted, status.Convert(err).Message())
	default:
		return fmt.Errorf("payment-service RecordPayout: %w", err)
	}
	return nil
}

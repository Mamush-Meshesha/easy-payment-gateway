// Package ledger reads the platform's currency positions from ledger-service.
package ledger

import (
	"context"
	"fmt"
	"os"
	"time"

	"google.golang.org/grpc"

	grpcauth "payment-gateway/go-grpc-auth"
	pb "payment-gateway/ledger-service/proto"
)

const callTimeout = 3 * time.Second

type Client struct {
	client pb.LedgerServiceClient
}

func NewClient(target string) (*Client, error) {
	creds, err := grpcauth.LoadTLSCredentials(os.Getenv("MTLS_CA_CERT"), os.Getenv("MTLS_SERVER_CERT"), os.Getenv("MTLS_SERVER_KEY"))
	if err != nil {
		return nil, fmt.Errorf("failed to load client credentials: %w", err)
	}
	conn, err := grpc.NewClient(target, grpc.WithTransportCredentials(creds))
	if err != nil {
		return nil, err
	}
	return &Client{client: pb.NewLedgerServiceClient(conn)}, nil
}

// Positions turns the balances round: what the platform collected and did not
// exchange yet is a credit (negative) in the ledger and a long position here.
func (c *Client) Positions(ctx context.Context, environment string) (map[string]int64, error) {
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	res, err := c.client.ListFxPositions(ctx, &pb.ListFxPositionsRequest{Environment: environment})
	if err != nil {
		return nil, fmt.Errorf("ledger-service ListFxPositions: %w", err)
	}
	out := make(map[string]int64, len(res.Positions))
	for _, p := range res.Positions {
		out[p.Currency] = -p.Balance
	}
	return out, nil
}

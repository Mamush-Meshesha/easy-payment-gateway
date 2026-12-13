// Package clients connects the engine to the other services.
package clients

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	grpcauth "payment-gateway/go-grpc-auth"
	ledgerpb "payment-gateway/ledger-service/proto"
	providerpb "payment-gateway/provider-service/proto"
	"payment-gateway/reconciliation-service/internal/engine"
	"payment-gateway/reconciliation-service/internal/statement"
	pb "payment-gateway/reconciliation-service/proto"
)

const (
	callTimeout      = 30 * time.Second
	statementTimeout = 5 * time.Minute
	maxStatement     = 64 << 20
)

func dial(addr string) (*grpc.ClientConn, error) {
	creds, err := grpcauth.LoadTLSCredentials(os.Getenv("MTLS_CA_CERT"), os.Getenv("MTLS_SERVER_CERT"), os.Getenv("MTLS_SERVER_KEY"))
	if err != nil {
		return nil, err
	}
	return grpc.NewClient(addr, grpc.WithTransportCredentials(creds), grpc.WithDefaultCallOptions(grpc.MaxCallRecvMsgSize(maxStatement)))
}

// Source is a service that lists its movements.
type Source struct {
	name   string
	client pb.MovementSourceClient
}

func NewSource(name, addr string) (*Source, error) {
	conn, err := dial(addr)
	if err != nil {
		return nil, err
	}
	return &Source{name: name, client: pb.NewMovementSourceClient(conn)}, nil
}

func (s *Source) Name() string { return s.name }

func (s *Source) Movements(ctx context.Context, env, after, afterID string, limit int) ([]engine.Reported, error) {
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	res, err := s.client.ListMovements(ctx, &pb.ListMovementsRequest{Environment: env, After: after, AfterId: afterID, Limit: int32(limit)})
	if err != nil {
		return nil, err
	}
	out := make([]engine.Reported, len(res.Movements))
	for i, m := range res.Movements {
		at, err := time.Parse(time.RFC3339Nano, m.At)
		if err != nil {
			return nil, fmt.Errorf("movement %s: %w", m.Id, err)
		}
		out[i] = engine.Reported{ChangedAt: m.ChangedAt, SourceID: m.Id, References: m.References, Movement: engine.Movement{
			ID: m.Kind + ":" + m.Id, Kind: m.Kind, PaymentID: m.PaymentId, CorridorID: m.CorridorId, Partner: m.Partner, Out: m.Out,
			Amount: m.Amount, Currency: m.Currency, Failed: m.Failed, At: at}}
	}
	return out, nil
}

type Ledger struct{ client ledgerpb.LedgerServiceClient }

func NewLedger(addr string) (*Ledger, error) {
	conn, err := dial(addr)
	if err != nil {
		return nil, err
	}
	return &Ledger{client: ledgerpb.NewLedgerServiceClient(conn)}, nil
}

func (l *Ledger) Post(ctx context.Context, entries []engine.Entry) error {
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	req := &ledgerpb.RecordPartnerEntriesRequest{}
	for _, e := range entries {
		req.Entries = append(req.Entries, &ledgerpb.PartnerEntry{ReferenceId: e.ID, Environment: e.Environment, Partner: e.Partner, Currency: e.Currency,
			Amount: e.Amount, DebitGroup: e.Debit, CreditGroup: e.Credit})
	}
	_, err := l.client.RecordPartnerEntries(ctx, req)
	return err
}

func (l *Ledger) Balance(ctx context.Context, k engine.Key) (int64, error) {
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	res, err := l.client.GetPartnerBalance(ctx, &ledgerpb.GetPartnerBalanceRequest{Environment: k.Environment, Partner: k.Partner, Currency: k.Currency})
	return res.GetBalance(), err
}

// Partners is provider-service.
type Partners struct {
	client providerpb.ProviderServiceClient
	mu     sync.Mutex
	codes  map[string]string // by provider ID
}

func NewPartners(addr string) (*Partners, error) {
	conn, err := dial(addr)
	if err != nil {
		return nil, err
	}
	return &Partners{client: providerpb.NewProviderServiceClient(conn), codes: map[string]string{}}, nil
}

// Code of a provider's ID. Anything else is a code already, or a bank's BIC.
func (p *Partners) Code(ctx context.Context, ref string) (string, error) {
	if _, err := uuid.Parse(ref); err != nil {
		return ref, nil
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if code, ok := p.codes[ref]; ok {
		return code, nil
	}
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	res, err := p.client.ListProviders(ctx, &providerpb.ListProvidersRequest{})
	if err != nil {
		return "", err
	}
	for _, v := range res.Providers {
		p.codes[v.Id] = v.Code
	}
	if code, ok := p.codes[ref]; ok {
		return code, nil
	}
	return ref, nil // one that was removed
}

func (p *Partners) Statement(ctx context.Context, k engine.Key, from, to time.Time) (*statement.Statement, error) {
	ctx, cancel := context.WithTimeout(ctx, statementTimeout)
	defer cancel()
	res, err := p.client.GetStatement(ctx, &providerpb.GetStatementRequest{ProviderId: k.Partner, Environment: k.Environment, Currency: k.Currency,
		From: from.UTC().Format(time.RFC3339Nano), To: to.UTC().Format(time.RFC3339Nano)})
	if status.Code(err) == codes.Unimplemented {
		return nil, engine.ErrNoPull
	}
	if err != nil {
		return nil, errors.New(status.Convert(err).Message())
	}
	st := &statement.Statement{Currency: k.Currency, Opening: &res.OpeningBalance, Closing: &res.ClosingBalance}
	for _, l := range res.Lines {
		at, err := time.Parse(time.RFC3339Nano, l.At)
		if err != nil {
			return nil, err
		}
		st.Lines = append(st.Lines, statement.Line{References: l.References, Out: l.Out, Amount: l.Amount, Fee: l.Fee, HasFee: true, At: at, Text: l.Text})
	}
	return st, nil
}

// Payments is payment-service.
type Payments struct{ client pb.ReconciledPaymentsClient }

func NewPayments(addr string) (*Payments, error) {
	conn, err := dial(addr)
	if err != nil {
		return nil, err
	}
	return &Payments{client: pb.NewReconciledPaymentsClient(conn)}, nil
}

func (p *Payments) MarkReconciled(ctx context.Context, list []engine.Done) error {
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	req := &pb.MarkReconciledRequest{}
	for _, d := range list {
		v := &pb.ReconciledPayment{PaymentId: d.PaymentID, At: d.At.UTC().Format(time.RFC3339Nano)}
		for _, c := range d.Costs {
			v.Costs = append(v.Costs, &pb.LegCost{Leg: c.Leg, Amount: c.Amount, Currency: c.Currency})
		}
		req.Payments = append(req.Payments, v)
	}
	_, err := p.client.MarkReconciled(ctx, req)
	return err
}

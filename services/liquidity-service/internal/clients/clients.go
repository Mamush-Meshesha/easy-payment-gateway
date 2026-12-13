// Package clients connects the engine to payment-, routing-, provider- and
// ledger-service.
package clients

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
	pbLedger "payment-gateway/ledger-service/proto"
	"payment-gateway/liquidity-service/internal/engine"
	pbPayment "payment-gateway/payment-service/proto"
	pbProvider "payment-gateway/provider-service/proto"
	pbRouting "payment-gateway/routing-service/proto"
)

const callTimeout = 10 * time.Second

func dial(target string) (*grpc.ClientConn, error) {
	creds, err := grpcauth.LoadTLSCredentials(os.Getenv("MTLS_CA_CERT"), os.Getenv("MTLS_SERVER_CERT"), os.Getenv("MTLS_SERVER_KEY"))
	if err != nil {
		return nil, fmt.Errorf("failed to load client credentials: %w", err)
	}
	return grpc.NewClient(target, grpc.WithTransportCredentials(creds))
}

type Payments struct {
	client pbPayment.PaymentLiquidityServiceClient
}

func NewPayments(target string) (*Payments, error) {
	conn, err := dial(target)
	if err != nil {
		return nil, err
	}
	return &Payments{pbPayment.NewPaymentLiquidityServiceClient(conn)}, nil
}

func (c *Payments) SettlementsDue(ctx context.Context, environment string, after uuid.UUID, limit int) ([]engine.Due, error) {
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	res, err := c.client.ListSettlementsDue(ctx, &pbPayment.ListSettlementsDueRequest{Environment: environment, AfterPaymentId: after.String(), Limit: int32(limit)})
	if err != nil {
		return nil, fmt.Errorf("payment-service ListSettlementsDue: %w", err)
	}
	out := make([]engine.Due, 0, len(res.Settlements))
	for _, s := range res.Settlements {
		id, err := uuid.Parse(s.PaymentId)
		if err != nil {
			return nil, fmt.Errorf("payment-service ListSettlementsDue: payment id: %w", err)
		}
		out = append(out, engine.Due{PaymentID: id, CorridorID: s.CorridorId, SourceCurrency: s.SourceCurrency, SourceAmount: s.SourceAmount,
			TargetCurrency: s.TargetCurrency, TargetAmount: s.TargetAmount})
	}
	return out, nil
}

func (c *Payments) CompleteSettlement(ctx context.Context, paymentID uuid.UUID, partner, reference string) error {
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	_, err := c.client.CompleteSettlement(ctx, &pbPayment.CompleteSettlementRequest{PaymentId: paymentID.String(), ProviderCode: partner, Reference: reference})
	return err
}

func (c *Payments) ExpectSettlement(ctx context.Context, paymentID uuid.UUID, at time.Time) error {
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	_, err := c.client.ExpectSettlement(ctx, &pbPayment.ExpectSettlementRequest{PaymentId: paymentID.String(), ExpectedAt: at.UTC().Format(time.RFC3339)})
	return err
}

func (c *Payments) Outcomes(ctx context.Context, ids []uuid.UUID) ([]engine.Outcome, error) {
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	req := &pbPayment.GetPayoutOutcomesRequest{}
	for _, id := range ids {
		req.PaymentIds = append(req.PaymentIds, id.String())
	}
	res, err := c.client.GetPayoutOutcomes(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("payment-service GetPayoutOutcomes: %w", err)
	}
	out := make([]engine.Outcome, 0, len(res.Outcomes))
	for _, o := range res.Outcomes {
		id, err := uuid.Parse(o.PaymentId)
		if err != nil {
			return nil, fmt.Errorf("payment-service GetPayoutOutcomes: payment id: %w", err)
		}
		r := engine.Outcome{PaymentID: id}
		switch o.SettlementStatus {
		case "PAID_OUT":
			at, err := time.Parse(time.RFC3339Nano, o.PaidAt)
			if err != nil {
				return nil, fmt.Errorf("payment-service GetPayoutOutcomes: paid_at of %s: %w", id, err)
			}
			r.PaidAt = &at
		case "RETURN_PENDING", "RETURNED", "RETURN_FAILED":
			r.Returned = true
		}
		out = append(out, r)
	}
	return out, nil
}

type Network struct {
	client pbRouting.RoutingServiceClient
}

func NewNetwork(target string) (*Network, error) {
	conn, err := dial(target)
	if err != nil {
		return nil, err
	}
	return &Network{pbRouting.NewRoutingServiceClient(conn)}, nil
}

func (c *Network) Corridors(ctx context.Context) (map[string]engine.Corridor, error) {
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	res, err := c.client.ListCorridors(ctx, &pbRouting.ListCorridorsRequest{})
	if err != nil {
		return nil, fmt.Errorf("routing-service ListCorridors: %w", err)
	}
	out := make(map[string]engine.Corridor, len(res.Corridors))
	for _, r := range res.Corridors {
		out[r.Id] = engine.Corridor{ID: r.Id, SrcCountry: r.SrcCountry, DstCountry: r.DstCountry, PayoutProvider: r.PayoutProvider, Netting: r.NettingEnabled}
	}
	return out, nil
}

var weekdays = map[string]time.Weekday{
	"MON": time.Monday, "TUE": time.Tuesday, "WED": time.Wednesday, "THU": time.Thursday, "FRI": time.Friday, "SAT": time.Saturday, "SUN": time.Sunday,
}

func (c *Network) Countries(ctx context.Context) (map[string]engine.Country, error) {
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	res, err := c.client.ListCountries(ctx, &pbRouting.ListCountriesRequest{})
	if err != nil {
		return nil, fmt.Errorf("routing-service ListCountries: %w", err)
	}
	out := make(map[string]engine.Country, len(res.Countries))
	for _, r := range res.Countries {
		v := engine.Country{PapssLive: r.PapssStatus == "LIVE", Days: map[time.Weekday]bool{}, Holidays: map[string]bool{}}
		if v.Zone, err = time.LoadLocation(r.Timezone); err != nil || r.Timezone == "" {
			return nil, fmt.Errorf("routing-service ListCountries: time zone %q of %s", r.Timezone, r.Iso2)
		}
		for _, d := range r.BusinessDays {
			day, ok := weekdays[d]
			if !ok {
				return nil, fmt.Errorf("routing-service ListCountries: business day %q of %s", d, r.Iso2)
			}
			v.Days[day] = true
		}
		for _, h := range r.Holidays {
			v.Holidays[h.Date] = true
		}
		out[r.Iso2] = v
	}
	return out, nil
}

type Partners struct {
	client pbProvider.ProviderServiceClient
}

func NewPartners(target string) (*Partners, error) {
	conn, err := dial(target)
	if err != nil {
		return nil, err
	}
	return &Partners{pbProvider.NewProviderServiceClient(conn)}, nil
}

func (c *Partners) Balances(ctx context.Context, partner, environment string) (map[string]int64, error) {
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	res, err := c.client.GetBalance(ctx, &pbProvider.GetBalanceRequest{ProviderId: partner, Environment: environment})
	if status.Code(err) == codes.Unimplemented {
		return nil, engine.ErrNoBalance
	}
	if err != nil {
		return nil, fmt.Errorf("provider-service GetBalance: %w", err)
	}
	out := make(map[string]int64, len(res.Balances))
	for _, b := range res.Balances {
		out[b.Currency] = b.Amount
	}
	return out, nil
}

type Ledger struct{ client pbLedger.LedgerServiceClient }

func NewLedger(target string) (*Ledger, error) {
	conn, err := dial(target)
	if err != nil {
		return nil, err
	}
	return &Ledger{pbLedger.NewLedgerServiceClient(conn)}, nil
}

func (c *Ledger) RecordTrade(ctx context.Context, t engine.Trade) error {
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	_, err := c.client.RecordFxTrade(ctx, &pbLedger.RecordFxTradeRequest{
		TradeId: t.ID.String(), Environment: t.Environment, SoldCurrency: t.SoldCurrency, SoldAmount: t.SoldAmount,
		BoughtCurrency: t.BoughtCurrency, BoughtAmount: t.BoughtAmount, BankReference: t.BankReference,
	})
	return err
}

// Package clients connects the engine to merchant-, payment- and
// routing-service, and to the publishers of the lists.
package clients

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"payment-gateway/compliance-service/internal/engine"
	grpcauth "payment-gateway/go-grpc-auth"
	pb "payment-gateway/payment-service/proto"
	pbRouting "payment-gateway/routing-service/proto"
)

const (
	callTimeout = 10 * time.Second
	pageSize    = 500
	maxListSize = 500 << 20
)

func dial(target string) (*grpc.ClientConn, error) {
	creds, err := grpcauth.LoadTLSCredentials(os.Getenv("MTLS_CA_CERT"), os.Getenv("MTLS_SERVER_CERT"), os.Getenv("MTLS_SERVER_KEY"))
	if err != nil {
		return nil, fmt.Errorf("failed to load client credentials: %w", err)
	}
	return grpc.NewClient(target, grpc.WithTransportCredentials(creds))
}

type Merchants struct {
	client pb.MerchantServiceClient
}

func NewMerchants(target string) (*Merchants, error) {
	conn, err := dial(target)
	if err != nil {
		return nil, err
	}
	return &Merchants{pb.NewMerchantServiceClient(conn)}, nil
}

func (c *Merchants) Get(ctx context.Context, id string) (*engine.Merchant, error) {
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	m, err := c.client.GetMerchant(ctx, &pb.GetMerchantRequest{MerchantId: id})
	if status.Code(err) == codes.NotFound {
		return nil, fmt.Errorf("%w: merchant %s", engine.ErrNotFound, id)
	}
	if err != nil {
		return nil, err
	}
	return &engine.Merchant{ID: id, LegalName: m.LegalName, DisplayName: m.DisplayName, Country: m.Country, Tier: int(m.KycTier),
		Representative: engine.Person{Name: m.RepresentativeName, BirthDate: m.RepresentativeBirthDate}}, nil
}

func (c *Merchants) Each(ctx context.Context, fn func(*engine.Merchant) error) error {
	for offset := int32(0); ; offset += pageSize {
		page, cancel := context.WithTimeout(ctx, callTimeout)
		res, err := c.client.ListMerchants(page, &pb.ListMerchantsRequest{Limit: pageSize, Offset: offset})
		cancel()
		if err != nil {
			return err
		}
		for _, m := range res.Merchants {
			if m.Status == "SUSPENDED" {
				continue
			}
			if err := fn(&engine.Merchant{ID: m.Id, LegalName: m.LegalName, DisplayName: m.DisplayName, Country: m.Country,
				Representative: engine.Person{Name: m.RepresentativeName, BirthDate: m.RepresentativeBirthDate}}); err != nil {
				return err
			}
		}
		if len(res.Merchants) < pageSize {
			return nil
		}
	}
}

func (c *Merchants) Account(ctx context.Context, id, currency string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	d, err := c.client.GetPayoutDestination(ctx, &pb.GetPayoutDestinationRequest{MerchantId: id, Currency: currency})
	if status.Code(err) == codes.NotFound {
		return "", nil
	}
	return d.GetDestinationToken(), err
}

func (c *Merchants) Suspend(ctx context.Context, id, reason string) error {
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	res, err := c.client.SuspendMerchant(ctx, &pb.SuspendMerchantRequest{MerchantId: id, Reason: reason})
	if err != nil {
		return err
	}
	if !res.Success && res.Status != "SUSPENDED" {
		return fmt.Errorf("merchant-service did not suspend it: %s", res.Status)
	}
	return nil
}

type Payments struct {
	client pb.PaymentComplianceServiceClient
}

func NewPayments(target string) (*Payments, error) {
	conn, err := dial(target)
	if err != nil {
		return nil, err
	}
	return &Payments{pb.NewPaymentComplianceServiceClient(conn)}, nil
}

// resolveTimeout is longer: releasing a payment asks a provider to collect it.
const resolveTimeout = time.Minute

func (c *Payments) Resolve(ctx context.Context, id uuid.UUID, release bool) error {
	ctx, cancel := context.WithTimeout(ctx, resolveTimeout)
	defer cancel()
	_, err := c.client.ResolveReview(ctx, &pb.ResolveReviewRequest{PaymentId: id.String(), Release: release})
	return err
}

func (c *Payments) Statuses(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]string, error) {
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	req := &pb.GetPaymentStatusesRequest{}
	for _, id := range ids {
		req.PaymentIds = append(req.PaymentIds, id.String())
	}
	res, err := c.client.GetPaymentStatuses(ctx, req)
	if err != nil {
		return nil, err
	}
	out := make(map[uuid.UUID]string, len(res.Payments))
	for _, p := range res.Payments {
		id, err := uuid.Parse(p.PaymentId)
		if err != nil {
			return nil, fmt.Errorf("payment-service: payment id: %w", err)
		}
		out[id] = p.Status
	}
	return out, nil
}

// Countries keeps the answers for a minute: every LIVE payment asks.
type Countries struct {
	client pbRouting.RoutingServiceClient
	mu     sync.Mutex
	until  time.Time
	known  map[string]string
}

func NewCountries(target string) (*Countries, error) {
	conn, err := dial(target)
	if err != nil {
		return nil, err
	}
	return &Countries{client: pbRouting.NewRoutingServiceClient(conn)}, nil
}

func (c *Countries) Residency(ctx context.Context, country string) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if time.Now().After(c.until) {
		ctx, cancel := context.WithTimeout(ctx, callTimeout)
		defer cancel()
		res, err := c.client.ListCountries(ctx, &pbRouting.ListCountriesRequest{})
		if err != nil {
			return "", fmt.Errorf("routing-service ListCountries: %w", err)
		}
		c.known, c.until = map[string]string{}, time.Now().Add(time.Minute)
		for _, r := range res.Countries {
			c.known[r.Iso2] = r.DataResidency
		}
	}
	if r, ok := c.known[country]; ok {
		return r, nil
	}
	return "", fmt.Errorf("%w: country %s", engine.ErrNotFound, country)
}

// Web reads the published lists.
type Web struct{ Client *http.Client }

func (w Web) Fetch(ctx context.Context, url string) (io.ReadCloser, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	res, err := w.Client.Do(req)
	if err != nil {
		return nil, err
	}
	if res.StatusCode != http.StatusOK {
		res.Body.Close()
		host, _, _ := strings.Cut(strings.TrimPrefix(url, "https://"), "/")
		return nil, fmt.Errorf("%s answered %s", host, res.Status)
	}
	return struct {
		io.Reader
		io.Closer
	}{io.LimitReader(res.Body, maxListSize), res.Body}, nil
}

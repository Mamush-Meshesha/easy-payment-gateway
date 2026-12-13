package integration

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"payment-gateway/go-money"
	"payment-gateway/go-msisdn"
	"payment-gateway/go-schemes"
	"payment-gateway/provider-service/internal/domain"
)

// SandboxProvider declares a simulated rail of one country and currency with its
// own fee, for demos. SandboxHub covers everything else. Sandboxes serve TEST
// payments only.
type SandboxProvider struct {
	Code     string // must start with "sandbox_"
	Country  string // ISO 3166-1 alpha-2
	Currency string // ISO 4217
	FeeBps   int64  // simulated provider cost, in basis points of the amount
}

// SandboxPrefix starts every sandbox's code, so it can never be taken for a real rail.
const SandboxPrefix = "sandbox_"

// SandboxProvidersFromEnv parses SANDBOX_PROVIDERS, a comma-separated list of
// code:country:currency[:feeBps], e.g. "sandbox_ke:KE:KES:150,sandbox_sn:SN:XOF".
func SandboxProvidersFromEnv(get Env) ([]SandboxProvider, error) {
	var out []SandboxProvider
	for _, item := range strings.Split(get("SANDBOX_PROVIDERS"), ",") {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		parts := strings.Split(item, ":")
		if len(parts) < 3 || len(parts) > 4 {
			return nil, fmt.Errorf("SANDBOX_PROVIDERS: %q is not code:country:currency[:feeBps]", item)
		}
		sp := SandboxProvider{
			Code:     strings.ToLower(parts[0]),
			Country:  strings.ToUpper(parts[1]),
			Currency: strings.ToUpper(parts[2]),
		}
		if !strings.HasPrefix(sp.Code, SandboxPrefix) {
			return nil, fmt.Errorf("SANDBOX_PROVIDERS: code %q must start with sandbox_", sp.Code)
		}
		if sp.Code == SandboxHub {
			return nil, fmt.Errorf("SANDBOX_PROVIDERS: %s is built in", SandboxHub)
		}
		if len(sp.Country) != 2 {
			return nil, fmt.Errorf("SANDBOX_PROVIDERS: %s: country must be ISO alpha-2", sp.Code)
		}
		if !money.IsSupported(sp.Currency) {
			return nil, fmt.Errorf("SANDBOX_PROVIDERS: %s: unknown currency %s", sp.Code, sp.Currency)
		}
		if len(parts) == 4 {
			fee, err := strconv.ParseInt(parts[3], 10, 64)
			if err != nil || fee < 0 || fee >= 10000 {
				return nil, fmt.Errorf("SANDBOX_PROVIDERS: %s: fee must be basis points in [0, 10000)", sp.Code)
			}
			sp.FeeBps = fee
		}
		out = append(out, sp)
	}
	return out, nil
}

// SandboxHub is the sandbox that plays every scheme of the catalog, the way an
// aggregator reaches many schemes through one integration. It always exists.
const SandboxHub = SandboxPrefix + "hub"

// SandboxAdapter behaves like an asynchronous rail: every operation is accepted
// as PENDING and the outcome is learned by QueryStatus. The last digit of the
// party's phone or account number chooses what happens:
//
//	0 declined                      7 refused for insufficient funds
//	9 never completes               6 completes after a minute
//	5 the answer is lost: UNKNOWN, but the operation goes through
//	4 pays, but a later refund is refused as too late
//	8 belongs to somebody else: a payout that names the payee is refused
//
// Anything else succeeds. Three last digits choose what its statement says about
// a payment that succeeded:
//
//	313 one percent too little      323 nothing      333 the same twice
//
// Outcomes are kept in the result store, so they
// survive a restart and a repeated reference stays one operation. It sends no
// callbacks and starts with a simulated prefunded float.
type SandboxAdapter struct {
	noCallbacks
	cfg     SandboxProvider
	served  []schemes.Scheme // the hub: every scheme; empty for a single-country sandbox
	results domain.AsyncResultStore
	now     func() time.Time

	mu  sync.Mutex
	out map[string]int64 // minor units paid out of the float since the start, by currency
}

const (
	sandboxOtherHolder = "Sandbox Other Holder"
	sandboxFloat       = "1000000" // simulated prefunded float, major units of each currency
	sandboxDelay       = time.Minute
	sandboxLateRefund  = "refund_too_late"
	sandboxShort       = "statement_short"
	sandboxMissing     = "statement_missing"
	sandboxTwice       = "statement_twice"
)

func NewSandboxAdapter(cfg SandboxProvider) *SandboxAdapter {
	return &SandboxAdapter{cfg: cfg, results: NewMemoryResults(), now: time.Now, out: map[string]int64{}}
}

func NewSandboxHub() *SandboxAdapter {
	a := NewSandboxAdapter(SandboxProvider{Code: SandboxHub})
	a.served = schemes.All()
	return a
}

// UseResultStore keeps outcomes in the database.
func (a *SandboxAdapter) UseResultStore(s domain.AsyncResultStore) { a.results = s }

// account is who pays or is paid, on which scheme.
type account struct {
	scheme, country, number, bank string
}

// resolve checks the account the way the scheme would and returns the number
// in its normal form. Without a scheme the hub uses the wallet the number
// usually belongs to.
func (a *SandboxAdapter) resolve(op, currency string, acc account) (number string, err error) {
	country := strings.ToUpper(acc.country)
	if len(a.served) == 0 {
		if country == "" {
			country = a.cfg.Country
		}
		if !strings.EqualFold(currency, a.cfg.Currency) || country != a.cfg.Country {
			return "", fmt.Errorf("%s serves %s in %s only, got %s in %s", a.cfg.Code, a.cfg.Currency, a.cfg.Country, currency, country)
		}
		return msisdn.Normalize(acc.number, country)
	}

	code := strings.ToLower(acc.scheme)
	if code == "" {
		if number, err = msisdn.Normalize(acc.number, country); err != nil {
			return "", err
		}
		if code = msisdn.Wallet(number, country); code == "" {
			return "", fmt.Errorf("%s: name the scheme, the number does not tell it", a.cfg.Code)
		}
	}
	i := slices.IndexFunc(a.served, func(s schemes.Scheme) bool { return s.Code == code })
	if i < 0 {
		return "", fmt.Errorf("%s: unknown scheme %q", a.cfg.Code, code)
	}
	sc := a.served[i]
	switch {
	case country != sc.Country:
		return "", fmt.Errorf("%s is in %s, not in %s", sc.Code, sc.Country, country)
	case !slices.Contains(sc.Currencies, strings.ToUpper(currency)):
		return "", fmt.Errorf("%s has no %s accounts", sc.Code, currency)
	case !slices.Contains(sc.Capabilities, op):
		return "", fmt.Errorf("%w: %s on %s", domain.ErrNotSupported, op, sc.Code)
	case sc.Type == schemes.TypeBank:
		if acc.bank == "" {
			return "", errors.New("the account number or IBAN is required")
		}
		return acc.bank, nil
	}
	return msisdn.Normalize(acc.number, country)
}

func (a *SandboxAdapter) externalRef(op, ref string) string {
	return a.cfg.Code + "_" + strings.ToLower(op) + "_" + ref
}

func (a *SandboxAdapter) accept(ctx context.Context, op, ref string, amount int64, currency string, acc account) (domain.Result, error) {
	number, err := a.resolve(op, currency, acc)
	if err != nil {
		return failed(err)
	}
	if amount <= 0 || ref == "" {
		return failed(domain.ErrInvalidInput)
	}
	r := &domain.AsyncResult{
		Ref: ref, Provider: a.cfg.Code, Operation: op, ExternalRef: a.externalRef(op, ref),
		Status: domain.StatusSuccess, ReceivedAt: a.now(), Fee: amount * a.cfg.FeeBps / 10000,
	}
	for ending, code := range map[string]string{"313": sandboxShort, "323": sandboxMissing, "333": sandboxTwice} {
		if strings.HasSuffix(number, ending) {
			r.ResultCode = code
		}
	}
	lost := false
	switch number[len(number)-1] {
	case '0':
		r.Status, r.ResultCode = domain.StatusFailed, "declined"
	case '7':
		r.Status, r.ResultCode = domain.StatusFailed, "insufficient_funds"
	case '9':
		r.Status = domain.StatusPending
	case '6':
		r.ReceivedAt = r.ReceivedAt.Add(sandboxDelay)
	case '5':
		lost = true
	case '4':
		if op == domain.OpCollect {
			r.ResultCode = sandboxLateRefund
		}
	}
	if err := a.record(ctx, r, amount, currency); err != nil {
		return unknown(err)
	}
	if lost {
		return unknown(fmt.Errorf("%s: simulated lost answer", a.cfg.Code))
	}
	return domain.Result{Status: domain.StatusPending, ExternalRef: r.ExternalRef, Fee: amount * a.cfg.FeeBps / 10000}, nil
}

// record keeps the first outcome of a reference: a repeat is the same operation.
func (a *SandboxAdapter) record(ctx context.Context, r *domain.AsyncResult, amount int64, currency string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	r.Amount, r.Currency = amount, strings.ToUpper(currency)
	old, err := a.results.Get(ctx, r.Ref)
	if err != nil || old != nil {
		return err
	}
	if err := a.results.Save(ctx, r); err != nil {
		return err
	}
	if r.Operation == domain.OpPayout && r.Status == domain.StatusSuccess {
		a.out[strings.ToUpper(currency)] += amount
	}
	return nil
}

func (a *SandboxAdapter) Collect(ctx context.Context, req domain.CollectRequest) (domain.Result, error) {
	return a.accept(ctx, domain.OpCollect, req.Ref, req.Amount, req.Currency,
		account{scheme: req.Scheme, country: req.Payer.Country, number: req.Payer.Msisdn})
}

func (a *SandboxAdapter) Payout(ctx context.Context, req domain.PayoutRequest) (domain.Result, error) {
	return a.accept(ctx, domain.OpPayout, req.Ref, req.Amount, req.Currency,
		account{scheme: req.Scheme, country: req.Payee.Country, number: req.Payee.Msisdn, bank: req.Account})
}

func (a *SandboxAdapter) Refund(ctx context.Context, req domain.RefundRequest) (domain.Result, error) {
	if req.OriginalExternalRef == "" || req.Ref == "" || req.Amount <= 0 {
		return failed(fmt.Errorf("%s refund needs the original reference and an amount", a.cfg.Code))
	}
	if !a.Capabilities().Supports(domain.OpRefund, req.Currency) {
		return failed(fmt.Errorf("%s does not handle %s", a.cfg.Code, req.Currency))
	}
	original, err := a.find(ctx, domain.OpCollect, "", req.OriginalExternalRef)
	if err != nil {
		return unknown(err)
	}
	r := &domain.AsyncResult{
		Ref: req.Ref, Provider: a.cfg.Code, Operation: domain.OpRefund, ExternalRef: a.externalRef(domain.OpRefund, req.Ref),
		Status: domain.StatusSuccess, ReceivedAt: a.now(),
	}
	if original != nil && original.ResultCode == sandboxLateRefund {
		r.Status, r.ResultCode = domain.StatusFailed, sandboxLateRefund
	}
	if err := a.record(ctx, r, req.Amount, req.Currency); err != nil {
		return unknown(err)
	}
	return domain.Result{Status: domain.StatusPending, ExternalRef: r.ExternalRef}, nil
}

// find returns the stored operation, by our reference or by the one we gave out.
func (a *SandboxAdapter) find(ctx context.Context, op, ref, externalRef string) (*domain.AsyncResult, error) {
	if externalRef != "" {
		given, ours := strings.CutPrefix(externalRef, a.externalRef(op, ""))
		if !ours || (ref != "" && ref != given) {
			return nil, nil
		}
		ref = given
	}
	if ref == "" {
		return nil, nil
	}
	r, err := a.results.Get(ctx, ref)
	if err != nil || r == nil || r.Provider != a.cfg.Code || r.Operation != op {
		return nil, err
	}
	return r, nil
}

func (a *SandboxAdapter) QueryStatus(ctx context.Context, req domain.QueryRequest) (domain.Result, error) {
	r, err := a.find(ctx, req.Operation, req.Ref, req.ExternalRef)
	if err != nil {
		return unknown(err)
	}
	if r == nil && req.ExternalRef == "" {
		return domain.Result{Status: domain.StatusNotFound}, nil
	}
	if r == nil {
		return unknown(fmt.Errorf("%s: unknown reference %q", a.cfg.Code, req.ExternalRef))
	}
	status := r.Status
	if a.now().Before(r.ReceivedAt) {
		status = domain.StatusPending
	}
	return domain.Result{Status: status, ExternalRef: r.ExternalRef}, nil
}

func (a *SandboxAdapter) NameCheck(ctx context.Context, req domain.NameCheckRequest) (domain.NameCheckResult, error) {
	number, country := req.Account, req.Destination.Country
	if country == "" {
		country = a.cfg.Country
	}
	if number == "" {
		var err error
		if number, err = msisdn.Normalize(req.Destination.Msisdn, country); err != nil {
			return domain.NameCheckResult{}, err
		}
	}
	registered := req.Name
	if strings.HasSuffix(number, "8") {
		registered = sandboxOtherHolder
	}
	return domain.NameCheckResult{Name: registered, Match: domain.CompareNames(req.Name, registered)}, nil
}

func (a *SandboxAdapter) Balance(ctx context.Context) ([]domain.Balance, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	var out []domain.Balance
	for _, cur := range a.Capabilities().Currencies {
		float, err := money.ParseMajor(sandboxFloat, cur)
		if err != nil {
			return nil, err
		}
		out = append(out, domain.Balance{Currency: cur, Amount: float - a.out[cur]})
	}
	return out, nil
}

// Statement lists what succeeded, starting from the simulated float.
func (a *SandboxAdapter) Statement(ctx context.Context, currency string, from, to time.Time) (domain.Statement, error) {
	var st domain.Statement
	if !slices.Contains(a.Capabilities().Currencies, currency) {
		return st, fmt.Errorf("%w: a statement in %s", domain.ErrNotSupported, currency)
	}
	float, err := money.ParseMajor(sandboxFloat, currency)
	if err != nil {
		return st, err
	}
	all, err := a.results.Booked(ctx, a.cfg.Code, currency, to)
	if err != nil {
		return st, err
	}
	st.Opening, st.Closing = float, float
	for _, r := range all {
		l := domain.StatementLine{References: []string{r.ExternalRef, r.Ref}, Out: r.Operation != domain.OpCollect, Amount: r.Amount, Fee: r.Fee,
			At: r.ReceivedAt, Text: "Sandbox " + strings.ToLower(r.Operation)}
		times := 1
		switch r.ResultCode {
		case sandboxShort:
			l.Amount -= l.Amount / 100
		case sandboxMissing:
			times = 0
		case sandboxTwice:
			times = 2
		}
		for range times {
			net := l.Amount - l.Fee
			if l.Out {
				net = -l.Amount - l.Fee
			}
			st.Closing += net
			if r.ReceivedAt.Before(from) {
				st.Opening += net
			} else {
				st.Lines = append(st.Lines, l)
			}
		}
	}
	return st, nil
}

func (a *SandboxAdapter) Capabilities() domain.Capabilities {
	c := domain.Capabilities{
		Operations: []string{domain.OpCollect, domain.OpPayout, domain.OpRefund, domain.OpQuery, domain.OpNameCheck, domain.OpBalance},
		Countries:  []string{a.cfg.Country}, Currencies: []string{a.cfg.Currency},
		Async: true,
	}
	if len(a.served) == 0 {
		return c
	}
	c.Countries, c.Currencies = nil, nil
	for _, s := range a.served {
		c.Schemes = append(c.Schemes, s.Code)
		c.Countries = append(c.Countries, s.Country)
		c.Currencies = append(c.Currencies, s.Currencies...)
	}
	slices.Sort(c.Countries)
	slices.Sort(c.Currencies)
	c.Countries, c.Currencies = slices.Compact(c.Countries), slices.Compact(c.Currencies)
	return c
}

package engine

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

var ctx = context.Background()

// world fakes the other services. Payments go from KE (KES) to ET (ETB) on
// "there" and back on "back", with netting; "gross" is KE to ET without.
type world struct {
	t         *testing.T
	db        *gorm.DB
	e         *Engine
	at        time.Time
	due       []Due
	told      map[uuid.UUID]string // payment → partner
	tellErr   error
	outcomes  map[uuid.UUID]Outcome
	balances  map[string]int64
	balErr    error
	countries map[string]Country
	expected  map[uuid.UUID][]time.Time
	trades    []Trade
	bookErr   error
	testToo   bool // TEST has the same payments
}

func (w *world) SettlementsDue(_ context.Context, env string, after uuid.UUID, limit int) ([]Due, error) {
	if env != Live && !w.testToo {
		return nil, nil
	}
	var out []Due
	for _, d := range w.due {
		if _, done := w.told[d.PaymentID]; !done && d.PaymentID.String() > after.String() && len(out) < limit {
			out = append(out, d)
		}
	}
	return out, nil
}
func (w *world) CompleteSettlement(_ context.Context, id uuid.UUID, partner, _ string) error {
	if w.tellErr == nil {
		w.told[id] = partner
	}
	return w.tellErr
}
func (w *world) Outcomes(_ context.Context, ids []uuid.UUID) ([]Outcome, error) {
	var out []Outcome
	for _, id := range ids {
		if o, ok := w.outcomes[id]; ok {
			out = append(out, o)
		}
	}
	return out, nil
}
func (w *world) Corridors(context.Context) (map[string]Corridor, error) {
	return map[string]Corridor{
		"there": {SrcCountry: "KE", DstCountry: "ET", PayoutProvider: "telebirr", Netting: true},
		"back":  {SrcCountry: "ET", DstCountry: "KE", PayoutProvider: "mpesa", Netting: true},
		"gross": {SrcCountry: "KE", DstCountry: "ET", PayoutProvider: "telebirr"},
	}, nil
}
func (w *world) Countries(context.Context) (map[string]Country, error) { return w.countries, nil }
func (w *world) ExpectSettlement(_ context.Context, id uuid.UUID, at time.Time) error {
	w.expected[id] = append(w.expected[id], at)
	return nil
}
func (w *world) Balances(_ context.Context, partner, _ string) (map[string]int64, error) {
	if partner == "silent" {
		return nil, ErrNoBalance
	}
	return w.balances, w.balErr
}
func (w *world) RecordTrade(_ context.Context, t Trade) error {
	if w.bookErr == nil {
		w.trades = append(w.trades, t)
	}
	return w.bookErr
}

func newWorld(t *testing.T) *world {
	db, err := gorm.Open(sqlite.Open("file:"+uuid.NewString()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, Migrate(db))
	w := &world{t: t, db: db, at: time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC), told: map[uuid.UUID]string{}, outcomes: map[uuid.UUID]Outcome{}, balances: map[string]int64{}}
	w.expected = map[uuid.UUID][]time.Time{}
	always := map[time.Weekday]bool{0: true, 1: true, 2: true, 3: true, 4: true, 5: true, 6: true}
	w.countries = map[string]Country{"KE": {Zone: time.UTC, Days: always}, "ET": {Zone: time.UTC, Days: always}}
	cfg, err := ConfigFromEnv(func(string) string { return "" })
	require.NoError(t, err)
	w.e = New(db, cfg, w, w, w, w)
	w.e.SetClock(func() time.Time { return w.at })
	return w
}

func (w *world) pool(country, currency, partner string, balance int64) *PoolView {
	w.t.Helper()
	w.balances[currency] = balance
	v, err := w.e.SavePool(ctx, Pool{Environment: Live, Country: country, Currency: currency, Partner: partner, Enabled: true})
	require.NoError(w.t, err)
	return v
}

func (w *world) pay(corridor string, src, dst int64) uuid.UUID {
	d := Due{PaymentID: uuid.Must(uuid.NewV7()), CorridorID: corridor, SourceCurrency: "KES", SourceAmount: src, TargetCurrency: "ETB", TargetAmount: dst}
	if corridor == "back" {
		d.SourceCurrency, d.TargetCurrency = "ETB", "KES"
	}
	w.due = append(w.due, d)
	return d.PaymentID
}

func (w *world) instructions() []Instruction {
	w.t.Helper()
	list, err := w.e.ListInstructions(ctx, Live, "", 100)
	require.NoError(w.t, err)
	return list
}

func TestCover_PaysOnlyWhatThePoolHas(t *testing.T) {
	w := newWorld(t)
	p := w.pool("ET", "ETB", "telebirr", 1000)
	first, big, small := w.pay("there", 1, 600), w.pay("there", 1, 500), w.pay("there", 1, 300)
	w.e.RunCover(ctx)
	w.e.RunCover(ctx) // repeating changes nothing
	require.Equal(t, map[uuid.UUID]string{first: "telebirr", small: "telebirr"}, w.told, "the big one waits, and does not hold up the others")
	v, _ := w.e.pool(ctx, p.ID)
	require.Equal(t, []int64{900, 100}, []int64{v.Committed, v.Available})

	// Paid out at 12:01; the balance is still the one of 12:00, so the money stays deducted.
	w.at = w.at.Add(time.Minute)
	paid := w.at
	w.outcomes[first] = Outcome{PaymentID: first, PaidAt: &paid}
	w.e.RunCover(ctx)
	v, _ = w.e.pool(ctx, p.ID)
	require.Equal(t, int64(100), v.Available)

	// At 12:02 the partner reports 400: the payout is in it now.
	w.at, w.balances["ETB"] = w.at.Add(time.Minute), 400
	w.e.RefreshBalances(ctx)
	v, _ = w.e.pool(ctx, p.ID)
	require.Equal(t, []int64{300, 100}, []int64{v.Committed, v.Available})

	// More money arrives: the waiting payment is covered.
	waiting, err := w.e.ListWaiting(ctx, Live)
	require.NoError(t, err)
	require.Equal(t, []int64{500, 1}, []int64{waiting[0].Amount, waiting[0].Payments})
	w.balances["ETB"] = 900
	w.e.RefreshBalances(ctx)
	w.e.RunCover(ctx)
	require.Contains(t, w.told, big)
}

func TestCover_ReturnedPaymentFreesThePool(t *testing.T) {
	w := newWorld(t)
	p := w.pool("ET", "ETB", "telebirr", 500)
	id := w.pay("there", 1, 500)
	w.e.RunCover(ctx)
	w.outcomes[id] = Outcome{PaymentID: id, Returned: true}
	w.e.RunCover(ctx)
	v, _ := w.e.pool(ctx, p.ID)
	require.Equal(t, int64(500), v.Available)
}

func TestCover_FailsClosed(t *testing.T) {
	w := newWorld(t)
	id := w.pay("there", 1, 100)
	w.e.RunCover(ctx)
	require.Empty(t, w.told, "LIVE without a pool waits")

	w.pool("ET", "ETB", "telebirr", 1000)
	w.at, w.balErr = w.at.Add(25*time.Hour), errors.New("partner down")
	w.e.RefreshBalances(ctx)
	w.e.RunCover(ctx)
	require.Empty(t, w.told, "a balance of yesterday pays nothing")

	w.balErr = nil
	w.e.RefreshBalances(ctx)
	w.tellErr = errors.New("payment-service down")
	w.e.RunCover(ctx)
	require.Empty(t, w.told)
	w.tellErr = nil
	w.e.RunCover(ctx)
	require.Equal(t, "telebirr", w.told[id], "told once it answers")

	_, err := w.e.SavePool(ctx, Pool{Environment: Live, Country: "ET", Currency: "ETB", Partner: "telebirr"})
	require.NoError(t, err)
	w.pay("there", 1, 1)
	w.e.RunCover(ctx)
	require.Len(t, w.told, 1, "a pool that is switched off pays nothing")
}

func TestCover_PrefersTheCorridorsPartner(t *testing.T) {
	w := newWorld(t)
	w.pool("ET", "ETB", "richbank", 1000)
	w.pool("ET", "ETB", "telebirr", 1000)
	a, b := w.pay("there", 1, 900), w.pay("there", 1, 900)
	w.e.RunCover(ctx)
	require.Equal(t, map[uuid.UUID]string{a: "telebirr", b: "richbank"}, w.told)
}

func TestCover_TestMoneyNeedsNoPool(t *testing.T) {
	w := newWorld(t)
	w.testToo = true
	id := w.pay("there", 1, 100)
	require.NoError(t, w.e.intake(ctx, Test))
	require.NoError(t, w.e.coverWaiting(ctx, Test))
	require.NoError(t, w.e.tellSettled(ctx))
	require.Equal(t, map[uuid.UUID]string{id: ""}, w.told)
}

func TestNetting_MovesOnlyTheRest(t *testing.T) {
	w := newWorld(t)
	// KE→ET: 3000 KES for 3600 ETB. ET→KE: 1200 ETB for 900 KES. Left: 2100 KES over, 2400 ETB missing.
	w.pay("there", 2000, 2400)
	w.pay("there", 1000, 1200)
	w.pay("back", 1200, 900)
	w.e.RunCover(ctx)
	w.e.RunNetting(ctx)
	w.e.RunNetting(ctx) // each payment is netted once
	list := w.instructions()
	require.Len(t, list, 1)
	i := list[0]
	require.Equal(t, []any{"KE", "KES", int64(2100), "ET", "ETB", int64(2400), int64(3), RouteHold, StatusOpen},
		[]any{i.FromCountry, i.FromCurrency, i.FromAmount, i.ToCountry, i.ToCurrency, i.ToAmount, i.Payments, i.Route, i.Status})
}

func TestNetting_DirectionsThatCancelOut(t *testing.T) {
	w := newWorld(t)
	w.pay("there", 1000, 1200)
	w.pay("back", 1300, 990) // each end keeps a little: the margins
	w.e.RunCover(ctx)
	w.e.RunNetting(ctx)
	require.Empty(t, w.instructions())
}

func TestNetting_WithoutItEachDirectionIsItsOwn(t *testing.T) {
	w := newWorld(t)
	w.pay("gross", 1000, 1200)
	w.pay("back", 1200, 900)
	w.e.RunCover(ctx)
	w.e.RunNetting(ctx)
	require.Len(t, w.instructions(), 2)
}

// A payment that went back to its payer moves no money, or takes its part back.
func TestNetting_ReturnedPayments(t *testing.T) {
	w := newWorld(t)
	w.pool("ET", "ETB", "telebirr", 10000)
	early, late := w.pay("there", 1000, 1200), w.pay("there", 500, 600)
	w.e.RunCover(ctx)
	w.outcomes[early] = Outcome{PaymentID: early, Returned: true}
	w.e.RunCover(ctx)
	w.e.RunNetting(ctx)
	require.Len(t, w.instructions(), 1)
	require.Equal(t, int64(500), w.instructions()[0].FromAmount, "returned before the cycle")

	w.outcomes[late] = Outcome{PaymentID: late, Returned: true}
	w.e.RunCover(ctx)
	w.pay("there", 800, 960)
	w.e.RunCover(ctx)
	w.e.RunNetting(ctx)
	require.Equal(t, []int64{300, 360}, []int64{w.instructions()[0].FromAmount, w.instructions()[0].ToAmount}, "800 less the 500 that went back")
}

func TestInstruction_Route(t *testing.T) {
	w := newWorld(t)
	route := func(env string) string { return w.e.route(env, w.countries, "KE", "ET") }
	require.Equal(t, RouteHold, route(Live))
	w.e.SetBank(Live, RouteBank, Bank{})
	require.Equal(t, RouteBank, route(Live))
	w.papssLive("KE")
	w.e.SetBank(Live, RoutePapss, Bank{})
	require.Equal(t, RouteBank, route(Live), "both countries have to be live on PAPSS")
	w.papssLive("KE", "ET")
	require.Equal(t, RoutePapss, route(Live))
	require.Equal(t, RouteHold, route(Test), "a LIVE bank never gets TEST money")
}

func TestResolve(t *testing.T) {
	w := newWorld(t)
	w.pay("there", 1000, 1200)
	w.e.RunCover(ctx)
	w.e.RunNetting(ctx)
	id := w.instructions()[0].ID

	for _, bad := range []Resolution{{ID: id, Confirmed: true, Reference: "B1"}, {ID: id, Confirmed: true, SoldAmount: 1, BoughtAmount: 1}, {ID: id}} {
		_, err := w.e.Resolve(ctx, bad)
		require.ErrorIs(t, err, ErrInvalid)
	}
	_, err := w.e.Resolve(ctx, Resolution{ID: uuid.New(), Reference: "x"})
	require.ErrorIs(t, err, ErrNotFound)

	// Rejected: its payment is in the next cycle.
	_, err = w.e.Resolve(ctx, Resolution{ID: id, Reference: "bank said no", Actor: "admin-1"})
	require.NoError(t, err)
	require.Empty(t, w.trades)
	w.e.RunNetting(ctx)
	require.Len(t, w.instructions(), 2)
	id = w.instructions()[0].ID
	require.Equal(t, int64(1000), w.instructions()[0].FromAmount)

	// The ledger has to book it, or it stays open.
	done := Resolution{ID: id, Confirmed: true, Reference: " B2 ", SoldAmount: 1000, BoughtAmount: 1190, Actor: "admin-1"}
	w.bookErr = errors.New("ledger down")
	_, err = w.e.Resolve(ctx, done)
	require.Error(t, err)
	require.Equal(t, StatusOpen, w.instructions()[0].Status)
	w.bookErr = nil
	i, err := w.e.Resolve(ctx, done)
	require.NoError(t, err)
	require.Equal(t, StatusConfirmed, i.Status)
	require.Equal(t, []Trade{{ID: id, Environment: Live, SoldCurrency: "KES", SoldAmount: 1000, BoughtCurrency: "ETB", BoughtAmount: 1190, BankReference: "B2"}}, w.trades)
	_, err = w.e.Resolve(ctx, done)
	require.ErrorIs(t, err, ErrAlreadyResolved)
	w.e.RunNetting(ctx)
	require.Len(t, w.instructions(), 2)
}

func TestPools(t *testing.T) {
	w := newWorld(t)
	ok := Pool{Environment: Live, Country: "et", Currency: "etb", Partner: " Telebirr ", MinBalance: 100, TargetBalance: 500, MaxBalance: 900, Enabled: true}
	state := func(balance int64) string {
		w.balances["ETB"] = balance
		v, err := w.e.SavePool(ctx, ok)
		require.NoError(t, err)
		return v.State
	}
	require.Equal(t, []string{PoolLow, PoolOK, PoolHigh}, []string{state(99), state(100), state(901)})
	list, err := w.e.ListPools(ctx, Live)
	require.NoError(t, err)
	require.Len(t, list, 1, "the same place and partner is one pool")
	require.Equal(t, "telebirr", list[0].Partner)

	for name, change := range map[string]func(*Pool){
		"environment": func(p *Pool) { p.Environment = "" }, "country": func(p *Pool) { p.Country = "Ethiopia" }, "currency": func(p *Pool) { p.Currency = "ZZZ" },
		"partner": func(p *Pool) { p.Partner = "a b" }, "target below min": func(p *Pool) { p.TargetBalance = 99 }, "max below target": func(p *Pool) { p.MaxBalance = 499 },
		"negative": func(p *Pool) { p.MinBalance = -1 },
	} {
		bad := ok
		change(&bad)
		_, err := w.e.SavePool(ctx, bad)
		require.ErrorIs(t, err, ErrInvalid, name)
	}

	// Only a partner that does not report its balance is entered by hand.
	_, err = w.e.RecordBalance(ctx, list[0].ID, 1, "admin-1")
	require.ErrorIs(t, err, ErrReportsBalance)
	v, err := w.e.SavePool(ctx, Pool{Environment: Live, Country: "ET", Currency: "ETB", Partner: "silent", Enabled: true})
	require.NoError(t, err)
	require.Equal(t, PoolStale, v.State)
	v, err = w.e.RecordBalance(ctx, v.ID, 700, "admin-1")
	require.NoError(t, err)
	require.Equal(t, []any{PoolOK, int64(700)}, []any{v.State, v.Available})
	_, err = w.e.RecordBalance(ctx, uuid.New(), 1, "admin-1")
	require.ErrorIs(t, err, ErrPoolNotFound)
}

package engine

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"payment-gateway/reconciliation-service/internal/statement"
)

var account = Key{Test, "MPESA", "KES"}

// world is every other service.
type world struct {
	t         *testing.T
	e         *Engine
	now       time.Time
	movements []Reported
	book      map[string]int64 // by group, of this account
	seen      map[string]bool
	lines     *statement.Statement
	told      []Done
	day       int
}

func (w *world) Name() string { return "all" }

func (w *world) Movements(_ context.Context, env, after, _ string, _ int) ([]Reported, error) {
	var out []Reported
	for i := range w.movements {
		w.movements[i].ChangedAt = fmt.Sprintf("%06d", i+1)
		if env == Test && w.movements[i].ChangedAt > after {
			out = append(out, w.movements[i])
		}
	}
	return out, nil
}

func (w *world) Post(_ context.Context, entries []Entry) error {
	for _, e := range entries {
		if !w.seen[e.ID] {
			w.seen[e.ID] = true
			w.book[e.Debit] -= e.Amount
			w.book[e.Credit] += e.Amount
		}
	}
	return nil
}

// What we have is on the debit side.
func (w *world) Balance(context.Context, Key) (int64, error) { return -w.book[groupPartner], nil }

func (w *world) Code(_ context.Context, ref string) (string, error) { return ref, nil }

func (w *world) Statement(_ context.Context, _ Key, _, _ time.Time) (*statement.Statement, error) {
	if w.lines == nil {
		return nil, ErrNoPull
	}
	return w.lines, nil
}

func (w *world) MarkReconciled(_ context.Context, list []Done) error {
	w.told = append(w.told, list...)
	return nil
}

func newWorld(t *testing.T) *world {
	db, err := gorm.Open(sqlite.Open("file:"+uuid.NewString()+"?mode=memory&cache=shared"), &gorm.Config{Logger: logger.Discard})
	require.NoError(t, err)
	require.NoError(t, Migrate(db))
	w := &world{t: t, now: time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC), book: map[string]int64{}, seen: map[string]bool{}}
	w.e = New(db, Config{Every: time.Minute, LateAfter: 24 * time.Hour}, []Source{w}, w, w, w)
	w.e.now = func() time.Time { return w.now }
	return w
}

func (w *world) moved(kind, payment string, out bool, amount int64, change ...func(*Reported)) {
	r := Reported{SourceID: payment, References: []string{payment + "-" + kind}, Movement: Movement{ID: kind + ":" + payment, Kind: kind, PaymentID: payment,
		Partner: account.Partner, Currency: account.Currency, Out: out, Amount: amount, At: w.now}}
	for _, c := range change {
		c(&r)
	}
	w.movements = append(w.movements, r)
}

func line(ref string, out bool, amount, fee int64) statement.Line {
	return statement.Line{References: []string{ref}, Out: out, Amount: amount, Fee: fee, HasFee: true}
}

// statement loads the statement of the next day. The clock is at noon of the day after.
func (w *world) statement(closing *int64, lines ...statement.Line) *Statement {
	w.t.Helper()
	from := time.Date(2026, 12, 1+w.day, 0, 0, 0, 0, time.UTC)
	for i := range lines {
		lines[i].At = from.Add(12 * time.Hour)
	}
	w.day++
	w.now = from.Add(36 * time.Hour)
	st := &statement.Statement{From: from, To: from.AddDate(0, 0, 1), Closing: closing, Lines: lines}
	if w.day == 1 {
		st.Opening = new(int64)
	}
	require.NoError(w.t, w.e.ensure(w.e.db, account))
	out, err := w.e.load(context.Background(), account, st, false, Statement{Source: SourceFile, ActorID: "a"})
	require.NoError(w.t, err)
	a := w.account()
	assert.Equal(w.t, a.Opening+a.Net, -w.book[groupPartner], "the ledger has what the statements add up to")
	return out
}

func (w *world) account() AccountView {
	w.t.Helper()
	all, err := w.e.Accounts(context.Background(), Test)
	require.NoError(w.t, err)
	require.Len(w.t, all, 1)
	return all[0]
}

func (w *world) open() []Break {
	w.t.Helper()
	list, _, err := w.e.Breaks(context.Background(), BreakQuery{Environment: Test, Status: StatusWaiting, Limit: 100})
	require.NoError(w.t, err)
	return list
}

func (w *world) only(kind string) Break {
	w.t.Helper()
	list := w.open()
	require.Len(w.t, list, 1)
	require.Equal(w.t, kind, list[0].Kind)
	return list[0]
}

func (w *world) decide(b Break, decision string, actors ...string) {
	w.t.Helper()
	for _, a := range actors {
		_, err := w.e.Decide(context.Background(), b.ID, decision, "because of it", a)
		require.NoError(w.t, err)
	}
}

func ptr(v int64) *int64 { return &v }

func TestEveryLegIsConfirmedThenThePaymentIsReconciled(t *testing.T) {
	w := newWorld(t)
	abroad := func(r *Reported) { r.CorridorID = "ke-et" }
	w.moved(Collection, "p", false, 10000, abroad)
	s := w.statement(ptr(9800), line("p-COLLECTION", false, 10000, 200))
	assert.Equal(t, 1, s.Matched)
	assert.Empty(t, w.told, "the payout is not confirmed")

	w.moved(Payout, "p", true, 9000, abroad)
	w.statement(ptr(700), line("p-PAYOUT", true, 9000, 100))
	assert.Empty(t, w.told, "the settlement is not either")
	w.moved(Settlement, "p", true, 9000, abroad)
	w.e.Run(context.Background())
	require.Len(t, w.told, 1)
	assert.ElementsMatch(t, []LegCost{{Collection, 200, "KES"}, {Payout, 100, "KES"}}, w.told[0].Costs)
	assert.Empty(t, w.open())
	assert.Equal(t, map[string]int64{groupPartner: -700, groupReceivable: 10000, groupPayouts: -9000, groupCost: -300}, w.book)
	w.e.Run(context.Background())
	assert.Len(t, w.told, 1, "once")

	rows, err := w.e.Proof(context.Background(), Test, w.now.AddDate(0, 0, -10), w.now)
	require.NoError(t, err)
	assert.Equal(t, []ProofRow{{Day: "2026-12-01", CorridorID: "ke-et", Payments: 1, Reconciled: 1, Clean: 1}}, rows)
}

func TestAnAmountThatIsShortIsWrittenOffByTwo(t *testing.T) {
	w := newWorld(t)
	w.moved(Collection, "p", false, 10000)
	w.statement(nil, line("p-COLLECTION", false, 9900, 0))
	b := w.only(AmountMismatch)
	assert.Equal(t, int64(10000), b.Ours)
	assert.Equal(t, int64(9900), b.Theirs)

	w.decide(b, Cost, "one")
	_, err := w.e.Decide(context.Background(), b.ID, Cost, "because of it", "one")
	assert.ErrorIs(t, err, ErrSameOne)
	assert.Empty(t, w.told)
	w.decide(b, Cost, "two")
	assert.Len(t, w.told, 1)
	assert.Equal(t, int64(10000), w.book[groupReceivable], "all of it is accounted for")
	assert.Equal(t, int64(-100), w.book[groupCost])
	_, err = w.e.Decide(context.Background(), b.ID, Accept, "because of it", "two")
	assert.ErrorIs(t, err, ErrDecided)
}

func TestAMissingMovement(t *testing.T) {
	for name, then := range map[string]struct {
		decide bool
		amount int64
	}{"comes late": {false, 10000}, "comes after it was written off": {true, 10000}, "and only some of it": {true, 4000}} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			w.moved(Collection, "p", false, 10000)
			w.statement(nil)
			assert.Empty(t, w.open(), "it is not late yet")
			w.statement(nil)
			b := w.only(MissingAtPartner)
			if then.decide {
				w.decide(b, Cost, "one", "two")
				assert.Equal(t, int64(-10000), w.book[groupCost])
			}
			w.statement(nil, line("p-COLLECTION", false, then.amount, 0))
			assert.Empty(t, w.open())
			assert.Equal(t, int64(10000), w.book[groupReceivable])
			assert.Equal(t, then.amount-10000, w.book[groupCost])
			assert.Len(t, w.told, 1)
		})
	}
}

func TestALineWeDoNotKnow(t *testing.T) {
	w := newWorld(t)
	w.statement(nil, line("p-COLLECTION", false, 10000, 0), line("topup", true, 500, 0))
	require.Len(t, w.open(), 2)
	assert.Equal(t, int64(9500), w.book[groupSuspense])

	w.moved(Collection, "p", false, 10000)
	w.e.Run(context.Background())
	b := w.only(UnknownHere)
	assert.Equal(t, "topup", b.Reference)
	assert.Equal(t, int64(10000), w.book[groupReceivable])
	assert.Len(t, w.told, 1)

	w.decide(b, Float, "one", "two")
	assert.Zero(t, w.book[groupSuspense])
	assert.Equal(t, int64(-500), w.book[groupFloat])
}

func TestBookedTwiceAndBookedThoughItFailed(t *testing.T) {
	w := newWorld(t)
	w.moved(Collection, "p", false, 10000)
	w.moved(Payout, "q", true, 700, func(r *Reported) { r.Failed = true })
	w.statement(nil, line("p-COLLECTION", false, 10000, 0), line("p-COLLECTION", false, 10000, 0), line("q-PAYOUT", true, 700, 0))
	list := w.open()
	require.Len(t, list, 2)
	assert.ElementsMatch(t, []string{Duplicate, StatusMismatch}, []string{list[0].Kind, list[1].Kind})
	assert.Empty(t, w.told, "a break about it is open")
	for _, b := range list {
		w.decide(b, Accept, "one")
	}
	assert.Len(t, w.told, 1)
	assert.Equal(t, int64(9300), w.book[groupSuspense], "the partner puts it right")
}

func TestAReferenceInAnotherAccountIsPointedOut(t *testing.T) {
	w := newWorld(t)
	w.moved(Collection, "p", false, 10000, func(r *Reported) { r.Currency = "USD" })
	require.NoError(t, w.e.Sync(context.Background()))
	require.NoError(t, w.e.ensure(w.e.db, account))
	day := w.now.Truncate(24 * time.Hour)
	_, err := w.e.load(context.Background(), account, &statement.Statement{From: day, To: day.AddDate(0, 0, 1), Lines: []statement.Line{line("p-COLLECTION", false, 10000, 0)}}, false, Statement{Source: SourceFile})
	require.NoError(t, err)
	b := w.only(UnknownHere)
	assert.Equal(t, "p", b.PaymentID)
	assert.Contains(t, b.Summary, "USD")
}

func TestABalanceThatDoesNotAddUp(t *testing.T) {
	w := newWorld(t)
	w.moved(Collection, "p", false, 10000)
	w.statement(ptr(10000), line("p-COLLECTION", false, 10000, 0))
	w.day++ // the second day's statement is missing
	w.statement(ptr(9700))
	b := w.only(Balance)
	assert.Equal(t, int64(10000), b.Ours)

	now := w.now
	w.day = 1
	w.statement(nil, line("rent", true, 300, 0))
	w.now = now
	assert.Equal(t, "rent", w.only(UnknownHere).Reference, "the balances add up again")

	w.day = 3
	w.statement(ptr(9600))
	list := w.open()
	require.Len(t, list, 2)
	w.decide(list[1], Accept, "one")
	w.statement(ptr(9600))
	assert.Len(t, w.open(), 1, "a difference that was accepted is not new")
	w.statement(ptr(9500))
	assert.Len(t, w.open(), 2, "another one is")
}

func TestTheOpeningBalanceComesWithTheFirstStatementThatGivesOne(t *testing.T) {
	w := newWorld(t)
	w.day, w.now = 1, w.now.AddDate(0, 0, 2) // no opening balance in this one
	w.statement(nil, line("topup", false, 500, 0))
	assert.Zero(t, w.account().Opening)
	w.statement(ptr(900), line("rent", true, 100, 0))
	assert.Equal(t, int64(500), w.account().Opening)
	assert.Equal(t, int64(900), *w.account().Ledger)
	for _, b := range w.open() {
		assert.Equal(t, UnknownHere, b.Kind)
	}
}

func TestWhichStatementsAreRefused(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	csv := []byte("reference,amount,date\nx,1,2026-12-01\n")
	f := File{Key: account, Content: csv, Opening: "5.00", Closing: "5.00", Actor: "a"}
	s, err := w.e.Load(ctx, f)
	require.NoError(t, err)
	assert.Equal(t, int64(500), *s.Closing)
	assert.Equal(t, int64(-100), s.Difference, "both balances were given")

	_, err = w.e.Load(ctx, f)
	assert.ErrorIs(t, err, ErrCovered)
	f.Content = []byte("reference,amount,date\nx,1,2026-11-01\n")
	_, err = w.e.Load(ctx, f)
	assert.ErrorIs(t, err, ErrInvalid, "before the first one")
	f.Content, f.Opening = []byte("reference,amount,date\nx,1,2026-12-02\n"), "5,00"
	_, err = w.e.Load(ctx, f)
	assert.ErrorIs(t, err, ErrInvalid)
	f.Actor = ""
	_, err = w.e.Load(ctx, f)
	assert.ErrorIs(t, err, ErrInvalid)
	f.Actor, f.Environment = "a", "PROD"
	_, err = w.e.Load(ctx, f)
	assert.ErrorIs(t, err, ErrInvalid)
}

func TestStatementsAreFetchedOnceADay(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	w.moved(Collection, "p", false, 10000)
	require.NoError(t, w.e.Sync(ctx))
	w.now = w.now.AddDate(0, 0, 1)
	w.lines = &statement.Statement{Opening: ptr(0), Closing: ptr(10000), Lines: []statement.Line{line("p-COLLECTION", false, 10000, 0)}}
	w.e.PullDue(ctx)
	w.e.PullDue(ctx)
	list, err := w.e.Statements(ctx, Test, "", "", 10)
	require.NoError(t, err)
	require.Len(t, list, 1)
	assert.Equal(t, SourceAPI, list[0].Source)
	assert.Equal(t, 1, list[0].Matched)
	assert.True(t, w.account().Pull)

	w.lines, w.now = nil, w.now.AddDate(0, 0, 1)
	w.e.PullDue(ctx)
	assert.False(t, w.account().Pull, "the partner has none to fetch")
}

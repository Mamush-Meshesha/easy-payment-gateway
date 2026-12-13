// Package engine compares what our services say happened to money with what the
// partners' statements say, books the statements in the ledger, and keeps the
// differences until somebody has explained them.
package engine

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"payment-gateway/reconciliation-service/internal/statement"
)

type Config struct {
	Every     time.Duration // how often movements are read and work is finished
	LateAfter time.Duration // for accounts that have no time of their own
}

// Reported is a movement as a service tells it.
type Reported struct {
	Movement
	References []string
	ChangedAt  string
	SourceID   string
}

// Source is a service with movements.
type Source interface {
	Name() string
	Movements(ctx context.Context, environment, after, afterID string, limit int) ([]Reported, error)
}

type Ledger interface {
	Post(ctx context.Context, entries []Entry) error
	Balance(ctx context.Context, k Key) (int64, error)
}

type Partners interface {
	// Code is the partner's code, by its code or ID.
	Code(ctx context.Context, ref string) (string, error)
	// Statement asks the partner's API; ErrNoPull when it has none.
	Statement(ctx context.Context, k Key, from, to time.Time) (*statement.Statement, error)
}

// Done is a reconciled payment, with what the statements say its legs cost.
type Done struct {
	PaymentID string
	At        time.Time
	Costs     []LegCost
}

type LegCost struct {
	Leg      string
	Amount   int64
	Currency string
}

type Payments interface {
	MarkReconciled(ctx context.Context, payments []Done) error
}

type Engine struct {
	db       *gorm.DB
	cfg      Config
	sources  []Source
	ledger   Ledger
	partners Partners
	payments Payments
	now      func() time.Time
}

func New(db *gorm.DB, cfg Config, sources []Source, l Ledger, p Partners, pay Payments) *Engine {
	return &Engine{db: db, cfg: cfg, sources: sources, ledger: l, partners: p, payments: pay, now: time.Now}
}

func (k Key) valid() error {
	if k.Environment != Live && k.Environment != Test {
		return fmt.Errorf("%w: the environment is TEST or LIVE", ErrInvalid)
	}
	if k.Partner == "" || len(k.Partner) > 50 || len(k.Currency) != 3 || strings.ToUpper(k.Currency) != k.Currency {
		return fmt.Errorf("%w: the partner and a currency code are required", ErrInvalid)
	}
	return nil
}

func (k Key) of(db *gorm.DB) *gorm.DB {
	return db.Where("environment = ? AND partner = ? AND currency = ?", k.Environment, k.Partner, k.Currency)
}

// lock gives the caller the account until its transaction ends.
func lock(tx *gorm.DB, k Key) (*Account, error) {
	var a Account
	err := k.of(tx.Clauses(clause.Locking{Strength: "UPDATE"})).Take(&a).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, fmt.Errorf("%w: account", ErrNotFound)
	}
	return &a, err
}

// ensure creates the account when it is new. Its statements are fetched until
// the partner turns out to have none.
func (e *Engine) ensure(db *gorm.DB, k Key) error {
	return db.Clauses(clause.OnConflict{DoNothing: true}).
		Create(&Account{Key: k, LateAfterHours: int(e.cfg.LateAfter / time.Hour), Pull: true}).Error
}

// Start reads movements and finishes work every now and then, and fetches
// statements once a day, until ctx ends.
func (e *Engine) Start(ctx context.Context) {
	go every(ctx, e.cfg.Every, e.Run)
	go every(ctx, time.Hour, e.PullDue)
}

func every(ctx context.Context, interval time.Duration, run func(context.Context)) {
	run(ctx)
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			run(ctx)
		}
	}
}

// Run does everything that is waiting. It may run twice at once: every step is
// harmless to repeat.
func (e *Engine) Run(ctx context.Context) {
	if err := e.Sync(ctx); err != nil {
		log.Printf("[ERROR] reconciliation: movements: %v", err)
	}
	e.finish(ctx)
}

// finish brings other services up to date. What fails is tried again next time.
func (e *Engine) finish(ctx context.Context) {
	if err := e.post(ctx); err != nil {
		log.Printf("[ERROR] reconciliation: ledger: %v", err)
	}
	if err := e.tell(ctx); err != nil {
		log.Printf("[ERROR] reconciliation: payments: %v", err)
	}
}

// post sends entries to the ledger, oldest first, then compares the balances.
func (e *Engine) post(ctx context.Context) error {
	const batch = 200
	touched := map[Key]bool{}
	for {
		var due []Entry
		if err := e.db.WithContext(ctx).Where("NOT posted").Order("created_at, id").Limit(batch).Find(&due).Error; err != nil {
			return err
		}
		if len(due) == 0 {
			break
		}
		if err := e.ledger.Post(ctx, due); err != nil {
			return err
		}
		ids := make([]string, len(due))
		for i, d := range due {
			ids[i] = d.ID
			touched[Key{d.Environment, d.Partner, d.Currency}] = true
		}
		if err := e.db.WithContext(ctx).Model(&Entry{}).Where("id IN ?", ids).Update("posted", true).Error; err != nil {
			return err
		}
	}
	for k := range touched {
		balance, err := e.ledger.Balance(ctx, k)
		if err != nil {
			return err
		}
		if err := e.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			a, err := lock(tx, k)
			if err != nil {
				return err
			}
			if book := a.Opening + a.Net; book != balance {
				log.Printf("[ALERT] reconciliation: %s %s %s: the ledger has %d, the statements add up to %d", k.Environment, k.Partner, k.Currency, balance, book)
			}
			return k.of(tx.Model(&Account{})).UpdateColumn("ledger", balance).Error
		}); err != nil {
			return err
		}
	}
	return nil
}

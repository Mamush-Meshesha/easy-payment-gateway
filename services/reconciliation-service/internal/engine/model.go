package engine

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	gomigrate "payment-gateway/go-migrate"
	"payment-gateway/reconciliation-service/migrations"
)

const (
	Live = "LIVE"
	Test = "TEST"
)

var Environments = []string{Live, Test}

var (
	ErrInvalid  = errors.New("invalid request")
	ErrNotFound = errors.New("not found")
	ErrCovered  = errors.New("a statement for this period is there already")
	ErrDecided  = errors.New("this is decided already")
	ErrSameOne  = errors.New("another person has to confirm it")
	ErrNoPull   = errors.New("this partner has no statements to fetch")
)

// Key is one of our accounts at a partner.
type Key struct {
	Environment string `gorm:"size:4;primaryKey"`
	Partner     string `gorm:"size:50;primaryKey"`
	Currency    string `gorm:"size:3;primaryKey"`
}

// Account is what we know about one, and how its statements are read.
type Account struct {
	Key            `gorm:"embedded"`
	Format         string `gorm:"type:text;not null;default:''"` // JSON, see statement.Format
	LateAfterHours int    `gorm:"not null;default:24"`
	Pull           bool   `gorm:"not null"`

	// Movements before the first statement are not compared.
	StartsAt  *time.Time
	CoveredTo *time.Time
	Opening   int64  `gorm:"not null"`               // before the first statement
	Opened    bool   `gorm:"not null;default:false"` // a statement has said so
	Net       int64  `gorm:"not null"`               // of all lines since
	Closing   *int64 // the last balance the partner gave
	// Ledger is the balance there, read after everything was posted.
	Ledger    *int64
	Problem   string `gorm:"size:300;not null;default:''"`
	UpdatedBy string `gorm:"size:64;not null;default:''"`
	CreatedAt time.Time
	UpdatedAt time.Time
}

func (Account) TableName() string { return "recon_accounts" }

// Kinds of movements. A settlement is our own netting: no partner lists it.
const (
	Collection = "COLLECTION"
	Payout     = "PAYOUT"
	Refund     = "REFUND"
	Return     = "RETURN"
	Transfer   = "TRANSFER"
	Settlement = "SETTLEMENT"
)

// How far a movement is.
const (
	Waiting = "WAITING" // not on a statement yet
	Matched = "MATCHED"
	Broken  = "BROKEN"  // a break about it is open
	Settled = "SETTLED" // its break was resolved
)

// Movement is money one of our services says has moved, or has not.
type Movement struct {
	ID          string `gorm:"size:100;primaryKey"` // kind:id
	Environment string `gorm:"size:4;not null;index:idx_recon_movement_account,priority:1"`
	Partner     string `gorm:"size:50;not null;index:idx_recon_movement_account,priority:2"`
	Currency    string `gorm:"size:3;not null;index:idx_recon_movement_account,priority:3"`
	Kind        string `gorm:"size:20;not null"`
	PaymentID   string `gorm:"size:36;not null;index"`
	CorridorID  string `gorm:"size:36;not null"`
	Out         bool   `gorm:"not null"`
	Amount      int64  `gorm:"not null"`
	Failed      bool   `gorm:"not null"`
	At          time.Time
	State       string     `gorm:"size:10;not null;index:idx_recon_movement_account,priority:4"`
	LineID      *uuid.UUID `gorm:"type:uuid"`
	CreatedAt   time.Time
}

func (Movement) TableName() string { return "recon_movements" }

// Reference finds a movement by what a partner may call it.
type Reference struct {
	Environment string `gorm:"size:4;primaryKey"`
	Partner     string `gorm:"size:50;primaryKey"`
	Reference   string `gorm:"size:255;primaryKey"`
	MovementID  string `gorm:"size:100;not null"`
}

func (Reference) TableName() string { return "recon_references" }

// Cursor is how far a service's movements were read.
type Cursor struct {
	Source      string `gorm:"size:20;primaryKey"`
	Environment string `gorm:"size:4;primaryKey"`
	After       string `gorm:"size:40;not null"`
	AfterID     string `gorm:"size:100;not null"`
}

func (Cursor) TableName() string { return "recon_cursors" }

const (
	SourceFile = "FILE"
	SourceAPI  = "API"
)

type Statement struct {
	ID          uuid.UUID `gorm:"type:uuid;primaryKey"`
	Environment string    `gorm:"size:4;not null;index:idx_recon_statement_account,priority:1"`
	Partner     string    `gorm:"size:50;not null;index:idx_recon_statement_account,priority:2"`
	Currency    string    `gorm:"size:3;not null;index:idx_recon_statement_account,priority:3"`
	Source      string    `gorm:"size:4;not null"`
	FileName    string    `gorm:"size:255;not null"`
	From        time.Time `gorm:"column:starts_at;not null"`
	To          time.Time `gorm:"column:ends_at;not null;index:idx_recon_statement_account,priority:4"`
	Closing     *int64
	Net         int64  `gorm:"not null"` // of its lines
	Difference  int64  `gorm:"not null"` // closing less our book
	Lines       int    `gorm:"not null"`
	Matched     int    `gorm:"not null"`
	ActorID     string `gorm:"size:64;not null"`
	CreatedAt   time.Time
}

func (Statement) TableName() string { return "recon_statements" }

// Line is one booking of a statement.
type Line struct {
	ID          uuid.UUID `gorm:"type:uuid;primaryKey"`
	StatementID uuid.UUID `gorm:"type:uuid;not null;index"`
	References  []string  `gorm:"serializer:json;type:text;not null"`
	Out         bool      `gorm:"not null"`
	Amount      int64     `gorm:"not null"`
	Fee         int64     `gorm:"not null"`
	HasFee      bool      `gorm:"not null"`
	At          time.Time
	Text        string `gorm:"size:500;not null"`
	MovementID  string `gorm:"size:100;not null;index"`
}

func (Line) TableName() string { return "recon_lines" }

// Kinds of breaks.
const (
	MissingAtPartner = "MISSING_AT_PARTNER" // we say it moved, the statements do not
	UnknownHere      = "UNKNOWN_HERE"       // on the statement, and we know nothing of it
	AmountMismatch   = "AMOUNT_MISMATCH"
	StatusMismatch   = "STATUS_MISMATCH" // on the statement, and here it failed
	Duplicate        = "DUPLICATE"       // booked again for the same movement
	Balance          = "BALANCE"         // the balances do not add up
)

const (
	StatusOpen     = "OPEN"
	StatusProposed = "PROPOSED" // one person decided, another has to confirm
	StatusResolved = "RESOLVED"
	StatusWaiting  = "WAITING" // a query: open or proposed
)

// Decisions. ACCEPT posts nothing: the partner puts it right, or it is explained.
const (
	Accept  = "ACCEPT"
	Cost    = "COST"    // the difference is ours: a charge, a loss or a gain
	Float   = "FLOAT"   // we moved our own money
	Arrived = "ARRIVED" // not a decision: the missing side came
)

// Break is a difference somebody has to explain.
type Break struct {
	ID          uuid.UUID  `gorm:"type:uuid;primaryKey"`
	Environment string     `gorm:"size:4;not null;index:idx_recon_break_queue,priority:1"`
	Partner     string     `gorm:"size:50;not null"`
	Currency    string     `gorm:"size:3;not null"`
	Kind        string     `gorm:"size:20;not null"`
	Status      string     `gorm:"size:10;not null;index:idx_recon_break_queue,priority:2"`
	MovementID  string     `gorm:"size:100;not null;index"`
	Movement    string     `gorm:"column:movement_kind;size:20;not null"`
	LineID      *uuid.UUID `gorm:"type:uuid;index"`
	StatementID *uuid.UUID `gorm:"type:uuid;index"`
	PaymentID   string     `gorm:"size:36;not null;index"`
	Reference   string     `gorm:"size:255;not null"`
	Out         bool       `gorm:"not null"`
	Ours        int64      `gorm:"not null"`
	Theirs      int64      `gorm:"not null"`
	Summary     string     `gorm:"size:500;not null"`
	AssigneeID  string     `gorm:"size:64;not null"`
	Proposal    string     `gorm:"size:10;not null"`
	ProposedBy  string     `gorm:"size:64;not null"`
	Resolution  string     `gorm:"size:10;not null"`
	ResolvedBy  string     `gorm:"size:64;not null"`
	OccurredAt  time.Time
	CreatedAt   time.Time
	ClosedAt    *time.Time
}

func (Break) TableName() string { return "recon_breaks" }

const (
	EventOpened   = "OPENED"
	EventAssigned = "ASSIGNED"
	EventNote     = "NOTE"
	EventProposed = "PROPOSED"
	EventDecided  = "DECIDED"
	EventClosed   = "CLOSED"
)

type BreakEvent struct {
	ID      int64     `gorm:"primaryKey"`
	BreakID uuid.UUID `gorm:"type:uuid;not null;index"`
	Kind    string    `gorm:"size:10;not null"`
	ActorID string    `gorm:"size:64;not null"`
	Text    string    `gorm:"type:text;not null"`
	At      time.Time
}

func (BreakEvent) TableName() string { return "recon_break_events" }

// Accounts in the ledger.
const (
	groupPartner    = "PARTNER_BALANCE"
	groupReceivable = "PROVIDER_RECEIVABLE"
	groupPayouts    = "PAYOUTS_CONFIRMED"
	groupFloat      = "TREASURY_FLOAT"
	groupCost       = "PARTNER_COST"
	groupSuspense   = "PARTNER_SUSPENSE"
	groupOpening    = "PARTNER_OPENING"
)

// Entry is what the ledger is to book. It is written with what it is about, and
// posted until the ledger has it.
type Entry struct {
	ID          string `gorm:"size:100;primaryKey"`
	Environment string `gorm:"size:4;not null"`
	Partner     string `gorm:"size:50;not null"`
	Currency    string `gorm:"size:3;not null"`
	Amount      int64  `gorm:"not null"`
	Debit       string `gorm:"size:30;not null"`
	Credit      string `gorm:"size:30;not null"`
	Posted      bool   `gorm:"not null;index"`
	CreatedAt   time.Time
}

func (Entry) TableName() string { return "recon_entries" }

// Payment is how far a payment is with all its movements.
type Payment struct {
	ID           string    `gorm:"size:36;primaryKey"`
	Environment  string    `gorm:"size:4;not null;index:idx_recon_payment_day,priority:1"`
	CorridorID   string    `gorm:"size:36;not null"`
	CollectedAt  time.Time `gorm:"index:idx_recon_payment_day,priority:2"`
	ReconciledAt *time.Time
	Broken       bool `gorm:"not null"` // a break about it is open
	HadBreak     bool `gorm:"not null"`
	Told         bool `gorm:"not null;index"` // payment-service knows that it is reconciled
}

func (Payment) TableName() string { return "recon_payments" }

func Migrate(db *gorm.DB) error {
	if db.Dialector.Name() == "postgres" {
		sqlDB, err := db.DB()
		if err != nil {
			return err
		}
		return gomigrate.Apply(context.Background(), sqlDB, "reconciliation-service", migrations.FS)
	}
	return db.AutoMigrate(&Account{}, &Movement{}, &Reference{}, &Cursor{}, &Statement{}, &Line{}, &Break{}, &BreakEvent{}, &Entry{}, &Payment{})
}

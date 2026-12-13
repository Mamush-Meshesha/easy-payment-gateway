// Package engine keeps money where merchants are paid out.
//
// A collected cross-border payment waits until a pool in the merchant's country
// has the money for it (Cover); then its payout may start. What that takes out of
// one country and puts into another is netted in cycles (Net): payments in both
// directions are set off, and only what is left becomes an instruction to move
// money.
package engine

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
)

const (
	Test = "TEST"
	Live = "LIVE"
)

var Environments = []string{Live, Test}

var (
	ErrInvalid         = errors.New("invalid request")
	ErrPoolNotFound    = errors.New("pool not found")
	ErrReportsBalance  = errors.New("this partner reports its balance itself")
	ErrNotFound        = errors.New("instruction not found")
	ErrWithBank        = errors.New("the bank has this instruction; it can be rejected only after the bank refused it")
	ErrAlreadyResolved = errors.New("the instruction was resolved before")
	// ErrNoBalance: the partner's API does not offer its balance.
	ErrNoBalance = errors.New("the partner does not report its balance")
)

// Pool is money one partner holds for us in one country and currency. Amounts
// are minor units.
type Pool struct {
	ID            uuid.UUID `gorm:"type:uuid;primaryKey"` // derived from the four fields below
	Environment   string    `gorm:"size:4;not null;index:idx_pool_place"`
	Country       string    `gorm:"size:2;not null;index:idx_pool_place"`
	Currency      string    `gorm:"size:3;not null;index:idx_pool_place"`
	Partner       string    `gorm:"size:50;not null"` // provider code
	MinBalance    int64     `gorm:"not null"`
	TargetBalance int64     `gorm:"not null"`
	MaxBalance    int64     `gorm:"not null"` // 0 = no limit
	Enabled       bool      `gorm:"not null"`

	Balance        int64 `gorm:"not null"`
	BalanceAt      *time.Time
	ReportsBalance bool `gorm:"not null"` // the partner's API gives it; else an admin enters it

	UpdatedBy string `gorm:"size:64;not null"`
	UpdatedAt time.Time
}

func (Pool) TableName() string { return "liquidity_pools" }

// PoolID is the same for the same place and partner.
func PoolID(environment, country, currency, partner string) uuid.UUID {
	key := strings.Join([]string{"pool", environment, country, currency, partner}, ".")
	return uuid.NewSHA1(uuid.NameSpaceDNS, []byte(strings.ToLower(key)))
}

// Payment is one cross-border payment from when it waits for money until its
// payout is over. SrcAmount is what there is to exchange, DstAmount what the
// payout needs.
type Payment struct {
	ID          uuid.UUID `gorm:"type:uuid;primaryKey"`
	Environment string    `gorm:"size:4;not null;index:idx_lq_open"`
	SrcCountry  string    `gorm:"size:2;not null"`
	SrcCurrency string    `gorm:"size:3;not null"`
	SrcAmount   int64     `gorm:"not null"`
	DstCountry  string    `gorm:"size:2;not null"`
	DstCurrency string    `gorm:"size:3;not null"`
	DstAmount   int64     `gorm:"not null"`
	Partner     string    `gorm:"size:50;not null"` // the corridor's payout provider: its pool is asked first
	Netting     bool      `gorm:"not null"`         // the corridor sets both directions off

	PoolID    *uuid.UUID `gorm:"type:uuid;index"` // who pays; nil with CoveredAt set: TEST without a pool
	CoveredAt *time.Time
	// ExpectedAt is when money can next come to its country, as payment-service was told.
	ExpectedAt *time.Time
	SettledAt  *time.Time `gorm:"index:idx_lq_open"` // payment-service was told
	// The end: paid out at EndedAt, or returned to the payer.
	EndedAt  *time.Time
	Returned bool `gorm:"not null"`

	InstructionID *uuid.UUID `gorm:"type:uuid;index"`
	NettedAt      *time.Time `gorm:"index"`
	// A payment returned after it was netted is taken back in a later cycle.
	BackInstructionID *uuid.UUID `gorm:"type:uuid;index"`
	BackNettedAt      *time.Time
	CreatedAt         time.Time
}

func (Payment) TableName() string { return "liquidity_payments" }

const (
	StatusOpen      = "OPEN" // not sent: waits for its channel, or for treasury
	StatusSent      = "SENT" // the bank has it; BankStatus says how far it is
	StatusConfirmed = "CONFIRMED"
	StatusRejected  = "REJECTED"

	RoutePapss = "PAPSS"
	RouteBank  = "BANK"
	RouteHold  = "HOLD"
)

// Instruction moves the rest of a netting cycle from one country to another.
type Instruction struct {
	ID           uuid.UUID `gorm:"type:uuid;primaryKey"`
	Environment  string    `gorm:"size:4;not null;index:idx_lq_instr"`
	FromCountry  string    `gorm:"size:2;not null"`
	FromCurrency string    `gorm:"size:3;not null"`
	FromAmount   int64     `gorm:"not null"`
	ToCountry    string    `gorm:"size:2;not null"`
	ToCurrency   string    `gorm:"size:3;not null"`
	ToAmount     int64     `gorm:"not null"`
	Route        string    `gorm:"size:10;not null"`
	Status       string    `gorm:"size:10;not null;index:idx_lq_instr"`
	Payments     int64     `gorm:"not null"`

	// The message the bank got. A new route gets a new one.
	MessageID  string `gorm:"size:35;not null;default:'';index"`
	SentAt     *time.Time
	BankStatus string `gorm:"size:10;not null;default:''"`  // ISO 20022 code, e.g. ACSP, ACSC, RJCT
	BankReason string `gorm:"size:500;not null;default:''"` // why a bank refused it, also after the next one has it
	// SendProblem is why it could not be sent, e.g. a missing bank account.
	SendProblem string `gorm:"size:500;not null;default:''"`
	// SettleAt is when the bank next takes it; nil when it does not wait for that.
	SettleAt *time.Time

	Reference    string `gorm:"size:200;not null"`
	SoldAmount   int64  `gorm:"not null"` // as executed
	BoughtAmount int64  `gorm:"not null"`
	ResolvedBy   string `gorm:"size:64;not null"`
	ResolvedAt   *time.Time
	CreatedAt    time.Time
}

func (Instruction) TableName() string { return "liquidity_instructions" }

// BankAccount is the platform's account in a country: money leaves it for an
// instruction, or arrives on it.
type BankAccount struct {
	Environment string `gorm:"size:4;primaryKey"`
	Country     string `gorm:"size:2;primaryKey"`
	Currency    string `gorm:"size:3;primaryKey"`
	Name        string `gorm:"size:140;not null"` // the account holder
	BIC         string `gorm:"size:11;not null"`
	Account     string `gorm:"size:34;not null"` // IBAN or the bank's own number
	// When the bank takes instructions, HH:MM in the country's time.
	OpensAt   string `gorm:"size:5;not null;default:''"`
	CutOff    string `gorm:"size:5;not null;default:''"`
	UpdatedBy string `gorm:"size:64;not null"`
	UpdatedAt time.Time
}

func (BankAccount) TableName() string { return "liquidity_bank_accounts" }

const (
	Out = "OUT"
	In  = "IN"
)

// Message is a file exchanged with a bank, kept as it was sent or received.
type Message struct {
	ID            uuid.UUID  `gorm:"type:uuid;primaryKey"`
	Environment   string     `gorm:"size:4;not null;uniqueIndex:idx_lq_message"`
	Route         string     `gorm:"size:10;not null;uniqueIndex:idx_lq_message"`
	Direction     string     `gorm:"size:3;not null;uniqueIndex:idx_lq_message"`
	Name          string     `gorm:"size:200;not null;uniqueIndex:idx_lq_message"`
	Kind          string     `gorm:"size:20;not null"` // pacs.009.001.08, pacs.002, …; empty = not readable
	InstructionID *uuid.UUID `gorm:"type:uuid;index"`
	Payload       string     `gorm:"type:text;not null"`
	Note          string     `gorm:"size:500;not null"` // why it changed nothing
	DoneAt        *time.Time `gorm:"index"`             // delivered, or worked in
	CreatedAt     time.Time
}

func (Message) TableName() string { return "liquidity_messages" }

// File is one message on its way to or from a bank.
type File struct {
	Name string
	Data []byte
}

// Channel exchanges files with one bank.
type Channel interface {
	// Send delivers a file. The same name again is the same file: it must not be
	// carried out twice.
	Send(ctx context.Context, f File) error
	// Receive returns the files waiting for us; Done takes one away.
	Receive(ctx context.Context) ([]File, error)
	Done(ctx context.Context, name string) error
}

// Bank is a channel set up for a route.
type Bank struct {
	Channel        Channel
	Kind           string // iso20022.CustomerTransfer or BankTransfer, as the bank wants it
	ClearingSystem string // e.g. PAPSS
}

// Due is a payment that waits for money (payment-service).
type Due struct {
	PaymentID      uuid.UUID
	CorridorID     string
	SourceCurrency string
	SourceAmount   int64
	TargetCurrency string
	TargetAmount   int64
}

// Outcome is what became of a payment's payout.
type Outcome struct {
	PaymentID uuid.UUID
	PaidAt    *time.Time // nil unless paid out
	Returned  bool       // it goes, or went, back to the payer
}

type Payments interface {
	SettlementsDue(ctx context.Context, environment string, after uuid.UUID, limit int) ([]Due, error)
	CompleteSettlement(ctx context.Context, paymentID uuid.UUID, partner, reference string) error
	// ExpectSettlement says when money for a payment that waits can next come.
	ExpectSettlement(ctx context.Context, paymentID uuid.UUID, at time.Time) error
	Outcomes(ctx context.Context, ids []uuid.UUID) ([]Outcome, error)
}

// Corridor is what liquidity needs to know of a route.
type Corridor struct {
	ID             string
	SrcCountry     string
	DstCountry     string
	PayoutProvider string
	Netting        bool
}

type Network interface {
	Corridors(ctx context.Context) (map[string]Corridor, error)
	Countries(ctx context.Context) (map[string]Country, error) // by ISO code
}

type Partners interface {
	// Balances returns a partner's balance per currency; ErrNoBalance when it does not report it.
	Balances(ctx context.Context, partner, environment string) (map[string]int64, error)
}

// Trade is an executed instruction, as the ledger books it.
type Trade struct {
	ID             uuid.UUID
	Environment    string
	SoldCurrency   string
	SoldAmount     int64
	BoughtCurrency string
	BoughtAmount   int64
	BankReference  string
}

type Ledger interface {
	RecordTrade(ctx context.Context, t Trade) error
}

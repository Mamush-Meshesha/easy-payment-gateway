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
	SettledAt *time.Time `gorm:"index:idx_lq_open"` // payment-service was told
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
	StatusOpen      = "OPEN"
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

	Reference    string `gorm:"size:200;not null"`
	SoldAmount   int64  `gorm:"not null"` // as executed
	BoughtAmount int64  `gorm:"not null"`
	ResolvedBy   string `gorm:"size:64;not null"`
	ResolvedAt   *time.Time
	CreatedAt    time.Time
}

func (Instruction) TableName() string { return "liquidity_instructions" }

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
	// PapssLive returns the countries whose central bank is live on PAPSS.
	PapssLive(ctx context.Context) (map[string]bool, error)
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

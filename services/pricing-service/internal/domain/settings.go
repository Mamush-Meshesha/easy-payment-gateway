package domain

import "time"

// Kinds of settings.
const (
	KindCost  = "COST"
	KindShare = "SHARE"
	KindTax   = "TAX"
)

// Setting is one version of a partner cost, a revenue share or a tax. A change
// adds a version and rows are never updated or deleted, so the table is also
// the history.
type Setting struct {
	ID        int64        `gorm:"primaryKey;autoIncrement"`
	Kind      string       `gorm:"type:varchar(10);not null;index:idx_setting_key"`
	Key       string       `gorm:"type:varchar(120);not null;index:idx_setting_key"`
	Value     SettingValue `gorm:"type:jsonb;not null;serializer:json"`
	Removed   bool         `gorm:"not null"`
	ActorID   string       `gorm:"type:varchar(64);not null"`
	Reason    string       `gorm:"type:text;not null"`
	ChangedAt time.Time    `gorm:"not null"`
}

func (Setting) TableName() string { return "pricing_settings" }

// SettingValue holds the one that Kind names.
type SettingValue struct {
	Cost  *Cost         `json:"cost,omitempty"`
	Share *RevenueShare `json:"share,omitempty"`
	Tax   *Tax          `json:"tax,omitempty"`
}

// Legs of a payment that a partner charges for.
const (
	LegCollection = "COLLECTION"
	LegSettlement = "SETTLEMENT"
	LegPayout     = "PAYOUT"
)

// Cost is what a partner charges us for one part of a payment, in Currency.
// A message to a bank can carry many payments, so each bears its part of the
// message fee.
type Cost struct {
	Leg                string `json:"leg"`
	Partner            string `json:"partner"`
	Currency           string `json:"currency"`
	RateBps            int64  `json:"rateBps"`
	FixedFee           int64  `json:"fixedFee"`
	MessageFee         int64  `json:"messageFee"`
	PaymentsPerMessage int64  `json:"paymentsPerMessage"`
}

// RevenueShare says who gets which part of a corridor's fees. The platform
// keeps the rest.
type RevenueShare struct {
	CorridorID string      `json:"corridorId"` // "" = every corridor without its own
	Lines      []ShareLine `json:"lines"`
}

type ShareLine struct {
	Party string `json:"party"`
	Bps   int64  `json:"bps"` // of the fee, without tax
}

// Tax is charged on our fees to merchants of a country, on top of the fee.
type Tax struct {
	Country string `json:"country"`
	Name    string `json:"name"`
	RateBps int64  `json:"rateBps"`
}

// CostItem is one part of a payment whose cost is asked.
type CostItem struct {
	Leg      string
	Partner  string // "" = not known yet
	Currency string
	Amount   int64
}

type ItemCost struct {
	Known   bool
	Amount  int64
	Partner string
}

type PartyAmount struct {
	Party  string
	Amount int64
}

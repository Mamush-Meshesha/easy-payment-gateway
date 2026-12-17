package engine

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"payment-gateway/compliance-service/internal/lists"
	"payment-gateway/compliance-service/migrations"
	gomigrate "payment-gateway/go-migrate"
)

const (
	Live = "LIVE"
	Test = "TEST"

	KindSanctions  = "SANCTIONS"
	KindPEP        = "PEP"
	KindMonitoring = "MONITORING"
	KindRisk       = "RISK"

	SubjectPayment  = "PAYMENT"
	SubjectMerchant = "MERCHANT"

	StatusOpen     = "OPEN"
	StatusProposed = "PROPOSED" // one person decided, another has to agree
	StatusReleased = "RELEASED"
	StatusRejected = "REJECTED"
	StatusReported = "REPORTED" // rejected, and the authority is told

	Release = "RELEASE"
	Reject  = "REJECT"
	Report  = "REPORT"
)

var (
	ErrInvalid  = errors.New("invalid request")
	ErrNotFound = errors.New("not found")
	ErrDecided  = errors.New("the case is decided already")
	ErrSameOne  = errors.New("a second person has to agree with this decision")
	ErrShrunk   = errors.New("the list lost many of its entries")
)

// List is one sanctions or PEP list.
type List struct {
	Code        string   `gorm:"size:20;primaryKey"`
	Name        string   `gorm:"size:200;not null"`
	Kind        string   `gorm:"size:12;not null"`
	Format      string   `gorm:"size:20;not null"`
	URL         string   `gorm:"size:500;not null"` // "" = uploaded by hand
	Countries   []string `gorm:"type:text;serializer:json;not null"`
	MaxAgeHours int      `gorm:"not null"`
	Threshold   int      `gorm:"not null"`
	Enabled     bool     `gorm:"not null"`
	Version     int64    `gorm:"not null;default:0"` // of its entries
	Entries     int      `gorm:"not null;default:0"`
	CheckedAt   *time.Time
	LastError   string `gorm:"type:text;not null;default:''"`
	UpdatedBy   string `gorm:"size:64;not null"`
	UpdatedAt   time.Time
}

func (List) TableName() string { return "compliance_lists" }

// Stale: nobody knows whether the list still says the same.
func (l *List) Stale(now time.Time) bool {
	return l.CheckedAt == nil || now.Sub(*l.CheckedAt) > time.Duration(l.MaxAgeHours)*time.Hour
}

// ListEntry is an entry from one version of its list to another, so every past
// answer can be explained.
type ListEntry struct {
	ID             int64       `gorm:"primaryKey"`
	ListCode       string      `gorm:"size:20;not null;index:idx_compliance_entry_list"`
	Ref            string      `gorm:"size:200;not null"`
	Hash           string      `gorm:"size:64;not null"`
	Data           lists.Entry `gorm:"type:text;serializer:json;not null"`
	AddedVersion   int64       `gorm:"not null"`
	RemovedVersion *int64      `gorm:"index:idx_compliance_entry_list"`
}

func (ListEntry) TableName() string { return "compliance_list_entries" }

type ListVersion struct {
	ListCode string `gorm:"size:20;primaryKey"`
	Version  int64  `gorm:"primaryKey;autoIncrement:false"`
	Entries  int    `gorm:"not null"`
	Added    int    `gorm:"not null"`
	Removed  int    `gorm:"not null"`
	ActorID  string `gorm:"size:64;not null"` // "" = read by the service itself
	ReadAt   time.Time
}

func (ListVersion) TableName() string { return "compliance_list_versions" }

// Check is the answer for one payment, and what monitoring needs to know of it.
// People are kept as keyed hashes here.
type Check struct {
	PaymentID        uuid.UUID `gorm:"type:uuid;primaryKey"`
	Environment      string    `gorm:"size:10;not null;index:idx_compliance_check_payer,priority:1;index:idx_compliance_check_merchant,priority:1"`
	MerchantID       string    `gorm:"size:64;not null;index:idx_compliance_check_merchant,priority:2"`
	MerchantCountry  string    `gorm:"size:2;not null"`
	Payer            string    `gorm:"size:64;not null;index:idx_compliance_check_payer,priority:2"` // "" = unknown
	Beneficiary      string    `gorm:"size:64;not null;index"`
	PayerCountry     string    `gorm:"size:2;not null"`
	CrossBorder      bool      `gorm:"not null"`
	Amount           int64     `gorm:"not null"`
	Currency         string    `gorm:"size:3;not null"`
	MerchantAmount   int64     `gorm:"not null"`
	MerchantCurrency string    `gorm:"size:3;not null"`

	Action  string     `gorm:"size:10;not null"`
	Code    string     `gorm:"size:40;not null"`
	Message string     `gorm:"size:300;not null"`
	Missing []string   `gorm:"type:text;serializer:json;not null"`
	CaseID  *uuid.UUID `gorm:"type:uuid"`
	// Screened: the payer's name was compared with Lists (code → version).
	Screened bool             `gorm:"not null"`
	Lists    map[string]int64 `gorm:"type:text;serializer:json;not null"`
	Score    int              `gorm:"not null"`
	// Outcome is how the payment ended; "" until then.
	Outcome   string    `gorm:"size:30;not null;index"`
	CreatedAt time.Time `gorm:"not null;index:idx_compliance_check_payer,priority:3;index:idx_compliance_check_merchant,priority:3"`
}

func (Check) TableName() string { return "compliance_checks" }

// TravelRecord is who sent a cross-border payment to whom (FATF recommendation
// 16), sealed.
type TravelRecord struct {
	PaymentID    uuid.UUID `gorm:"type:uuid;primaryKey"`
	Environment  string    `gorm:"size:10;not null"`
	PayerCountry string    `gorm:"size:2;not null"`
	Sealed       string    `gorm:"type:text;not null"` // of a Transfer
	CreatedAt    time.Time `gorm:"not null;index"`
}

func (TravelRecord) TableName() string { return "compliance_travel_records" }

// Transfer names both sides of a payment.
type Transfer struct {
	Originator         Person `json:"originator"`
	Beneficiary        string `json:"beneficiary"`
	BeneficiaryAccount string `json:"beneficiaryAccount"`
	BeneficiaryCountry string `json:"beneficiaryCountry"`
}

// Person as given by the payer or the merchant. Never logged.
type Person struct {
	Name      string `json:"name"`
	BirthDate string `json:"birthDate,omitempty"` // YYYY-MM-DD
	Address   string `json:"address,omitempty"`
	IDNumber  string `json:"idNumber,omitempty"`
	Phone     string `json:"phone,omitempty"`
}

// Match is a listed name like the one screened.
type Match struct {
	ListCode   string `json:"listCode"`
	Kind       string `json:"kind"`
	Ref        string `json:"ref"`
	Hash       string `json:"hash"`
	Name       string `json:"name"`
	Programme  string `json:"programme"`
	Score      int    `json:"score"`
	BirthYears []int  `json:"birthYears,omitempty"`
}

// Case is something a person has to decide on.
type Case struct {
	ID          uuid.UUID  `gorm:"type:uuid;primaryKey"`
	Environment string     `gorm:"size:10;not null;index:idx_compliance_case_queue,priority:1"`
	Kind        string     `gorm:"size:12;not null"`
	Subject     string     `gorm:"size:10;not null"`
	PaymentID   *uuid.UUID `gorm:"type:uuid;uniqueIndex"`
	MerchantID  string     `gorm:"size:64;not null;index"`
	Country     string     `gorm:"size:2;not null"` // of the payer, or of the merchant
	Amount      int64      `gorm:"not null"`
	Currency    string     `gorm:"size:3;not null"`
	Held        bool       `gorm:"not null"`
	Status      string     `gorm:"size:10;not null;index:idx_compliance_case_queue,priority:2"`
	Proposed    string     `gorm:"size:10;not null"`
	ProposedBy  string     `gorm:"size:64;not null"`
	AssigneeID  string     `gorm:"size:64;not null"`
	Summary     string     `gorm:"size:500;not null"`      // without personal data
	Sealed      string     `gorm:"type:text;not null"`     // of CaseFacts
	PersonHash  string     `gorm:"size:64;not null;index"` // who was screened
	AppliedAt   *time.Time `gorm:"index"`                  // the decision reached the other service
	ApplyError  string     `gorm:"type:text;not null"`
	CreatedAt   time.Time  `gorm:"not null;index:idx_compliance_case_queue,priority:3"`
	ClosedAt    *time.Time
}

func (Case) TableName() string { return "compliance_cases" }

// CaseFacts is what the decision is made on.
type CaseFacts struct {
	Person  Person   `json:"person"`
	Matches []Match  `json:"matches,omitempty"`
	Rules   []string `json:"rules,omitempty"`
}

// CaseEvent is never changed or deleted.
type CaseEvent struct {
	ID      int64     `gorm:"primaryKey"`
	CaseID  uuid.UUID `gorm:"type:uuid;not null;index"`
	Kind    string    `gorm:"size:10;not null"`
	ActorID string    `gorm:"size:64;not null"` // "" = the system
	Text    string    `gorm:"type:text;not null"`
	At      time.Time `gorm:"not null"`
}

func (CaseEvent) TableName() string { return "compliance_case_events" }

// Clearance: a reviewer found that this person is not that entry. It ends when
// the entry changes.
type Clearance struct {
	PersonHash string    `gorm:"size:64;primaryKey"`
	ListCode   string    `gorm:"size:20;primaryKey"`
	EntryHash  string    `gorm:"size:64;primaryKey"`
	CaseID     uuid.UUID `gorm:"type:uuid;not null"`
	At         time.Time `gorm:"not null"`
}

func (Clearance) TableName() string { return "compliance_clearances" }

// MerchantCheck is the last screening of a merchant.
type MerchantCheck struct {
	MerchantID string    `gorm:"size:64;primaryKey"`
	PersonHash string    `gorm:"size:64;not null"` // of what was screened
	Lists      string    `gorm:"type:text;not null"`
	At         time.Time `gorm:"not null"`
}

func (MerchantCheck) TableName() string { return "compliance_merchant_checks" }

// Rule is a monitoring rule: one of each kind, its numbers are data.
type Rule struct {
	Kind          string    `gorm:"size:20;primaryKey"`
	Name          string    `gorm:"size:200;not null"`
	Count         int       `gorm:"not null"`
	WindowMinutes int       `gorm:"not null"`
	WithinPercent int       `gorm:"not null"`
	RoundTo       int64     `gorm:"not null"`
	Score         int       `gorm:"not null"`
	Enabled       bool      `gorm:"not null"`
	UpdatedBy     string    `gorm:"size:64;not null"`
	UpdatedAt     time.Time `gorm:"not null"`
}

func (Rule) TableName() string { return "compliance_rules" }

// CountryRule is what the payer's country asks for.
type CountryRule struct {
	Country       string    `gorm:"size:2;primaryKey"`
	Currency      string    `gorm:"size:3;not null"`
	TravelFrom    int64     `gorm:"not null"`
	LargeFrom     int64     `gorm:"not null"`
	SecondFrom    int64     `gorm:"not null"`
	RetentionDays int       `gorm:"not null"`
	UpdatedBy     string    `gorm:"size:64;not null"`
	UpdatedAt     time.Time `gorm:"not null"`
}

func (CountryRule) TableName() string { return "compliance_country_rules" }

// TierLimit is what a business verified at a tier may take.
type TierLimit struct {
	Country    string    `gorm:"size:2;primaryKey"`
	Tier       int       `gorm:"primaryKey;autoIncrement:false"`
	Currency   string    `gorm:"size:3;primaryKey"`
	PerPayment int64     `gorm:"not null"`
	PerMonth   int64     `gorm:"not null"`
	UpdatedBy  string    `gorm:"size:64;not null"`
	UpdatedAt  time.Time `gorm:"not null"`
}

func (TierLimit) TableName() string { return "compliance_tier_limits" }

// ReportFormat is how a country's licensee or authority wants a report.
type ReportFormat struct {
	Country    string         `gorm:"size:2;primaryKey"`
	Kind       string         `gorm:"size:12;primaryKey"`
	Delimiter  string         `gorm:"size:1;not null"`
	DateFormat string         `gorm:"size:5;not null"`
	Columns    []ReportColumn `gorm:"type:text;serializer:json;not null"`
	UpdatedBy  string         `gorm:"size:64;not null"`
	UpdatedAt  time.Time      `gorm:"not null"`
}

func (ReportFormat) TableName() string { return "compliance_report_formats" }

type ReportColumn struct {
	Header   string `json:"header"`
	Field    string `json:"field"`
	Required bool   `json:"required"`
}

// PolicyChange keeps every change of lists, rules, limits and formats, and who
// took out a report or looked at a case.
type PolicyChange struct {
	ID      int64     `gorm:"primaryKey"`
	What    string    `gorm:"size:80;not null"`
	Value   string    `gorm:"type:text;not null"`
	ActorID string    `gorm:"size:64;not null"`
	At      time.Time `gorm:"not null"`
}

func (PolicyChange) TableName() string { return "compliance_changes" }

func Migrate(db *gorm.DB) error {
	if db.Dialector.Name() == "postgres" {
		sqlDB, err := db.DB()
		if err != nil {
			return err
		}
		if err := gomigrate.Apply(context.Background(), sqlDB, "compliance-service", migrations.FS); err != nil {
			return err
		}
	} else {
		if err := db.AutoMigrate(&List{}, &ListEntry{}, &ListVersion{}, &Check{}, &TravelRecord{}, &Case{}, &CaseEvent{}, &Clearance{},
			&MerchantCheck{}, &Rule{}, &CountryRule{}, &TierLimit{}, &ReportFormat{}, &PolicyChange{}); err != nil {
			return err
		}
	}
	return seed(db)
}

// logChange writes who changed what, in the transaction of the change.
func logChange(tx *gorm.DB, what string, value any, actor string, now time.Time) error {
	raw, err := json.Marshal(value)
	if err != nil {
		return err
	}
	return tx.Create(&PolicyChange{What: what, Value: string(raw), ActorID: actor, At: now}).Error
}

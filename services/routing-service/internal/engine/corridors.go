package engine

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	gomigrate "payment-gateway/go-migrate"
	"payment-gateway/go-money"
	"payment-gateway/routing-service/migrations"
)

var (
	ErrNoCorridor         = errors.New("no corridor for this payment")
	ErrCorridorDisabled   = errors.New("corridor is disabled")
	ErrMerchantNotEnabled = errors.New("merchant is not enabled for this corridor")
	ErrAmountOutOfRange   = errors.New("amount outside the corridor's limits")
	ErrDailyLimitReached  = errors.New("corridor daily limit reached")
	ErrAmbiguousCorridor  = errors.New("several corridors match; enable only one for the merchant")
	ErrKycTier            = errors.New("the merchant needs a higher KYC tier for this corridor")
	ErrInvalidCorridor    = errors.New("invalid corridor")
)

// Corridor is one cross-border route: a payer in SrcCountry paying SrcCurrency
// to a merchant in DstCountry settled in DstCurrency.
type Corridor struct {
	ID              uuid.UUID `gorm:"type:uuid;primaryKey"`
	SrcCountry      string    `gorm:"size:2;not null;uniqueIndex:idx_corridor_key"`
	DstCountry      string    `gorm:"size:2;not null;uniqueIndex:idx_corridor_key"`
	SrcCurrency     string    `gorm:"size:3;not null;uniqueIndex:idx_corridor_key"`
	DstCurrency     string    `gorm:"size:3;not null;uniqueIndex:idx_corridor_key"`
	CollectProvider string    `gorm:"size:50;not null"`
	PayoutProvider  string    `gorm:"size:50;not null"`
	Enabled         bool      `gorm:"not null"`
	MinAmount       int64     `gorm:"not null;default:0"` // minor units of SrcCurrency; 0 = none
	MaxAmount       int64     `gorm:"not null;default:0"`
	DailyLimit      int64     `gorm:"not null;default:0"`
	NettingEnabled  bool      `gorm:"not null;default:false"`
	MinKycTier      int32     `gorm:"not null;default:1"` // merchant tier needed for LIVE payments
	// When things go wrong. Minutes are copied to each payment when it is made.
	CollectTimeoutMin int32 `gorm:"not null;default:1440"` // how long the collecting provider is asked for an outcome
	PayoutTimeoutMin  int32 `gorm:"not null;default:1440"` // the same for the paying-out provider
	PayoutRetries     int32 `gorm:"not null;default:0"`    // of a failed payout, spread evenly over ReturnAfterMin
	ReturnAfterMin    int32 `gorm:"not null;default:4320"` // after the first failed payout, the payer gets the money back
	// The approval of the currency route, needed when a country on it is CONTROLLED.
	FxApprovalRef   string `gorm:"size:100;not null;default:''"`
	FxApprovedUntil string `gorm:"size:10;not null;default:''"` // YYYY-MM-DD, the last day; "" = no end
	UpdatedAt       time.Time
	UsedToday       int64 `gorm:"-"` // filled by List: reserved against DailyLimit this UTC day
}

// MerchantCorridor enables a corridor for one merchant (default: not enabled).
type MerchantCorridor struct {
	MerchantID uuid.UUID `gorm:"type:uuid;primaryKey"`
	CorridorID uuid.UUID `gorm:"type:uuid;primaryKey"`
	Enabled    bool      `gorm:"not null"`
	UpdatedAt  time.Time
}

// CorridorUsage is one payment's reservation against a corridor's daily limit.
// Reservations are not released when a payment fails, so the limit errs on the
// safe side (it may be reached early, never exceeded).
type CorridorUsage struct {
	PaymentID  string    `gorm:"primaryKey;size:64"`
	CorridorID uuid.UUID `gorm:"type:uuid;not null;index:idx_usage_day"`
	Day        string    `gorm:"size:10;not null;index:idx_usage_day"` // UTC date, YYYY-MM-DD
	Amount     int64     `gorm:"not null"`
	CreatedAt  time.Time
}

// KYC tiers a corridor can ask for (merchant-service sets a merchant's tier).
const (
	minKycTier = 1
	maxKycTier = 3
)

// What a corridor gets when it does not say (the same as the column defaults).
const (
	defaultTimeoutMin     = 24 * 60
	defaultReturnAfterMin = 3 * 24 * 60
	maxPayoutRetries      = 20
	maxApprovalRef        = 100
)

// CorridorID is the stable ID of a corridor key.
func CorridorID(srcCountry, dstCountry, srcCurrency, dstCurrency string) uuid.UUID {
	key := fmt.Sprintf("corridor.%s>%s.%s>%s", strings.ToUpper(srcCountry), strings.ToUpper(dstCountry),
		strings.ToUpper(srcCurrency), strings.ToUpper(dstCurrency))
	return uuid.NewSHA1(uuid.NameSpaceDNS, []byte(key))
}

type CorridorStore struct {
	db     *gorm.DB
	now    func() time.Time
	health HealthPolicy
}

func NewCorridorStore(db *gorm.DB) *CorridorStore {
	return &CorridorStore{db: db, now: time.Now, health: HealthPolicyFromEnv()}
}

// SetClock replaces the clock (tests).
func (s *CorridorStore) SetClock(now func() time.Time) { s.now = now }

func migratePostgres(db *gorm.DB) error {
	sqlDB, err := db.DB()
	if err != nil {
		return err
	}
	return gomigrate.Apply(context.Background(), sqlDB, "routing-service", migrations.FS)
}

func MigrateCorridors(db *gorm.DB) error {
	if db.Dialector.Name() == "postgres" {
		return migratePostgres(db)
	}
	return db.AutoMigrate(&Corridor{}, &MerchantCorridor{}, &CorridorUsage{}, &KpiBaseline{}, &RailHealth{})
}

func validCountry(c string) bool { return len(c) == 2 && strings.ToUpper(c) == c }

// Upsert validates and saves a corridor; its ID is derived from its key.
func (s *CorridorStore) Upsert(c Corridor) (*Corridor, error) {
	c.SrcCountry, c.DstCountry = strings.ToUpper(strings.TrimSpace(c.SrcCountry)), strings.ToUpper(strings.TrimSpace(c.DstCountry))
	c.SrcCurrency, c.DstCurrency = strings.ToUpper(strings.TrimSpace(c.SrcCurrency)), strings.ToUpper(strings.TrimSpace(c.DstCurrency))
	c.CollectProvider, c.PayoutProvider = strings.ToLower(strings.TrimSpace(c.CollectProvider)), strings.ToLower(strings.TrimSpace(c.PayoutProvider))
	if c.MinKycTier == 0 {
		c.MinKycTier = minKycTier
	}
	if c.CollectTimeoutMin == 0 {
		c.CollectTimeoutMin = defaultTimeoutMin
	}
	if c.PayoutTimeoutMin == 0 {
		c.PayoutTimeoutMin = defaultTimeoutMin
	}
	if c.ReturnAfterMin == 0 {
		c.ReturnAfterMin = defaultReturnAfterMin
	}
	switch {
	case c.MinKycTier < minKycTier || c.MinKycTier > maxKycTier:
		return nil, fmt.Errorf("%w: the KYC tier is %d to %d", ErrInvalidCorridor, minKycTier, maxKycTier)
	case !validCountry(c.SrcCountry) || !validCountry(c.DstCountry):
		return nil, fmt.Errorf("%w: countries must be ISO 3166-1 alpha-2", ErrInvalidCorridor)
	case !money.IsSupported(c.SrcCurrency) || !money.IsSupported(c.DstCurrency):
		return nil, fmt.Errorf("%w: unknown currency", ErrInvalidCorridor)
	case c.SrcCurrency == c.DstCurrency && c.SrcCountry == c.DstCountry:
		return nil, fmt.Errorf("%w: a corridor crosses a border or a currency", ErrInvalidCorridor)
	case c.CollectProvider == "" || c.PayoutProvider == "":
		return nil, fmt.Errorf("%w: collect and payout providers are required", ErrInvalidCorridor)
	case c.MinAmount < 0 || c.MaxAmount < 0 || c.DailyLimit < 0 || (c.MaxAmount > 0 && c.MinAmount > c.MaxAmount):
		return nil, fmt.Errorf("%w: limits must be non-negative and min <= max", ErrInvalidCorridor)
	}
	if c.CollectTimeoutMin < 0 || c.PayoutTimeoutMin < 0 || c.ReturnAfterMin < 0 || c.PayoutRetries < 0 || c.PayoutRetries > maxPayoutRetries {
		return nil, fmt.Errorf("%w: times must be positive and payout retries 0 to %d", ErrInvalidCorridor, maxPayoutRetries)
	}
	c.FxApprovalRef, c.FxApprovedUntil = strings.TrimSpace(c.FxApprovalRef), strings.TrimSpace(c.FxApprovedUntil)
	if len(c.FxApprovalRef) > maxApprovalRef {
		return nil, fmt.Errorf("%w: the approval reference is at most %d characters", ErrInvalidCorridor, maxApprovalRef)
	}
	if c.FxApprovedUntil != "" {
		if _, err := time.Parse(time.DateOnly, c.FxApprovedUntil); err != nil {
			return nil, fmt.Errorf("%w: the approval's last day is a date, e.g. 2027-06-30", ErrInvalidCorridor)
		}
	}
	// A disabled corridor may be saved for any country (so one can always be
	// switched off); an enabled one needs both countries open at least for TEST.
	if c.Enabled {
		if err := s.countriesAllow(c, environmentTest); err != nil {
			return nil, err
		}
		if err := s.routeApproved(c); err != nil {
			return nil, err
		}
	}
	c.ID = CorridorID(c.SrcCountry, c.DstCountry, c.SrcCurrency, c.DstCurrency)
	c.UpdatedAt = s.now()
	if err := s.db.Clauses(clause.OnConflict{UpdateAll: true}).Create(&c).Error; err != nil {
		return nil, err
	}
	return &c, nil
}

// SetMerchant enables or disables a corridor for a merchant.
func (s *CorridorStore) SetMerchant(merchantID, corridorID uuid.UUID, enabled bool) error {
	var n int64
	if err := s.db.Model(&Corridor{}).Where("id = ?", corridorID).Count(&n).Error; err != nil {
		return err
	}
	if n == 0 {
		return ErrNoCorridor
	}
	mc := MerchantCorridor{MerchantID: merchantID, CorridorID: corridorID, Enabled: enabled, UpdatedAt: s.now()}
	return s.db.Clauses(clause.OnConflict{UpdateAll: true}).Create(&mc).Error
}

// List returns all corridors, or those enabled for a merchant.
func (s *CorridorStore) List(merchantID *uuid.UUID) ([]Corridor, error) {
	var out []Corridor
	q := s.db.Order("src_country, dst_country, src_currency, dst_currency")
	if merchantID != nil {
		q = q.Where("id IN (?)", s.db.Model(&MerchantCorridor{}).Select("corridor_id").
			Where("merchant_id = ? AND enabled", *merchantID))
	}
	if err := q.Find(&out).Error; err != nil {
		return nil, err
	}
	var used []struct {
		CorridorID uuid.UUID
		Total      int64
	}
	if err := s.db.Model(&CorridorUsage{}).Select("corridor_id, SUM(amount) AS total").
		Where("day = ?", s.now().UTC().Format(time.DateOnly)).Group("corridor_id").Scan(&used).Error; err != nil {
		return nil, err
	}
	for i := range out {
		for _, u := range used {
			if u.CorridorID == out[i].ID {
				out[i].UsedToday = u.Total
			}
		}
	}
	return out, nil
}

// ResolveRequest describes a cross-border payment to route.
type ResolveRequest struct {
	MerchantID         uuid.UUID
	PayerCountry       string
	SourceCurrency     string
	SettlementCurrency string
	Amount             int64
	PaymentID          string
	Environment        string // TEST or LIVE; anything else is treated as LIVE
	KycTier            int32  // the merchant's; checked unless TEST
	CheckOnly          bool   // for a quote: every check, but nothing is reserved
}

// Resolve picks the corridor for a payment and reserves the amount against the
// corridor's daily limit, idempotently per payment. Every check fails closed.
func (s *CorridorStore) Resolve(req ResolveRequest) (*Corridor, error) {
	// A payer who picks a country has no amount yet: no limit is checked then.
	noAmount := req.CheckOnly && req.Amount == 0
	if !noAmount && (req.PaymentID == "" || req.Amount <= 0) {
		return nil, fmt.Errorf("%w: payment ID and a positive amount are required", ErrInvalidCorridor)
	}
	var matches []Corridor
	err := s.db.Where("src_country = ? AND src_currency = ? AND dst_currency = ?",
		strings.ToUpper(req.PayerCountry), strings.ToUpper(req.SourceCurrency), strings.ToUpper(req.SettlementCurrency)).
		Find(&matches).Error
	if err != nil {
		return nil, err
	}
	if len(matches) == 0 {
		return nil, ErrNoCorridor
	}

	// Keep the corridors this merchant is enabled for.
	var enabledFor []Corridor
	for _, c := range matches {
		var mc MerchantCorridor
		err := s.db.Where("merchant_id = ? AND corridor_id = ? AND enabled", req.MerchantID, c.ID).Take(&mc).Error
		if err == nil {
			enabledFor = append(enabledFor, c)
		} else if !errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, err
		}
	}
	switch len(enabledFor) {
	case 0:
		return nil, ErrMerchantNotEnabled
	case 1:
	default:
		return nil, ErrAmbiguousCorridor
	}
	c := enabledFor[0]
	if !c.Enabled {
		return nil, ErrCorridorDisabled
	}
	if err := s.countriesAllow(c, req.Environment); err != nil {
		return nil, err
	}
	// A country can become controlled, and an approval can end, after the corridor was enabled.
	if req.Environment != environmentTest {
		if err := s.routeApproved(c); err != nil {
			return nil, err
		}
	}
	if req.Environment != environmentTest && req.KycTier < max(c.MinKycTier, minKycTier) {
		return nil, fmt.Errorf("%w: tier %d, it has %d", ErrKycTier, c.MinKycTier, req.KycTier)
	}
	if err := s.railsAllow(c, req.Environment); err != nil {
		return nil, err
	}
	if noAmount {
		return &c, nil
	}
	if (c.MinAmount > 0 && req.Amount < c.MinAmount) || (c.MaxAmount > 0 && req.Amount > c.MaxAmount) {
		return nil, ErrAmountOutOfRange
	}
	if err := s.reserve(c, req); err != nil {
		return nil, err
	}
	return &c, nil
}

// reserve records the payment's amount for today. The corridor row is locked
// for the check-and-insert, so concurrent payments cannot overshoot the limit.
func (s *CorridorStore) reserve(c Corridor, req ResolveRequest) error {
	day := s.now().UTC().Format("2006-01-02")
	return s.db.Transaction(func(tx *gorm.DB) error {
		var existing CorridorUsage
		if err := tx.Where("payment_id = ?", req.PaymentID).Take(&existing).Error; err == nil {
			if existing.CorridorID != c.ID || existing.Amount != req.Amount {
				return fmt.Errorf("%w: payment already reserved on a different corridor or amount", ErrInvalidCorridor)
			}
			return nil // retry of the same payment
		} else if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		if c.DailyLimit > 0 {
			var locked Corridor
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", c.ID).Take(&locked).Error; err != nil {
				return err
			}
			var used int64
			if err := tx.Model(&CorridorUsage{}).Where("corridor_id = ? AND day = ?", c.ID, day).
				Select("COALESCE(SUM(amount), 0)").Scan(&used).Error; err != nil {
				return err
			}
			if used+req.Amount > c.DailyLimit {
				return ErrDailyLimitReached
			}
		}
		if req.CheckOnly {
			return nil
		}
		return tx.Create(&CorridorUsage{PaymentID: req.PaymentID, CorridorID: c.ID, Day: day, Amount: req.Amount}).Error
	})
}

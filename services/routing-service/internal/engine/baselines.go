package engine

import (
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

var (
	ErrInvalidBaseline   = errors.New("invalid KPI baseline")
	ErrBaselineNotFound  = errors.New("KPI baseline not found")
	ErrUnknownCorridor   = errors.New("the corridor does not exist")
	ErrDuplicateBaseline = errors.New("a baseline for this corridor, amount band and route already exists")
)

const (
	maxBaselineMinutes = 60 * 24 * 60 // 60 days
	maxCostBps         = 10_000       // 100 %
	maxBaselineText    = 200
)

// KpiBaseline is what the current route costs and takes for one corridor and
// amount band, measured outside the gateway, to compare the gateway against.
type KpiBaseline struct {
	ID                    uuid.UUID `gorm:"type:uuid;primaryKey"`
	CorridorID            uuid.UUID `gorm:"type:uuid;not null;uniqueIndex:idx_baseline_key"`
	MinAmount             int64     `gorm:"not null;uniqueIndex:idx_baseline_key"` // minor units of the corridor's SrcCurrency
	MaxAmount             int64     `gorm:"not null;uniqueIndex:idx_baseline_key"` // exclusive; 0 = none
	RouteName             string    `gorm:"size:200;not null;uniqueIndex:idx_baseline_key"`
	SettlementTimeMinutes int64     `gorm:"not null"`
	TotalCostBps          int64     `gorm:"not null"`
	Source                string    `gorm:"size:200;not null"`
	MeasuredOn            string    `gorm:"size:10;not null"` // YYYY-MM-DD
	UpdatedBy             string    `gorm:"size:64;not null"`
	UpdatedAt             time.Time
}

func text(s string) (string, bool) {
	s = strings.TrimSpace(s)
	n := utf8.RuneCountInString(s)
	return s, n >= 2 && n <= maxBaselineText
}

// ListBaselines returns every baseline, by corridor then band.
func (s *CorridorStore) ListBaselines() ([]KpiBaseline, error) {
	var out []KpiBaseline
	err := s.db.Order("corridor_id, min_amount, route_name").Find(&out).Error
	return out, err
}

// UpsertBaseline validates and saves a baseline; a zero ID creates one.
func (s *CorridorStore) UpsertBaseline(b KpiBaseline) (*KpiBaseline, error) {
	var ok1, ok2 bool
	b.RouteName, ok1 = text(b.RouteName)
	b.Source, ok2 = text(b.Source)
	b.UpdatedBy = strings.TrimSpace(b.UpdatedBy)
	measured, dateErr := time.Parse(time.DateOnly, b.MeasuredOn)
	switch {
	case !ok1 || !ok2:
		return nil, fmt.Errorf("%w: route name and source are 2 to %d characters", ErrInvalidBaseline, maxBaselineText)
	case b.MinAmount < 0 || (b.MaxAmount != 0 && b.MaxAmount <= b.MinAmount):
		return nil, fmt.Errorf("%w: the band's upper bound must be above its lower bound", ErrInvalidBaseline)
	case b.SettlementTimeMinutes <= 0 || b.SettlementTimeMinutes > maxBaselineMinutes:
		return nil, fmt.Errorf("%w: settlement time is 1 minute to 60 days", ErrInvalidBaseline)
	case b.TotalCostBps < 0 || b.TotalCostBps > maxCostBps:
		return nil, fmt.Errorf("%w: total cost is 0 to 100%%", ErrInvalidBaseline)
	case dateErr != nil || measured.After(s.now().UTC()):
		return nil, fmt.Errorf("%w: measured on is a date (YYYY-MM-DD), not in the future", ErrInvalidBaseline)
	case b.UpdatedBy == "":
		return nil, fmt.Errorf("%w: the admin making the change is required", ErrInvalidBaseline)
	}

	err := s.db.Transaction(func(tx *gorm.DB) error {
		var n int64
		if err := tx.Model(&Corridor{}).Where("id = ?", b.CorridorID).Count(&n).Error; err != nil {
			return err
		}
		if n == 0 {
			return ErrUnknownCorridor
		}
		dup := tx.Model(&KpiBaseline{}).Where("corridor_id = ? AND min_amount = ? AND max_amount = ? AND route_name = ?",
			b.CorridorID, b.MinAmount, b.MaxAmount, b.RouteName)
		if b.ID != uuid.Nil {
			dup = dup.Where("id <> ?", b.ID)
		}
		if err := dup.Count(&n).Error; err != nil {
			return err
		}
		if n > 0 {
			return ErrDuplicateBaseline
		}
		b.UpdatedAt = s.now().UTC()
		if b.ID == uuid.Nil {
			b.ID = uuid.Must(uuid.NewV7())
			return tx.Create(&b).Error
		}
		res := tx.Model(&KpiBaseline{}).Where("id = ?", b.ID).Select("*").Updates(&b)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return ErrBaselineNotFound
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &b, nil
}

func (s *CorridorStore) DeleteBaseline(id uuid.UUID) error {
	res := s.db.Delete(&KpiBaseline{}, "id = ?", id)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrBaselineNotFound
	}
	return nil
}

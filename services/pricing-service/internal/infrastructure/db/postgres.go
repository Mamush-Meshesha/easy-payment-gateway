package db

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"payment-gateway/go-observability"
	"payment-gateway/pricing-service/internal/domain"
)

type PricingRepository struct {
	db *gorm.DB
}

func NewPricingRepository(dsn string) (*PricingRepository, error) {
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	if err != nil {
		return nil, err
	}
	if err := observability.LimitDB(db); err != nil {
		return nil, err
	}
	// The earlier pricing_profiles / fee_rules tables are no longer used (and
	// were empty); they are left in place, not dropped.
	if err := db.AutoMigrate(&domain.Price{}, &domain.PriceChange{}, &domain.Setting{}); err != nil {
		return nil, err
	}
	// The scope without the corridor, replaced by idx_price_key.
	if err := db.Exec("DROP INDEX IF EXISTS idx_price_scope").Error; err != nil {
		return nil, err
	}
	return &PricingRepository{db: db}, nil
}

func (r *PricingRepository) FindPrice(ctx context.Context, merchantID, corridorID, currency, paymentMethod string, volume int64) (*domain.Price, error) {
	var p domain.Price
	err := r.db.WithContext(ctx).
		Where("currency = ? AND merchant_id IN ('', ?) AND corridor_id IN ('', ?) AND payment_method IN ('', ?) AND min_volume <= ?",
			currency, merchantID, corridorID, strings.ToUpper(paymentMethod), volume).
		// Most specific first: merchant over default, corridor over any, named
		// method over any, then the highest tier reached. Take (not First): First would add its
		// own ORDER BY id and override this order.
		Order("(merchant_id = '') ASC").Order("(corridor_id = '') ASC").Order("(payment_method = '') ASC").Order("min_volume DESC").
		Take(&p).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &p, nil
}

func (r *PricingRepository) ListPrices(ctx context.Context, f domain.PriceFilter) ([]domain.Price, error) {
	q := r.db.WithContext(ctx)
	if f.Currency != "" {
		q = q.Where("currency = ?", f.Currency)
	}
	if f.MerchantID != "" {
		q = q.Where("merchant_id = ?", f.MerchantID)
	}
	var out []domain.Price
	err := q.Order("currency").Order("merchant_id").Order("corridor_id").Order("payment_method").Order("min_volume").Find(&out).Error
	return out, err
}

func (r *PricingRepository) CreatePrice(ctx context.Context, p *domain.Price, reason string) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(p).Error; err != nil {
			if errors.Is(err, gorm.ErrDuplicatedKey) || isUniqueViolation(err) {
				return domain.ErrPriceExists
			}
			return err
		}
		after := *p
		return tx.Create(&domain.PriceChange{
			PriceID: p.ID, Currency: p.Currency, Action: domain.PriceCreated,
			After: &after, ActorID: p.UpdatedBy, Reason: reason, ChangedAt: time.Now(),
		}).Error
	})
}

func (r *PricingRepository) UpdatePrice(ctx context.Context, id string, c domain.Charges, actor, reason string) (*domain.Price, error) {
	var out domain.Price
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		before, err := lockPrice(tx, id)
		if err != nil {
			return err
		}
		out = *before
		out.SetCharges(c)
		out.UpdatedBy, out.UpdatedAt = actor, time.Now()
		if err := tx.Model(&domain.Price{}).Where("id = ?", id).Updates(map[string]any{
			"rate_bps": c.RateBps, "fixed_fee": c.FixedFee, "min_fee": c.MinFee, "max_fee": c.MaxFee, "allow_below_cost": c.AllowBelowCost,
			"updated_by": actor, "updated_at": out.UpdatedAt,
		}).Error; err != nil {
			return err
		}
		after := out
		return tx.Create(&domain.PriceChange{
			PriceID: id, Currency: out.Currency, Action: domain.PriceUpdated,
			Before: before, After: &after, ActorID: actor, Reason: reason, ChangedAt: time.Now(),
		}).Error
	})
	if err != nil {
		return nil, err
	}
	return &out, nil
}

func (r *PricingRepository) DeletePrice(ctx context.Context, id, actor, reason string) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		before, err := lockPrice(tx, id)
		if err != nil {
			return err
		}
		if err := tx.Delete(&domain.Price{}, "id = ?", id).Error; err != nil {
			return err
		}
		return tx.Create(&domain.PriceChange{
			PriceID: id, Currency: before.Currency, Action: domain.PriceDeleted,
			Before: before, ActorID: actor, Reason: reason, ChangedAt: time.Now(),
		}).Error
	})
}

func (r *PricingRepository) ListPriceChanges(ctx context.Context, currency string, limit int) ([]domain.PriceChange, error) {
	q := r.db.WithContext(ctx)
	if currency != "" {
		q = q.Where("currency = ?", currency)
	}
	var out []domain.PriceChange
	err := q.Order("changed_at DESC").Order("id").Limit(limit).Find(&out).Error
	return out, err
}

func (r *PricingRepository) Current(ctx context.Context, kind string) ([]domain.Setting, error) {
	var out []domain.Setting
	newest := r.db.Model(&domain.Setting{}).Select("MAX(id)").Where("kind = ?", kind).Group("key")
	err := r.db.WithContext(ctx).Where("id IN (?) AND NOT removed", newest).Order("key").Find(&out).Error
	return out, err
}

func (r *PricingRepository) Save(ctx context.Context, s *domain.Setting) error {
	return r.db.WithContext(ctx).Create(s).Error
}

func (r *PricingRepository) History(ctx context.Context, kind string, limit int) ([]domain.Setting, error) {
	var out []domain.Setting
	err := r.db.WithContext(ctx).Where("kind = ?", kind).Order("id DESC").Limit(limit).Find(&out).Error
	return out, err
}

// lockPrice reads a row FOR UPDATE so concurrent changes are recorded in order.
func lockPrice(tx *gorm.DB, id string) (*domain.Price, error) {
	var p domain.Price
	err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", id).Take(&p).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, domain.ErrPriceNotFound
	}
	return &p, err
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

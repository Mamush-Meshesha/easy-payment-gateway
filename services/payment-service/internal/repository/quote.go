package repository

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"payment-gateway/payment-service/internal/domain"
)

type QuoteRepositoryImpl struct {
	db *gorm.DB
}

func NewQuoteRepository(db *gorm.DB) domain.QuoteRepository {
	return &QuoteRepositoryImpl{db: db}
}

func (r *QuoteRepositoryImpl) CreateQuote(ctx context.Context, q *domain.Quote) error {
	return r.db.WithContext(ctx).Create(q).Error
}

func (r *QuoteRepositoryImpl) GetQuote(ctx context.Context, id, merchantID uuid.UUID, environment string) (*domain.Quote, error) {
	var q domain.Quote
	err := r.db.WithContext(ctx).Where("id = ? AND merchant_id = ? AND environment = ?", id, merchantID, environment).Take(&q).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &q, nil
}

func (r *QuoteRepositoryImpl) ListQuotes(ctx context.Context, merchantID uuid.UUID, environment string, limit, offset int) ([]domain.Quote, int64, error) {
	q := r.db.WithContext(ctx).Model(&domain.Quote{}).Where("merchant_id = ? AND environment = ?", merchantID, environment)
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var out []domain.Quote
	err := q.Order("created_at DESC, id DESC").Limit(limit).Offset(offset).Find(&out).Error
	return out, total, err
}

func (r *QuoteRepositoryImpl) UseQuote(ctx context.Context, id, paymentID uuid.UUID, now time.Time) error {
	res := r.db.WithContext(ctx).Model(&domain.Quote{}).
		Where("id = ? AND payment_id IS NULL AND expires_at > ?", id, now).Update("payment_id", paymentID)
	if res.Error == nil && res.RowsAffected == 0 {
		return domain.ErrQuoteInvalid
	}
	return res.Error
}

func (r *QuoteRepositoryImpl) AnnounceExpired(ctx context.Context, since, now time.Time, limit int) (int, error) {
	var quotes []domain.Quote
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// Skip rows another instance is announcing.
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE", Options: "SKIP LOCKED"}).
			Where("payment_id IS NULL AND checkout_session_id IS NULL AND expired_event_at IS NULL AND expires_at >= ? AND expires_at < ?", since, now).
			Order("expires_at").Limit(limit).Find(&quotes).Error; err != nil {
			return err
		}
		for i := range quotes {
			if err := tx.Create(quotes[i].ExpiredEvent()).Error; err != nil {
				return err
			}
			if err := tx.Model(&quotes[i]).Update("expired_event_at", now).Error; err != nil {
				return err
			}
		}
		return nil
	})
	return len(quotes), err
}

func (r *QuoteRepositoryImpl) PruneQuotes(ctx context.Context, expiredBefore time.Time) (int64, error) {
	res := r.db.WithContext(ctx).Where("payment_id IS NULL AND expires_at < ?", expiredBefore).Delete(&domain.Quote{})
	return res.RowsAffected, res.Error
}

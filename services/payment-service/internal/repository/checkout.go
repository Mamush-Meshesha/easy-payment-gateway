package repository

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"payment-gateway/payment-service/internal/domain"
)

type CheckoutRepositoryImpl struct{ db *gorm.DB }

func NewCheckoutRepository(db *gorm.DB) domain.CheckoutRepository {
	return &CheckoutRepositoryImpl{db: db}
}

func (r *CheckoutRepositoryImpl) Create(ctx context.Context, s *domain.CheckoutSession) (*domain.CheckoutSession, error) {
	res := r.db.WithContext(ctx).Clauses(clause.OnConflict{DoNothing: true}).Create(s)
	if res.Error != nil || res.RowsAffected == 1 {
		return s, res.Error
	}
	var before domain.CheckoutSession
	err := r.db.WithContext(ctx).Where("merchant_id = ? AND idempotency_key = ?", s.MerchantID, s.IdempotencyKey).Take(&before).Error
	return &before, err
}

func (r *CheckoutRepositoryImpl) Get(ctx context.Context, id uuid.UUID) (*domain.CheckoutSession, error) {
	var s domain.CheckoutSession
	err := r.db.WithContext(ctx).Where("id = ?", id).Take(&s).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, domain.ErrCheckoutNotFound
	}
	return &s, err
}

func (r *CheckoutRepositoryImpl) Payments(ctx context.Context, sessionID uuid.UUID) ([]domain.Payment, error) {
	var out []domain.Payment
	err := r.db.WithContext(ctx).Where("checkout_session_id = ?", sessionID).Order("created_at DESC, id DESC").Find(&out).Error
	return out, err
}

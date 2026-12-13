package repository

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"payment-gateway/provider-service/internal/domain"
)

type asyncResultStore struct{ db *gorm.DB }

func NewAsyncResultStore(db *gorm.DB) domain.AsyncResultStore { return &asyncResultStore{db: db} }

func (s *asyncResultStore) Save(ctx context.Context, r *domain.AsyncResult) error {
	return s.db.WithContext(ctx).Clauses(clause.OnConflict{DoNothing: true}).Create(r).Error
}

func (s *asyncResultStore) Get(ctx context.Context, ref string) (*domain.AsyncResult, error) {
	var r domain.AsyncResult
	err := s.db.WithContext(ctx).Where("ref = ?", ref).Take(&r).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &r, nil
}

func (s *asyncResultStore) Booked(ctx context.Context, provider, currency string, before time.Time) ([]domain.AsyncResult, error) {
	var out []domain.AsyncResult
	err := s.db.WithContext(ctx).Where("provider = ? AND currency = ? AND status = ? AND received_at < ?", provider, currency, domain.StatusSuccess, before).
		Order("received_at, ref").Find(&out).Error
	return out, err
}

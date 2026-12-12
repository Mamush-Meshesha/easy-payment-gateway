package repository

import (
	"context"
	"errors"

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

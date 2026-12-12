package repository

import (
	"context"
	"errors"
	"payment-gateway/provider-service/internal/domain"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type providerRepositoryImpl struct {
	db *gorm.DB
}

func NewProviderRepository(db *gorm.DB) domain.ProviderRepository {
	return &providerRepositoryImpl{db: db}
}

func (r *providerRepositoryImpl) CreateProvider(ctx context.Context, provider *domain.Provider) error {
	return r.db.WithContext(ctx).Create(provider).Error
}

func (r *providerRepositoryImpl) GetProviderByID(ctx context.Context, id uuid.UUID) (*domain.Provider, error) {
	var provider domain.Provider
	err := r.db.WithContext(ctx).Preload("Capabilities").First(&provider, "id = ?", id).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, domain.ErrProviderNotFound
		}
		return nil, err
	}
	return &provider, nil
}

func (r *providerRepositoryImpl) GetProviderByCode(ctx context.Context, code string) (*domain.Provider, error) {
	var provider domain.Provider
	err := r.db.WithContext(ctx).Preload("Capabilities").First(&provider, "code = ?", code).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, domain.ErrProviderNotFound
		}
		return nil, err
	}
	return &provider, nil
}

func (r *providerRepositoryImpl) ListProviders(ctx context.Context) ([]domain.Provider, error) {
	var providers []domain.Provider
	err := r.db.WithContext(ctx).Preload("Capabilities").Order("code").Find(&providers).Error
	return providers, err
}

func (r *providerRepositoryImpl) SetStatus(ctx context.Context, id uuid.UUID, c domain.StatusChange) (bool, error) {
	res := r.db.WithContext(ctx).Model(&domain.Provider{}).
		Where("id = ? AND status = ?", id, c.From).
		Updates(map[string]any{"status": c.To, "status_reason": c.Reason, "status_changed_at": c.At, "status_changed_by": c.ActorID})
	return res.RowsAffected == 1, res.Error
}

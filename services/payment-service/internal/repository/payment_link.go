package repository

import (
	"errors"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"payment-gateway/payment-service/internal/domain"
)

type paymentLinkRepositoryImpl struct {
	db *gorm.DB
}

func NewPaymentLinkRepository(db *gorm.DB) domain.PaymentLinkRepository {
	return &paymentLinkRepositoryImpl{db: db}
}

func (r *paymentLinkRepositoryImpl) CreateLink(link *domain.PaymentLink) error {
	return r.db.Create(link).Error
}

func (r *paymentLinkRepositoryImpl) GetLinkBySlug(slug string) (*domain.PaymentLink, error) {
	var link domain.PaymentLink
	if err := r.db.Where("slug = ?", slug).First(&link).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errors.New("payment link not found")
		}
		return nil, err
	}
	return &link, nil
}

func (r *paymentLinkRepositoryImpl) GetLinkByID(id uuid.UUID) (*domain.PaymentLink, error) {
	var link domain.PaymentLink
	if err := r.db.Where("id = ?", id).First(&link).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errors.New("payment link not found")
		}
		return nil, err
	}
	return &link, nil
}

func (r *paymentLinkRepositoryImpl) ListLinks(merchantID uuid.UUID, limit, offset int) ([]domain.PaymentLink, error) {
	var links []domain.PaymentLink
	query := r.db.Model(&domain.PaymentLink{})
	if merchantID != uuid.Nil {
		query = query.Where("merchant_id = ?", merchantID)
	}
	if limit <= 0 {
		limit = 50
	}
	if err := query.Order("created_at desc").Limit(limit).Offset(offset).Find(&links).Error; err != nil {
		return nil, err
	}
	return links, nil
}

func (r *paymentLinkRepositoryImpl) UpdateLinkStatus(id uuid.UUID, status domain.PaymentLinkStatus) error {
	return r.db.Model(&domain.PaymentLink{}).Where("id = ?", id).Updates(map[string]interface{}{
		"status":     status,
		"updated_at": time.Now(),
	}).Error
}

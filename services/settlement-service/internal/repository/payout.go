package repository

import (
	"context"
	"errors"
	"payment-gateway/settlement-service/internal/domain"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type PayoutRepositoryImpl struct {
	db *gorm.DB
}

func NewPayoutRepository(db *gorm.DB) domain.PayoutRepository {
	return &PayoutRepositoryImpl{db: db}
}

func (r *PayoutRepositoryImpl) CreatePayout(ctx context.Context, payout *domain.Payout) error {
	return r.db.WithContext(ctx).Create(payout).Error
}

func (r *PayoutRepositoryImpl) GetPayoutByID(ctx context.Context, id uuid.UUID) (*domain.Payout, error) {
	var p domain.Payout
	if err := r.db.WithContext(ctx).First(&p, "id = ?", id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil // Return nil if not found
		}
		return nil, err
	}
	return &p, nil
}

func (r *PayoutRepositoryImpl) GetPayoutByIdempotencyKey(ctx context.Context, merchantID uuid.UUID, idempotencyKey string) (*domain.Payout, error) {
	var p domain.Payout
	if err := r.db.WithContext(ctx).First(&p, "merchant_id = ? AND idempotency_key = ?", merchantID, idempotencyKey).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &p, nil
}

func (r *PayoutRepositoryImpl) UpdatePayoutState(ctx context.Context, id uuid.UUID, expectedState domain.PayoutState, newState domain.PayoutState, providerRef *string) error {
	updates := map[string]interface{}{
		"status": newState,
	}
	if providerRef != nil {
		updates["provider_reference"] = *providerRef
	}

	result := r.db.WithContext(ctx).Model(&domain.Payout{}).
		Where("id = ? AND status = ?", id, expectedState).
		Updates(updates)

	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return errors.New("optimistic lock failure or payout not found")
	}
	return nil
}

func (r *PayoutRepositoryImpl) SetPayoutRail(ctx context.Context, id uuid.UUID, rail string) error {
	res := r.db.WithContext(ctx).Model(&domain.Payout{}).
		Where("id = ? AND status = ?", id, domain.StateSubmitting).Update("rail", rail)
	if res.Error == nil && res.RowsAffected == 0 {
		return errors.New("payout is not being submitted")
	}
	return res.Error
}

func (r *PayoutRepositoryImpl) GetPayoutsPaginated(ctx context.Context, merchantID uuid.UUID, limit int, offset int) ([]*domain.Payout, error) {
	var payouts []*domain.Payout
	err := r.db.WithContext(ctx).
		Where("merchant_id = ?", merchantID).
		Order("created_at DESC").
		Limit(limit).
		Offset(offset).
		Find(&payouts).Error
	return payouts, err
}

func (r *PayoutRepositoryImpl) CountPayouts(ctx context.Context, merchantID uuid.UUID) (int64, error) {
	var count int64
	err := r.db.WithContext(ctx).Model(&domain.Payout{}).Where("merchant_id = ?", merchantID).Count(&count).Error
	return count, err
}

func (r *PayoutRepositoryImpl) ListPayoutsToResolve(ctx context.Context, states []domain.PayoutState, notBefore, notAfter time.Time, after uuid.UUID, limit int) ([]*domain.Payout, error) {
	var payouts []*domain.Payout
	err := r.db.WithContext(ctx).
		Where("status IN ? AND updated_at <= ? AND id > ?", states, notAfter, after).
		Where("status = ? OR resolve_until >= ? OR (resolve_until IS NULL AND updated_at >= ?)", domain.StateReleasing, time.Now(), notBefore).
		Order("id").
		Limit(limit).
		Find(&payouts).Error
	return payouts, err
}

func (r *PayoutRepositoryImpl) ListMerchantPayouts(ctx context.Context, merchantID uuid.UUID, environment string, limit, offset int) ([]*domain.Payout, int64, error) {
	q := r.db.WithContext(ctx).Model(&domain.Payout{}).Where("merchant_id = ? AND environment = ?", merchantID, environment)
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var payouts []*domain.Payout
	err := q.Order("created_at DESC").Limit(limit).Offset(offset).Find(&payouts).Error
	return payouts, total, err
}

func (r *PayoutRepositoryImpl) TaxRateFor(ctx context.Context, country string, on time.Time) (*domain.TaxRate, error) {
	var t domain.TaxRate
	err := r.db.WithContext(ctx).
		Where("country = ? AND effective_from <= ?", country, on).
		Order("effective_from DESC").Take(&t).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &t, nil
}

func (r *PayoutRepositoryImpl) SetPayoutFee(ctx context.Context, id uuid.UUID, fee int64) error {
	return r.db.WithContext(ctx).Model(&domain.Payout{}).Where("id = ?", id).Update("fee", fee).Error
}

func (r *PayoutRepositoryImpl) HeldForPayments(ctx context.Context, merchantID uuid.UUID, environment, currency string) (int64, error) {
	var total int64
	err := r.db.WithContext(ctx).Model(&domain.Payout{}).
		Select("COALESCE(SUM(amount), 0)").
		Where("merchant_id = ? AND environment = ? AND currency = ? AND payment_id IS NOT NULL", merchantID, environment, currency).
		Where("status IN ? OR (status = ? AND reported_state <> ?)",
			[]domain.PayoutState{domain.StateFundsReserved, domain.StateSubmitting, domain.StateProcessing, domain.StateUnknown},
			domain.StateCompleted, domain.StateCompleted).
		Scan(&total).Error
	return total, err
}

func (r *PayoutRepositoryImpl) GetPaymentPayout(ctx context.Context, paymentID uuid.UUID, attempt int32) (*domain.Payout, error) {
	var p domain.Payout
	err := r.db.WithContext(ctx).Take(&p, "payment_id = ? AND payment_attempt = ?", paymentID, attempt).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &p, nil
}

func (r *PayoutRepositoryImpl) ListNewPaymentPayouts(ctx context.Context, after uuid.UUID, limit int) ([]*domain.Payout, error) {
	var payouts []*domain.Payout
	err := r.db.WithContext(ctx).
		Where("payment_id IS NOT NULL AND status = ? AND id > ?", domain.StateCreated, after).
		Order("id").Limit(limit).Find(&payouts).Error
	return payouts, err
}

func (r *PayoutRepositoryImpl) ListUnreportedPayouts(ctx context.Context, after uuid.UUID, limit int) ([]*domain.Payout, error) {
	var payouts []*domain.Payout
	err := r.db.WithContext(ctx).
		Where("payment_id IS NOT NULL AND status <> ? AND reported_state <> status AND id > ?", domain.StateCreated, after).
		Order("id").Limit(limit).Find(&payouts).Error
	return payouts, err
}

func (r *PayoutRepositoryImpl) SetReportedState(ctx context.Context, id uuid.UUID, state domain.PayoutState) error {
	// UpdateColumn keeps updated_at: the status worker goes by it.
	return r.db.WithContext(ctx).Model(&domain.Payout{}).Where("id = ?", id).UpdateColumn("reported_state", state).Error
}

func (r *PayoutRepositoryImpl) ListEndedPayouts(ctx context.Context, environment string, after time.Time, afterID string, before time.Time, limit int) ([]*domain.Payout, error) {
	var out []*domain.Payout
	err := r.db.WithContext(ctx).
		Where("environment = ? AND status IN ? AND updated_at < ?", environment, []domain.PayoutState{domain.StateCompleted, domain.StateFailed, domain.StateReleased}, before).
		Where("updated_at > ? OR (updated_at = ? AND CAST(id AS text) > ?)", after, after, afterID).
		Order("updated_at, id").Limit(limit).Find(&out).Error
	return out, err
}

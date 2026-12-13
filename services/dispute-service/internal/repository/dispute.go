package repository

import (
	"errors"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"payment-gateway/dispute-service/internal/domain"
)

type DisputeRepositoryImpl struct {
	db *gorm.DB
}

func NewDisputeRepository(db *gorm.DB) domain.DisputeRepository {
	return &DisputeRepositoryImpl{db: db}
}

func (r *DisputeRepositoryImpl) CreateDispute(dispute *domain.Dispute) error {
	return r.db.Create(dispute).Error
}

func (r *DisputeRepositoryImpl) GetDispute(id uuid.UUID) (*domain.Dispute, error) {
	var d domain.Dispute
	if err := r.db.First(&d, "id = ?", id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, domain.ErrDisputeNotFound
		}
		return nil, err
	}
	return &d, nil
}

func (r *DisputeRepositoryImpl) ListDisputes(merchantID uuid.UUID, environment string, limit, offset int) ([]*domain.Dispute, int64, error) {
	query := r.db.Model(&domain.Dispute{}).Where("merchant_id = ? AND environment = ?", merchantID, environment)
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var disputes []*domain.Dispute
	err := query.Order("created_at desc").Limit(limit).Offset(offset).Find(&disputes).Error
	return disputes, total, err
}

func (r *DisputeRepositoryImpl) UpdateMoney(d *domain.Dispute) error {
	return r.db.Model(&domain.Dispute{}).Where("id = ?", d.ID).Updates(map[string]interface{}{
		"hold_amount": d.HoldAmount, "hold_currency": d.HoldCurrency, "fx_rate": d.FxRate, "money_state": d.MoneyState,
	}).Error
}

func (r *DisputeRepositoryImpl) ListUnsettled(limit int) ([]*domain.Dispute, error) {
	var out []*domain.Dispute
	err := r.db.Where("money_state IN ? OR (money_state = ? AND status NOT IN ?)",
		[]domain.MoneyState{domain.MoneyPending, domain.MoneyHolding}, domain.MoneyHeld, domain.OpenStatuses).
		Order("updated_at").Limit(limit).Find(&out).Error
	return out, err
}

func (r *DisputeRepositoryImpl) TransitionStatus(id uuid.UUID, from []domain.DisputeStatus, to domain.DisputeStatus) (bool, error) {
	res := r.db.Model(&domain.Dispute{}).Where("id = ? AND status IN ?", id, from).Update("status", to)
	return res.RowsAffected == 1, res.Error
}

func (r *DisputeRepositoryImpl) AddEvidence(evidence *domain.Evidence) error {
	return r.db.Create(evidence).Error
}

func (r *DisputeRepositoryImpl) ListEvidence(disputeID uuid.UUID) ([]*domain.Evidence, error) {
	var evs []*domain.Evidence
	err := r.db.Where("dispute_id = ?", disputeID).Order("created_at asc").Find(&evs).Error
	return evs, err
}

func (r *DisputeRepositoryImpl) GetDisputesByStatus(status domain.DisputeStatus) ([]*domain.Dispute, error) {
	var disputes []*domain.Dispute
	err := r.db.Where("status = ?", status).Find(&disputes).Error
	return disputes, err
}

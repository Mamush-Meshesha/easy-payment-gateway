package repository

import (
	"context"
	"time"

	"payment-gateway/payment-service/internal/domain"

	"gorm.io/gorm"
)

type MovementRepositoryImpl struct{ db *gorm.DB }

func NewMovementRepository(db *gorm.DB) *MovementRepositoryImpl {
	return &MovementRepositoryImpl{db: db}
}

// A domestic payment has no legs: its provider and time are on the payment and
// in its history.
const movementsSQL = `
SELECT * FROM (
	SELECT CAST(p.id AS text) AS id, 'COLLECTION' AS kind, p.id AS payment_id, COALESCE(p.corridor_id, '') AS corridor_id,
		COALESCE(NULLIF(l.provider_code, ''), CAST(p.provider_id AS text), '') AS partner, p.amount, p.currency,
		COALESCE(p.provider_tx_id, '') AS ref1, COALESCE(p.provider_ref, '') AS ref2, p.status <> 'SUCCEEDED' AS failed,
		COALESCE(l.completed_at, (SELECT MIN(h.created_at) FROM payment_state_histories h WHERE h.payment_id = p.id AND h.to_status = p.status), p.updated_at) AS at,
		p.updated_at AS changed_at
	FROM payments p LEFT JOIN payment_legs l ON l.payment_id = p.id AND l.leg = 'COLLECTION'
	WHERE p.environment = @env AND p.status IN ('SUCCEEDED', 'FAILED', 'CANCELLED', 'EXPIRED') AND p.updated_at >= @after AND p.updated_at < @before
	UNION ALL
	SELECT CAST(r.id AS text), 'REFUND', p.id, COALESCE(p.corridor_id, ''), COALESCE(NULLIF(l.provider_code, ''), CAST(p.provider_id AS text), ''),
		r.amount, r.currency, COALESCE(r.provider_refund_id, ''), '', r.status <> 'REFUNDED', r.updated_at, r.updated_at
	FROM refunds r JOIN payments p ON p.id = r.payment_id LEFT JOIN payment_legs l ON l.payment_id = p.id AND l.leg = 'COLLECTION'
	WHERE r.environment = @env AND r.status IN ('REFUNDED', 'FAILED') AND r.updated_at >= @after AND r.updated_at < @before
	UNION ALL
	SELECT CAST(p.id AS text) || ':return', 'RETURN', p.id, COALESCE(p.corridor_id, ''), COALESCE(l.provider_code, ''),
		l.amount, l.currency, COALESCE(l.external_ref, ''), '', l.status <> 'COMPLETED', l.completed_at, l.completed_at
	FROM payment_legs l JOIN payments p ON p.id = l.payment_id
	WHERE p.environment = @env AND l.leg = 'RETURN' AND l.status = 'COMPLETED' AND l.completed_at >= @after AND l.completed_at < @before
) m
WHERE (m.partner <> '' OR NOT m.failed) AND (m.changed_at > @after OR m.id > @id)
ORDER BY m.changed_at, m.id LIMIT @limit`

func (r *MovementRepositoryImpl) ListMovements(ctx context.Context, environment string, after time.Time, afterID string, before time.Time, limit int) ([]domain.Movement, error) {
	var out []domain.Movement
	err := r.db.WithContext(ctx).Raw(movementsSQL, map[string]any{"env": environment, "after": after, "id": afterID, "before": before, "limit": limit}).Scan(&out).Error
	return out, err
}

// MarkReconciled leaves updated_at alone: nothing about the money changed.
func (r *MovementRepositoryImpl) MarkReconciled(ctx context.Context, payments []domain.ReconciledPayment) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		for _, p := range payments {
			if err := tx.Model(&domain.Payment{}).Where("id = ? AND reconciled_at IS NULL", p.PaymentID).UpdateColumn("reconciled_at", p.At).Error; err != nil {
				return err
			}
			for _, c := range p.Costs {
				if err := tx.Model(&domain.PaymentLeg{}).Where("payment_id = ? AND leg = ?", p.PaymentID, c.Leg).
					UpdateColumns(map[string]any{"cost_amount": c.Amount, "cost_currency": c.Currency, "cost_source": domain.CostActual}).Error; err != nil {
					return err
				}
			}
		}
		return nil
	})
}

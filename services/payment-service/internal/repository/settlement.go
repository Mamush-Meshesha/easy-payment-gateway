package repository

import (
	"context"
	"errors"
	"fmt"
	"time"

	"payment-gateway/payment-service/internal/domain"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type SettlementRepositoryImpl struct {
	db *gorm.DB
}

func NewSettlementRepository(db *gorm.DB) *SettlementRepositoryImpl {
	return &SettlementRepositoryImpl{db: db}
}

// credited joins each payment to its SETTLEMENT leg, which holds what the merchant was credited.
func (r *SettlementRepositoryImpl) credited(ctx context.Context, environment string) *gorm.DB {
	return r.db.WithContext(ctx).Table("payments").
		Joins("JOIN payment_legs s ON s.payment_id = payments.id AND s.leg = ?", domain.LegSettlement).
		Where("payments.environment = ?", environment)
}

func (r *SettlementRepositoryImpl) ListPayoutsDue(ctx context.Context, environment string, after uuid.UUID, limit int) ([]domain.PayoutDue, error) {
	var due []domain.PayoutDue
	err := r.credited(ctx, environment).
		Joins("LEFT JOIN payment_legs o ON o.payment_id = payments.id AND o.leg = ?", domain.LegPayout).
		Select(`payments.id AS payment_id, payments.merchant_id, s.amount, s.currency,
			payments.payout_attempt + 1 AS attempt, payments.retry_at, payments.payout_timeout_min AS timeout_min`).
		Where("s.status = ? AND payments.id > ?", domain.LegCompleted, after).
		Where("(payments.settlement_status = ? AND o.id IS NULL) OR (payments.settlement_status = ? AND o.status = ? AND (payments.return_at IS NULL OR payments.return_at > ?))",
			domain.SettlementSettled, domain.SettlementFailed, domain.LegFailed, time.Now()).
		Order("payments.id").Limit(limit).Scan(&due).Error
	return due, err
}

func (r *SettlementRepositoryImpl) ListReturnsDue(ctx context.Context, after uuid.UUID, limit int) ([]uuid.UUID, error) {
	var ids []uuid.UUID
	err := r.db.WithContext(ctx).Model(&domain.Payment{}).
		Where("settlement_status IN ? AND return_at <= ? AND id > ?", []string{domain.SettlementFailed, domain.SettlementReturnPending}, time.Now(), after).
		Order("id").Limit(limit).Pluck("id", &ids).Error
	return ids, err
}

func (r *SettlementRepositoryImpl) UnpaidAmount(ctx context.Context, merchantID uuid.UUID, environment, currency string) (int64, error) {
	return sumUnpaid(r.credited(ctx, environment), merchantID, currency)
}

func (r *SettlementRepositoryImpl) OwedInBalance(ctx context.Context, merchantID uuid.UUID, environment, currency string) (int64, error) {
	return sumUnpaid(r.credited(ctx, environment).Where("NOT payments.payout_held"), merchantID, currency)
}

func sumUnpaid(q *gorm.DB, merchantID uuid.UUID, currency string) (int64, error) {
	var total int64
	err := q.Select("COALESCE(SUM(s.amount), 0)").
		Where("payments.merchant_id = ? AND s.currency = ? AND payments.settlement_status NOT IN ?", merchantID, currency,
			[]string{domain.SettlementPaidOut, domain.SettlementReturned, domain.SettlementReturnFailed}).
		Scan(&total).Error
	return total, err
}

func (r *SettlementRepositoryImpl) RecordPayout(ctx context.Context, u domain.PayoutUpdate) error {
	next, ok := domain.SettlementStatusForPayout(u.Status)
	if !ok {
		return fmt.Errorf("%w: payout status %q", domain.ErrInvalidState, u.Status)
	}
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var p domain.Payment
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Take(&p, "id = ?", u.PaymentID).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return domain.ErrPaymentNotFound
		}
		if err != nil {
			return err
		}
		var legs []domain.PaymentLeg
		if err := tx.Where("payment_id = ? AND leg IN ?", p.ID, []string{domain.LegSettlement, domain.LegPayout}).Find(&legs).Error; err != nil {
			return err
		}
		var settled, payout *domain.PaymentLeg
		newAttempt := false
		for i := range legs {
			if legs[i].Leg == domain.LegSettlement {
				settled = &legs[i]
			} else {
				payout = &legs[i]
			}
		}
		if settled == nil || settled.Status != domain.LegCompleted {
			return fmt.Errorf("%w: payment %s is not settled", domain.ErrInvalidState, p.ID)
		}
		switch {
		case p.SettlementStatus != domain.SettlementSettled && p.SettlementStatus != domain.SettlementFailed && p.SettlementStatus != domain.SettlementPaidOut:
			return fmt.Errorf("%w: payment %s is %s", domain.ErrInvalidState, p.ID, p.SettlementStatus)
		case u.Attempt == p.PayoutAttempt && payout != nil:
			if payout.Status == u.Status && (u.Status != domain.LegPending || u.FundsHeld == p.PayoutHeld) {
				return nil // already recorded
			}
			if payout.Status != domain.LegPending {
				return fmt.Errorf("%w: payout %d of payment %s is already %s", domain.ErrInvalidState, u.Attempt, p.ID, payout.Status)
			}
		case u.Attempt == p.PayoutAttempt+1 && u.Status == domain.LegPending && (payout == nil || payout.Status == domain.LegFailed):
			// A new payout starts; a failed one's outcome makes room for it.
			p.PayoutAttempt, p.RetryAt, newAttempt = u.Attempt, nil, true
		default:
			return fmt.Errorf("%w: payment %s is not waiting for payout %d", domain.ErrInvalidState, p.ID, u.Attempt)
		}

		leg := p.PayoutLeg(domain.PaymentLeg{
			PaymentID: p.ID, Leg: domain.LegPayout, Status: u.Status, ProviderCode: u.ProviderCode, ExternalRef: u.ExternalRef,
			Amount: settled.Amount, Currency: settled.Currency, NewAttempt: newAttempt,
		}, u.Fee, newAttempt)
		if u.Status != domain.LegPending {
			now := time.Now()
			leg.CompletedAt = &now
		}
		if err := upsertLeg(tx, leg); err != nil {
			return err
		}
		p.SettlementStatus = next
		switch u.Status {
		case domain.LegFailed:
			p.PayoutFailed(time.Now())
			if err := tx.Create(p.SettlementEvent(domain.EventPayoutFailed)).Error; err != nil {
				return err
			}
		case domain.LegCompleted:
			p.RetryAt, p.ReturnAt = nil, nil
			if err := tx.Create(p.SettlementEvent(domain.EventPaidOut)).Error; err != nil {
				return err
			}
		}
		// The new version makes a writer holding the old settlement status start again.
		return tx.Model(&domain.Payment{}).Where("id = ?", p.ID).Updates(map[string]interface{}{
			"settlement_status": p.SettlementStatus, "payout_attempt": p.PayoutAttempt, "retry_at": p.RetryAt, "return_at": p.ReturnAt,
			"payout_held": u.Status == domain.LegPending && u.FundsHeld, "version": gorm.Expr("version + 1"),
		}).Error
	})
}

func (r *SettlementRepositoryImpl) ListSettlementsDue(ctx context.Context, environment string, after uuid.UUID, limit int) ([]domain.SettlementDue, error) {
	var due []domain.SettlementDue
	err := r.credited(ctx, environment).
		Select(`payments.id AS payment_id, payments.corridor_id, payments.currency AS source_currency,
			payments.amount - payments.fee_amount AS source_amount, s.currency AS target_currency, s.amount AS target_amount`).
		Where("s.status = ? AND payments.settlement_status = ? AND payments.status = ? AND payments.id > ?",
			domain.LegPending, domain.SettlementPending, domain.StateSucceeded, after).
		Order("payments.id").Limit(limit).Scan(&due).Error
	return due, err
}

func (r *SettlementRepositoryImpl) CompleteSettlement(ctx context.Context, paymentID uuid.UUID, partner, reference string) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var p domain.Payment
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Take(&p, "id = ?", paymentID).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return domain.ErrPaymentNotFound
		}
		if err != nil {
			return err
		}
		var leg domain.PaymentLeg
		err = tx.Take(&leg, "payment_id = ? AND leg = ?", p.ID, domain.LegSettlement).Error
		switch {
		case errors.Is(err, gorm.ErrRecordNotFound):
			return fmt.Errorf("%w: payment %s has no settlement", domain.ErrInvalidState, p.ID)
		case err != nil:
			return err
		case leg.Status == domain.LegCompleted:
			return nil // already recorded
		case p.Status != domain.StateSucceeded || p.SettlementStatus != domain.SettlementPending:
			return fmt.Errorf("%w: payment %s is %s", domain.ErrInvalidState, p.ID, p.SettlementStatus)
		}
		now := time.Now()
		if err := upsertLeg(tx, domain.PaymentLeg{
			PaymentID: p.ID, Leg: domain.LegSettlement, Status: domain.LegCompleted, ProviderCode: partner, ExternalRef: reference, CompletedAt: &now,
		}); err != nil {
			return err
		}
		p.SettlementStatus = domain.SettlementSettled
		if err := tx.Create(p.SettlementEvent(domain.EventSettled)).Error; err != nil {
			return err
		}
		return tx.Model(&domain.Payment{}).Where("id = ?", p.ID).
			Updates(map[string]interface{}{"settlement_status": p.SettlementStatus, "version": gorm.Expr("version + 1")}).Error
	})
}

func (r *SettlementRepositoryImpl) ExpectSettlement(ctx context.Context, paymentID uuid.UUID, at time.Time) error {
	return r.db.WithContext(ctx).Model(&domain.PaymentLeg{}).
		Where("payment_id = ? AND leg = ? AND status = ?", paymentID, domain.LegSettlement, domain.LegPending).
		Update("expected_at", at).Error
}

func (r *SettlementRepositoryImpl) PayoutOutcomes(ctx context.Context, paymentIDs []uuid.UUID) ([]domain.PayoutOutcome, error) {
	var out []domain.PayoutOutcome
	err := r.db.WithContext(ctx).Table("payments").
		Joins("LEFT JOIN payment_legs o ON o.payment_id = payments.id AND o.leg = ? AND o.status = ?", domain.LegPayout, domain.LegCompleted).
		Select("payments.id AS payment_id, payments.settlement_status, o.completed_at AS paid_at").
		Where("payments.id IN ?", paymentIDs).Scan(&out).Error
	return out, err
}

func (r *SettlementRepositoryImpl) ListRevenueDue(ctx context.Context, after uuid.UUID, limit int) ([]domain.Payment, error) {
	var due []domain.Payment
	err := r.db.WithContext(ctx).
		Where("settlement_status = ? AND revenue_shared_at IS NULL AND fee_amount > tax_amount AND id > ?", domain.SettlementPaidOut, after).
		Order("id").Limit(limit).Find(&due).Error
	return due, err
}

// MarkRevenueShared leaves the version alone: nothing else writes this column.
func (r *SettlementRepositoryImpl) MarkRevenueShared(ctx context.Context, paymentID uuid.UUID, at time.Time) error {
	return r.db.WithContext(ctx).Model(&domain.Payment{}).Where("id = ?", paymentID).UpdateColumn("revenue_shared_at", at).Error
}

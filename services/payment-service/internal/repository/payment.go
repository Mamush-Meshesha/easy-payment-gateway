package repository

import (
	"context"
	"errors"
	"payment-gateway/payment-service/internal/domain"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type PaymentRepositoryImpl struct {
	db *gorm.DB
}

func NewPaymentRepository(db *gorm.DB) domain.PaymentRepository {
	return &PaymentRepositoryImpl{db: db}
}

func (r *PaymentRepositoryImpl) CreatePaymentWithIdempotency(ctx context.Context, p *domain.Payment, history *domain.PaymentStateHistory, idem *domain.IdempotencyKey, payloadHash string) (*domain.Payment, error) {
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// 1. Attempt to insert Idempotency Key
		idem.PayloadHash = payloadHash
		tx.SavePoint("before_idem")
		if err := tx.Create(idem).Error; err != nil {
			tx.RollbackTo("before_idem")
			var pgErr *pgconn.PgError
			isUniqueErr := false
			if errors.As(err, &pgErr) && pgErr.Code == "23505" {
				isUniqueErr = true
			}
			if err != nil && (strings.Contains(err.Error(), "UNIQUE constraint failed") || strings.Contains(err.Error(), "duplicate key value")) {
				isUniqueErr = true
			}

			if isUniqueErr {
				// Idempotency key already exists. We must fetch the existing payment ID.
				var existingIdem domain.IdempotencyKey
				if err := tx.Where("merchant_id = ? AND idempotency_key = ?", idem.MerchantID, idem.IdempotencyKey).First(&existingIdem).Error; err != nil {
					return err
				}

				if existingIdem.PayloadHash != payloadHash {
					return domain.ErrIdempotencyMismatch
				}

				if existingIdem.PaymentID == nil {
					// Extremely unlikely edge case: Idempotency row exists but no payment ID.
					return errors.New("idempotency record exists but payment ID is null")
				}

				// Payload hashes match — true idempotent replay. Mutate p to existing payment and signal caller.
				var existingPayment domain.Payment
				if err := tx.First(&existingPayment, "id = ?", *existingIdem.PaymentID).Error; err != nil {
					return err
				}
				*p = existingPayment
				return domain.ErrIdempotentHit
			}
			return err
		}

		// 2. Insert Payment
		if err := tx.Create(p).Error; err != nil {
			return err
		}

		// 3. Link Idempotency Key to Payment
		idem.PaymentID = &p.ID
		if err := tx.Save(idem).Error; err != nil {
			return err
		}

		// 4. Insert History
		if err := tx.Create(history).Error; err != nil {
			return err
		}

		return nil
	})

	return p, err
}

func (r *PaymentRepositoryImpl) GetPaymentByID(ctx context.Context, id uuid.UUID, environment string) (*domain.Payment, error) {
	var p domain.Payment
	query := r.db.WithContext(ctx).Where("id = ?", id)
	if environment != "" {
		query = query.Where("environment = ?", environment)
	}
	if err := query.First(&p).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, domain.ErrPaymentNotFound
		}
		return nil, err
	}
	return &p, nil
}

func (r *PaymentRepositoryImpl) GetPaymentStatuses(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]domain.PaymentState, error) {
	var rows []struct {
		ID     uuid.UUID
		Status domain.PaymentState
	}
	if err := r.db.WithContext(ctx).Model(&domain.Payment{}).Select("id, status").Where("id IN ?", ids).Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make(map[uuid.UUID]domain.PaymentState, len(rows))
	for _, p := range rows {
		out[p.ID] = p.Status
	}
	return out, nil
}

// ForgetMsisdns leaves payments alone that may still need the number.
func (r *PaymentRepositoryImpl) ForgetMsisdns(ctx context.Context, before time.Time) (int64, error) {
	res := r.db.WithContext(ctx).Model(&domain.Payment{}).
		Where("created_at < ? AND payer_msisdn <> '' AND status IN ?", before,
			[]domain.PaymentState{domain.StateSucceeded, domain.StateFailed, domain.StateCancelled, domain.StateExpired}).
		UpdateColumn("payer_msisdn", "")
	return res.RowsAffected, errors.Join(res.Error, domain.ForgetMsisdnsElsewhere(ctx, before))
}

// SealMsisdns encrypts phone numbers stored before they were encrypted.
func SealMsisdns(db *gorm.DB) (int64, error) {
	var done int64
	for {
		var rows []domain.Payment
		err := db.Select("id", "payer_msisdn").Where("payer_msisdn <> '' AND payer_msisdn NOT LIKE 'enc:%' AND payer_msisdn NOT LIKE 'reg:%'").Limit(500).Find(&rows).Error
		if err != nil || len(rows) == 0 {
			return done, err
		}
		for _, p := range rows {
			if err := db.Model(&domain.Payment{}).Where("id = ?", p.ID).UpdateColumn("payer_msisdn", p.PayerMsisdn).Error; err != nil {
				return done, err
			}
			done++
		}
	}
}

func (r *PaymentRepositoryImpl) ListPayments(ctx context.Context, q domain.PaymentQuery) ([]*domain.Payment, error) {
	query := r.db.WithContext(ctx)
	if q.MerchantID != uuid.Nil {
		query = query.Where("merchant_id = ?", q.MerchantID)
	}
	if q.Environment != "" {
		query = query.Where("environment = ?", q.Environment)
	}
	if q.Status != "" {
		query = query.Where("status = ?", q.Status)
	}
	if q.Currency != "" {
		query = query.Where("currency = ?", q.Currency)
	}
	if q.PaymentMethod != "" {
		query = query.Where("payment_method = ?", q.PaymentMethod)
	}
	if q.Reference != "" {
		if id, err := uuid.Parse(q.Reference); err == nil {
			query = query.Where("id = ?", id)
		} else {
			query = query.Where("merchant_reference = ?", q.Reference)
		}
	}
	switch q.SettlementStatus {
	case "":
	case domain.SettlementReturn:
		query = query.Where("settlement_status IN ?", []string{domain.SettlementReturnPending, domain.SettlementReturned, domain.SettlementReturnFailed})
	default:
		query = query.Where("settlement_status = ?", q.SettlementStatus)
	}
	if q.CreatedFrom != nil {
		query = query.Where("created_at >= ?", *q.CreatedFrom)
	}
	if q.CreatedTo != nil {
		query = query.Where("created_at < ?", *q.CreatedTo)
	}
	// Keyset paging on the sort key itself; ids alone are random and cannot page.
	if q.After != nil {
		query = query.Where("(created_at, id) < (?, ?)", q.After.CreatedAt, q.After.ID)
	}

	var payments []*domain.Payment
	if err := query.Order("created_at DESC, id DESC").Limit(q.Limit).Find(&payments).Error; err != nil {
		return nil, err
	}
	return payments, nil
}

func (r *PaymentRepositoryImpl) GetCorridorPayments(ctx context.Context, environment string, from, to time.Time, limit int) ([]domain.CorridorPayment, bool, error) {
	var payments []domain.Payment
	if err := r.db.WithContext(ctx).
		Where("environment = ? AND is_cross_border AND corridor_id <> '' AND created_at >= ? AND created_at < ?", environment, from, to).
		Order("created_at, id").Limit(limit + 1).Find(&payments).Error; err != nil {
		return nil, false, err
	}
	truncated := len(payments) > limit
	if truncated {
		payments = payments[:limit]
	}
	if len(payments) == 0 {
		return []domain.CorridorPayment{}, false, nil
	}
	ids := make([]uuid.UUID, len(payments))
	for i := range payments {
		ids[i] = payments[i].ID
	}
	var legs []domain.PaymentLeg
	if err := r.db.WithContext(ctx).Where("payment_id IN ?", ids).Find(&legs).Error; err != nil {
		return nil, false, err
	}
	byPayment := make(map[uuid.UUID][]domain.PaymentLeg, len(payments))
	for _, l := range legs {
		byPayment[l.PaymentID] = append(byPayment[l.PaymentID], l)
	}
	out := make([]domain.CorridorPayment, 0, len(payments))
	for i := range payments {
		if m, ok := domain.MeasureCorridorPayment(&payments[i], byPayment[payments[i].ID]); ok {
			out = append(out, m)
		}
	}
	return out, truncated, nil
}

func (r *PaymentRepositoryImpl) GetPaymentStats(ctx context.Context, merchantID uuid.UUID, environment string, from, to time.Time) (*domain.PaymentStats, error) {
	scope := r.db.WithContext(ctx).Model(&domain.Payment{}).
		Where("environment = ? AND created_at >= ? AND created_at < ?", environment, from, to)
	if merchantID != uuid.Nil {
		scope = scope.Where("merchant_id = ?", merchantID)
	}
	succeeded := string(domain.StateSucceeded)

	stats := &domain.PaymentStats{}
	if err := scope.Session(&gorm.Session{}).
		Select(`currency,
			COALESCE(SUM(amount) FILTER (WHERE status = ?), 0) AS succeeded_amount,
			COUNT(*) FILTER (WHERE status = ?) AS succeeded_count,
			COALESCE(SUM(refunded_amount), 0) AS refunded_amount,
			COALESCE(SUM(fee_amount) FILTER (WHERE status = ?), 0) AS fee_amount`, succeeded, succeeded, succeeded).
		Group("currency").Order("succeeded_amount DESC").
		Scan(&stats.Currencies).Error; err != nil {
		return nil, err
	}
	if err := scope.Session(&gorm.Session{}).
		Select("status, COUNT(*) AS count").Group("status").Order("count DESC").
		Scan(&stats.Statuses).Error; err != nil {
		return nil, err
	}
	if err := scope.Session(&gorm.Session{}).
		Select(`date_trunc('day', created_at AT TIME ZONE 'UTC') AS date, currency,
			COALESCE(SUM(amount) FILTER (WHERE status = ?), 0) AS succeeded_amount,
			COUNT(*) FILTER (WHERE status = ?) AS succeeded_count,
			COUNT(*) AS total_count`, succeeded, succeeded).
		Group("1, currency").Order("1, currency").
		Scan(&stats.Daily).Error; err != nil {
		return nil, err
	}
	// Same canonical form as domain.MethodEnabled: letters and digits, upper case.
	if err := scope.Session(&gorm.Session{}).
		Select(`UPPER(REGEXP_REPLACE(COALESCE(payment_method, ''), '[^A-Za-z0-9]', '', 'g')) AS method,
			COUNT(*) AS total_count,
			COUNT(*) FILTER (WHERE status = ?) AS succeeded_count,
			COUNT(*) FILTER (WHERE status = ?) AS failed_count`, succeeded, string(domain.StateFailed)).
		Group("method").Order("total_count DESC").
		Scan(&stats.Methods).Error; err != nil {
		return nil, err
	}
	if err := scope.Session(&gorm.Session{}).Where("provider_id IS NOT NULL").
		Select(`provider_id::text AS provider_id,
			COUNT(*) AS total_count,
			COUNT(*) FILTER (WHERE status = ?) AS succeeded_count,
			COUNT(*) FILTER (WHERE status = ?) AS failed_count`, succeeded, string(domain.StateFailed)).
		Group("provider_id").Order("total_count DESC").
		Scan(&stats.Providers).Error; err != nil {
		return nil, err
	}
	return stats, nil
}

func (r *PaymentRepositoryImpl) SucceededVolume(ctx context.Context, merchantID uuid.UUID, environment, currency string, since time.Time) (int64, error) {
	var total int64
	err := r.db.WithContext(ctx).Model(&domain.Payment{}).
		Where("merchant_id = ? AND environment = ? AND currency = ? AND status = ? AND created_at >= ?",
			merchantID, environment, currency, string(domain.StateSucceeded), since).
		Select("COALESCE(SUM(amount), 0)").Scan(&total).Error
	return total, err
}

func (r *PaymentRepositoryImpl) GetPaymentStateHistory(ctx context.Context, paymentID uuid.UUID) ([]domain.PaymentStateHistory, error) {
	var rows []domain.PaymentStateHistory
	err := r.db.WithContext(ctx).Where("payment_id = ?", paymentID).Order("created_at ASC").Find(&rows).Error
	return rows, err
}

func (r *PaymentRepositoryImpl) PruneIdempotencyKeys(ctx context.Context, olderThan time.Time) (int64, error) {
	// Execute raw SQL or GORM delete. We don't have RLS on idempotency keys (no merchant context needed),
	// but it's safe to just delete by created_at.
	res := r.db.WithContext(ctx).Where("created_at < ?", olderThan).Delete(&domain.IdempotencyKey{})
	return res.RowsAffected, res.Error
}

func (r *PaymentRepositoryImpl) GetIdempotencyKey(ctx context.Context, merchantID uuid.UUID, key string) (*domain.IdempotencyKey, error) {
	var i domain.IdempotencyKey
	if err := r.db.WithContext(ctx).First(&i, "merchant_id = ? AND idempotency_key = ?", merchantID, key).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil // No error, just not found
		}
		return nil, err
	}
	return &i, nil
}

func (r *PaymentRepositoryImpl) UpdatePaymentState(ctx context.Context, payment *domain.Payment, history *domain.PaymentStateHistory, outboxEvent *domain.OutboxEvent) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// Optimistic Concurrency Control
		res := tx.Model(&domain.Payment{}).
			Where("id = ? AND version = ?", payment.ID, payment.Version).
			Updates(map[string]interface{}{
				"status":         payment.Status,
				"version":        payment.Version + 1,
				"provider_id":    payment.ProviderID,
				"payment_method": payment.PaymentMethod,
				"payer_msisdn":   payment.PayerMsisdn,
				"payer_country":  payment.PayerCountry,
				"ip_address":     payment.IPAddress,
				"checkout_url":   payment.CheckoutURL,
				"provider_tx_id": payment.ProviderTxID,
				"provider_ref":   payment.ProviderRef,
				// cross-border
				"is_cross_border":     payment.IsCrossBorder,
				"corridor_id":         payment.CorridorID,
				"settlement_currency": payment.SettlementCurrency,
				"settlement_amount":   payment.SettlementAmount,
				"fx_lock_id":          payment.FxLockID,
				"fx_rate":             payment.FxRate,
				"fee_amount":          payment.FeeAmount,
				"tax_amount":          payment.TaxAmount,
				"tax_country":         payment.TaxCountry,
				"margin":              payment.Margin,
				"expected_costs":      domain.CostsColumn(payment.ExpectedCosts),
				"priced_at":           payment.PricedAt,
				"quote_id":            payment.QuoteID,
				"settlement_status":   payment.SettlementStatus,
				"collect_until":       payment.CollectUntil,
				"payout_timeout_min":  payment.PayoutTimeoutMin,
				"payout_retries":      payment.PayoutRetries,
				"return_after_min":    payment.ReturnAfterMin,
				"return_at":           payment.ReturnAt,
				"return_attempt":      payment.ReturnAttempt,
				"return_fx_result":    payment.ReturnFxResult,
			})

		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return domain.ErrOptimisticLockFailed
		}

		if payment.SettlementStatus == domain.SettlementReturned {
			// Only a return changes it here; refunds keep their own count.
			if err := tx.Model(&domain.Payment{}).Where("id = ?", payment.ID).UpdateColumn("refunded_amount", payment.RefundedAmount).Error; err != nil {
				return err
			}
		}

		payment.Version++

		for _, leg := range payment.TakeLegChanges() {
			if err := upsertLeg(tx, leg); err != nil {
				return err
			}
		}

		for _, e := range payment.TakeEvents() {
			if err := tx.Create(e).Error; err != nil {
				return err
			}
		}

		if history != nil {
			if err := tx.Create(history).Error; err != nil {
				return err
			}
		}

		if outboxEvent != nil {
			if err := tx.Create(outboxEvent).Error; err != nil {
				return err
			}
		}

		return nil
	})
}

func (r *PaymentRepositoryImpl) CreateRefundWithIdempotency(ctx context.Context, ref *domain.Refund, history *domain.RefundStateHistory, idem *domain.IdempotencyKey, payloadHash string, payment *domain.Payment) (*domain.Refund, error) {
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// 1. Check/Insert Idempotency Key
		idem.PayloadHash = payloadHash
		tx.SavePoint("before_idem")
		if err := tx.Create(idem).Error; err != nil {
			tx.RollbackTo("before_idem")
			var pgErr *pgconn.PgError
			isUniqueErr := false
			if errors.As(err, &pgErr) && pgErr.Code == "23505" {
				isUniqueErr = true
			}
			if err != nil && (strings.Contains(err.Error(), "UNIQUE constraint failed") || strings.Contains(err.Error(), "duplicate key value")) {
				isUniqueErr = true
			}

			if isUniqueErr {
				// Idempotent hit on refund! Wait, we don't store refund ID in IdempotencyKey struct...
				// Wait! IdempotencyKey has PaymentID. We should probably just return ErrIdempotencyMismatch if the hash doesn't match.
				// Since we didn't add RefundID to IdempotencyKey, let's look it up by idempotencyKey string directly from Refund table.
				var existingIdem domain.IdempotencyKey
				if err := tx.Where("merchant_id = ? AND idempotency_key = ?", idem.MerchantID, idem.IdempotencyKey).First(&existingIdem).Error; err != nil {
					return err
				}
				if existingIdem.PayloadHash != payloadHash {
					return domain.ErrIdempotencyMismatch
				}
				// Fetch refund by idempotency key string
				var existingRefund domain.Refund
				if err := tx.Where("idempotency_key = ?", idem.IdempotencyKey).First(&existingRefund).Error; err != nil {
					return err
				}
				*ref = existingRefund
				return domain.ErrIdempotentHit
			}
			return err
		}

		// 2. Update Payment RefundedAmount (OCC)
		if payment != nil {
			res := tx.Model(&domain.Payment{}).
				Where("id = ? AND version = ?", payment.ID, payment.Version).
				Updates(map[string]interface{}{
					"refunded_amount": payment.RefundedAmount,
					"version":         payment.Version + 1,
				})
			if res.Error != nil {
				return res.Error
			}
			if res.RowsAffected == 0 {
				return domain.ErrOptimisticLockFailed
			}
			payment.Version++
		}

		// 3. Insert Refund
		if err := tx.Create(ref).Error; err != nil {
			return err
		}

		// 4. Insert History
		if err := tx.Create(history).Error; err != nil {
			return err
		}

		return nil
	})

	return ref, err
}

func (r *PaymentRepositoryImpl) GetRefundByKey(ctx context.Context, merchantID uuid.UUID, key string) (*domain.Refund, error) {
	var ref domain.Refund
	err := r.db.WithContext(ctx).Take(&ref, "merchant_id = ? AND idempotency_key = ?", merchantID, key).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &ref, nil
}

func (r *PaymentRepositoryImpl) GetRefundByID(ctx context.Context, id uuid.UUID, environment string) (*domain.Refund, error) {
	var ref domain.Refund
	query := r.db.WithContext(ctx).Where("id = ?", id)
	if environment != "" {
		query = query.Where("environment = ?", environment)
	}
	if err := query.First(&ref).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errors.New("refund not found")
		}
		return nil, err
	}
	return &ref, nil
}

func (r *PaymentRepositoryImpl) UpdateRefundState(ctx context.Context, ref *domain.Refund, history *domain.RefundStateHistory, outboxEvent *domain.OutboxEvent) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// Optimistic Concurrency Control
		res := tx.Model(&domain.Refund{}).
			Where("id = ? AND version = ?", ref.ID, ref.Version).
			Updates(map[string]interface{}{
				"status":             ref.Status,
				"provider_refund_id": ref.ProviderRefundID,
				"reason":             ref.Reason,
				"version":            ref.Version + 1,
			})

		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return domain.ErrOptimisticLockFailed
		}

		ref.Version++

		// A failed refund moved no money: release the amount it reserved on the
		// payment so the merchant can refund again.
		if ref.Status == domain.RefundStateFailed {
			rel := tx.Model(&domain.Payment{}).
				Where("id = ? AND refunded_amount >= ?", ref.PaymentID, ref.Amount).
				Updates(map[string]interface{}{
					"refunded_amount": gorm.Expr("refunded_amount - ?", ref.Amount),
					"version":         gorm.Expr("version + 1"),
				})
			if rel.Error != nil {
				return rel.Error
			}
			if rel.RowsAffected == 0 {
				return errors.New("failed refund: reserved amount not found on payment")
			}
		}

		if history != nil {
			if err := tx.Create(history).Error; err != nil {
				return err
			}
		}

		if outboxEvent != nil {
			if err := tx.Create(outboxEvent).Error; err != nil {
				return err
			}
		}

		return nil
	})
}

func (r *PaymentRepositoryImpl) GetRefundsPaginated(ctx context.Context, merchantID uuid.UUID, environment string, paymentID *uuid.UUID, limit int, offset int) ([]*domain.Refund, error) {
	var refunds []*domain.Refund
	query := r.db.WithContext(ctx).Where("merchant_id = ?", merchantID)
	if environment != "" {
		query = query.Where("environment = ?", environment)
	}
	if paymentID != nil {
		query = query.Where("payment_id = ?", *paymentID)
	}

	err := query.Order("created_at DESC").Limit(limit).Offset(offset).Find(&refunds).Error
	return refunds, err
}

func (r *PaymentRepositoryImpl) CountRefunds(ctx context.Context, merchantID uuid.UUID, environment string, paymentID *uuid.UUID) (int64, error) {
	var count int64
	query := r.db.WithContext(ctx).Model(&domain.Refund{})
	if merchantID != uuid.Nil {
		query = query.Where("merchant_id = ?", merchantID)
	}
	if environment != "" {
		query = query.Where("environment = ?", environment)
	}
	if paymentID != nil {
		query = query.Where("payment_id = ?", *paymentID)
	}
	err := query.Count(&count).Error
	return count, err
}

// upsertLeg writes a payment leg; one row per (payment, leg). A later change
// merges into the row: status always moves on, other fields only when the
// change carries a value, so an update never erases an earlier reference or
// cost. StartedAt is set once.
func upsertLeg(tx *gorm.DB, leg domain.PaymentLeg) error {
	if leg.ID == uuid.Nil {
		leg.ID = uuid.Must(uuid.NewV7())
	}
	if leg.StartedAt.IsZero() {
		leg.StartedAt = time.Now()
	}
	keepText := func(col string) clause.Assignment {
		return clause.Assignment{Column: clause.Column{Name: col},
			Value: gorm.Expr("COALESCE(NULLIF(excluded." + col + ", ''), payment_legs." + col + ")")}
	}
	keepNum := func(col string) clause.Assignment {
		return clause.Assignment{Column: clause.Column{Name: col},
			Value: gorm.Expr("CASE WHEN excluded." + col + " <> 0 THEN excluded." + col + " ELSE payment_legs." + col + " END")}
	}
	if leg.NewAttempt {
		if err := tx.Model(&domain.PaymentLeg{}).Where("payment_id = ? AND leg = ?", leg.PaymentID, leg.Leg).
			Updates(map[string]interface{}{"external_ref": "", "completed_at": nil}).Error; err != nil {
			return err
		}
	}
	return tx.Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "payment_id"}, {Name: "leg"}},
		DoUpdates: clause.Set{
			{Column: clause.Column{Name: "status"}, Value: gorm.Expr("excluded.status")},
			keepText("provider_code"), keepText("external_ref"), keepText("currency"), keepText("cost_currency"), keepText("cost_source"),
			keepNum("amount"), keepNum("cost_amount"),
			{Column: clause.Column{Name: "completed_at"}, Value: gorm.Expr("COALESCE(excluded.completed_at, payment_legs.completed_at)")},
		},
	}).Create(&leg).Error
}

// GetPaymentLegs returns a payment's legs in order of start.
func (r *PaymentRepositoryImpl) GetPaymentLegs(ctx context.Context, paymentID uuid.UUID) ([]domain.PaymentLeg, error) {
	var legs []domain.PaymentLeg
	err := r.db.WithContext(ctx).Where("payment_id = ?", paymentID).Order("started_at").Find(&legs).Error
	return legs, err
}

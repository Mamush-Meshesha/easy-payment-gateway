package engine

import (
	"context"
	"time"

	"github.com/google/uuid"
)

// Movement is money that moved between countries, for reconciliation-service.
// With a PaymentID it is that payment's settlement, confirmed by the bank that
// carried it; else it is the transfer on one of our bank accounts.
type Movement struct {
	ID        string
	PaymentID *uuid.UUID
	Bank      string // BIC
	Out       bool
	Amount    int64
	Currency  string
	MessageID string
	Reference string
	ChangedAt time.Time
}

// Payments whose countries were set off against each other in full have no
// instruction: netting settled them.
const movementsSQL = `
SELECT * FROM (
	SELECT CAST(p.id AS text) AS id, p.id AS payment_id, '' AS bank, FALSE AS out, p.dst_amount AS amount, p.dst_currency AS currency,
		'' AS message_id, '' AS reference, COALESCE(i.resolved_at, p.netted_at) AS changed_at
	FROM liquidity_payments p LEFT JOIN liquidity_instructions i ON i.id = p.instruction_id
	WHERE p.environment = @env AND p.netted_at IS NOT NULL AND p.settled_at IS NOT NULL AND (p.instruction_id IS NULL OR i.status = 'CONFIRMED')
	UNION ALL
	SELECT CAST(i.id AS text) || ':out', NULL, a.bic, TRUE, i.sold_amount, i.from_currency, i.message_id, i.reference, i.resolved_at
	FROM liquidity_instructions i JOIN liquidity_bank_accounts a ON a.environment = i.environment AND a.country = i.from_country AND a.currency = i.from_currency
	WHERE i.environment = @env AND i.status = 'CONFIRMED'
	UNION ALL
	SELECT CAST(i.id AS text) || ':in', NULL, a.bic, FALSE, i.bought_amount, i.to_currency, i.message_id, i.reference, i.resolved_at
	FROM liquidity_instructions i JOIN liquidity_bank_accounts a ON a.environment = i.environment AND a.country = i.to_country AND a.currency = i.to_currency
	WHERE i.environment = @env AND i.status = 'CONFIRMED'
) m
WHERE m.changed_at < @before AND (m.changed_at > @after OR (m.changed_at = @after AND m.id > @id))
ORDER BY m.changed_at, m.id LIMIT @limit`

// Movements returns what was confirmed after the given place and before a time, oldest first.
func (e *Engine) Movements(ctx context.Context, env string, after time.Time, afterID string, before time.Time, limit int) ([]Movement, error) {
	if err := validEnvironment(env); err != nil {
		return nil, err
	}
	var out []Movement
	err := e.db.WithContext(ctx).Raw(movementsSQL, map[string]any{"env": env, "after": after, "id": afterID, "before": before, "limit": limit}).Scan(&out).Error
	return out, err
}

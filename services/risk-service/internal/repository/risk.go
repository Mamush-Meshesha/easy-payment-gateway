package repository

import (
	"context"
	"payment-gateway/risk-service/internal/domain"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type RiskRepositoryImpl struct {
	db *gorm.DB
}

func NewRiskRepository(db *gorm.DB) domain.RiskRuleRepository {
	return &RiskRepositoryImpl{db: db}
}

func (r *RiskRepositoryImpl) GetActiveRules(ctx context.Context) ([]domain.RiskRule, error) {
	var rules []domain.RiskRule
	if err := r.db.WithContext(ctx).Where("is_active = ?", true).Order("priority DESC").Find(&rules).Error; err != nil {
		return nil, err
	}
	return rules, nil
}

func (r *RiskRepositoryImpl) CreateRule(ctx context.Context, rule *domain.RiskRule) error {
	return r.db.WithContext(ctx).Create(rule).Error
}

func (r *RiskRepositoryImpl) RecordDecision(ctx context.Context, decision *domain.RiskDecision) error {
	// The user explicitly stated: "The synchronous risk response must NOT wait unnecessarily for an audit INSERT."
	// However, they also stated "every risk decision must eventually become durably persisted."
	// Normally, we'd fire an event to Kafka or a background goroutine for async insert.
	// Since this repository is a synchronous abstraction, we will handle async in the Service layer,
	// and this just does the DB write.
	return r.db.WithContext(ctx).Create(decision).Error
}

// ListRules returns every rule, active or not, highest priority first.
func (r *RiskRepositoryImpl) ListRules(ctx context.Context) ([]domain.RiskRule, error) {
	var rules []domain.RiskRule
	err := r.db.WithContext(ctx).Order("priority DESC, created_at").Find(&rules).Error
	return rules, err
}

// SetRuleActive switches a rule on or off and records who did it.
func (r *RiskRepositoryImpl) SetRuleActive(ctx context.Context, id uuid.UUID, active bool, actor string) (*domain.RiskRule, error) {
	res := r.db.WithContext(ctx).Model(&domain.RiskRule{}).Where("id = ?", id).
		Updates(map[string]interface{}{"is_active": active, "updated_by": actor, "version": gorm.Expr("version + 1")})
	if res.Error != nil {
		return nil, res.Error
	}
	if res.RowsAffected == 0 {
		return nil, domain.ErrRuleNotFound
	}
	var rule domain.RiskRule
	if err := r.db.WithContext(ctx).First(&rule, "id = ?", id).Error; err != nil {
		return nil, err
	}
	return &rule, nil
}

// ListDecisions is one merchant's decisions in one environment, newest first.
func (r *RiskRepositoryImpl) ListDecisions(ctx context.Context, q domain.DecisionQuery) (*domain.DecisionPage, error) {
	scope := r.db.WithContext(ctx).Model(&domain.RiskDecision{}).
		Where("merchant_id = ? AND environment = ?", q.MerchantID, q.Environment)

	page := &domain.DecisionPage{Decisions: []domain.RiskDecision{}, ByAction: map[domain.RiskAction]int64{}}
	var counts []struct {
		ActionTaken domain.RiskAction
		N           int64
	}
	if err := scope.Session(&gorm.Session{}).Select("action_taken, count(*) AS n").Group("action_taken").Scan(&counts).Error; err != nil {
		return nil, err
	}
	for _, c := range counts {
		page.ByAction[c.ActionTaken] = c.N
		page.Total += c.N
	}
	err := scope.Session(&gorm.Session{}).Order("created_at DESC").Limit(q.Limit).Offset(q.Offset).Find(&page.Decisions).Error
	return page, err
}

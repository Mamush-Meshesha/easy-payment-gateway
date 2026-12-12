package service

import (
	"errors"
	"strings"
	"testing"

	"payment-gateway/risk-service/internal/domain"

	"github.com/google/uuid"
)

// A rule that cannot be evaluated must stop the payment, whatever its own
// action, and say which rule broke.
func TestEvaluate_ErroringRuleFailsClosed(t *testing.T) {
	eval := NewRuleEvaluator()
	req := &domain.CheckRiskRequest{Amount: 5000, Currency: "ETB"}
	// "amount > 'abc'": the value is not numeric, so evaluation errors.
	bad := domain.RuleCondition{Field: "amount", Operator: ">", Value: "abc"}
	allowAll := domain.RuleCondition{Field: "amount", Operator: ">", Value: float64(0)}

	cases := []struct {
		name string
		cond domain.RuleCondition
		act  domain.RiskAction
	}{
		{"malformed BLOCK rule", bad, domain.ActionBlock},
		{"malformed FLAG rule", bad, domain.ActionFlag},
		{"unknown operator", domain.RuleCondition{Field: "amount", Operator: "~=", Value: float64(1)}, domain.ActionReview},
		{"error inside OR with no match", domain.RuleCondition{Operator: "OR", Conditions: []domain.RuleCondition{
			{Field: "currency", Operator: "==", Value: "USD"}, bad}}, domain.ActionBlock},
		{"error inside NOT", domain.RuleCondition{Operator: "NOT", Conditions: []domain.RuleCondition{bad}}, domain.ActionBlock},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			broken := domain.RiskRule{ID: uuid.New(), Name: "broken", IsActive: true, Priority: 1, Action: tc.act, Condition: tc.cond}
			// A matching ALLOW rule alongside must not soften the outcome.
			ok := domain.RiskRule{ID: uuid.New(), Name: "allow", IsActive: true, Priority: 0, Action: domain.ActionAllow, Condition: allowAll}

			action, rule, err := eval.Evaluate(req, []domain.RiskRule{ok, broken})
			if action != domain.ActionBlock {
				t.Fatalf("action = %s, want BLOCK", action)
			}
			if rule == nil || rule.ID != broken.ID {
				t.Fatalf("triggered rule = %v, want the broken rule", rule)
			}
			var evalErr *domain.RuleEvaluationError
			if !errors.As(err, &evalErr) || evalErr.RuleID != broken.ID || !strings.Contains(err.Error(), "broken") {
				t.Fatalf("err = %v, want RuleEvaluationError naming the rule", err)
			}
		})
	}
}

// An OR whose other branch matches is a real match, not an error.
func TestEvaluate_OrMatchDespiteBranchError(t *testing.T) {
	eval := NewRuleEvaluator()
	req := &domain.CheckRiskRequest{Amount: 5000, Currency: "ETB"}
	cond := domain.RuleCondition{Operator: "OR", Conditions: []domain.RuleCondition{
		{Field: "amount", Operator: ">", Value: "abc"},
		{Field: "currency", Operator: "==", Value: "ETB"},
	}}
	action, _, err := eval.Evaluate(req, []domain.RiskRule{{IsActive: true, Action: domain.ActionFlag, Condition: cond}})
	if err != nil || action != domain.ActionFlag {
		t.Fatalf("got %s, %v; want FLAG, nil", action, err)
	}
}

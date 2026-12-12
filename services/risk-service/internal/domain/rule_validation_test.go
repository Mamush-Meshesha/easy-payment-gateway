package domain

import (
	"errors"
	"testing"
)

func leaf(field, op string, v interface{}) RuleCondition {
	return RuleCondition{Field: field, Operator: op, Value: v}
}

func TestValidateRule_AcceptsAndNormalises(t *testing.T) {
	r := &RiskRule{
		Name:   "  Big wallet payments ",
		Action: ActionReview,
		Condition: RuleCondition{Operator: "AND", Conditions: []RuleCondition{
			leaf("amount", ">=", float64(1000000)),
			leaf("payment_method", "IN", []interface{}{"telebirr", " mpesa"}),
		}},
	}
	if err := ValidateRule(r); err != nil {
		t.Fatalf("valid rule refused: %v", err)
	}
	if r.Name != "Big wallet payments" {
		t.Errorf("name not trimmed: %q", r.Name)
	}
	got := r.Condition.Conditions[1].Value.([]interface{})
	if got[0] != "TELEBIRR" || got[1] != "MPESA" {
		t.Errorf("payment methods not upper-cased: %v", got)
	}
}

func TestValidateRule_RefusesWhatCannotBeEvaluated(t *testing.T) {
	cases := map[string]*RiskRule{
		"unknown action":      {Name: "x1", Action: "CHALLENGE", Condition: leaf("amount", ">", float64(1))},
		"unknown field":       {Name: "x2", Action: ActionBlock, Condition: leaf("country", "==", "ET")},
		"text compared >":     {Name: "x3", Action: ActionBlock, Condition: leaf("currency", ">", "ETB")},
		"fractional amount":   {Name: "x4", Action: ActionBlock, Condition: leaf("amount", ">", 1.5)},
		"amount as text":      {Name: "x5", Action: ActionBlock, Condition: leaf("amount", "==", "100")},
		"empty IN":            {Name: "x6", Action: ActionBlock, Condition: leaf("currency", "IN", []interface{}{})},
		"empty AND":           {Name: "x7", Action: ActionBlock, Condition: RuleCondition{Operator: "AND"}},
		"NOT with two":        {Name: "x8", Action: ActionBlock, Condition: RuleCondition{Operator: "NOT", Conditions: []RuleCondition{leaf("amount", ">", float64(1)), leaf("amount", "<", float64(9))}}},
		"unknown operator":    {Name: "x9", Action: ActionBlock, Condition: leaf("amount", "~", float64(1))},
		"short name":          {Name: "x", Action: ActionBlock, Condition: leaf("amount", ">", float64(1))},
		"priority too high":   {Name: "x10", Priority: MaxRulePriority + 1, Action: ActionBlock, Condition: leaf("amount", ">", float64(1))},
		"EXISTS without bool": {Name: "x11", Action: ActionBlock, Condition: leaf("customer_id", "EXISTS", "yes")},
	}
	for name, r := range cases {
		if err := ValidateRule(r); !errors.Is(err, ErrInvalidRule) {
			t.Errorf("%s: got %v, want ErrInvalidRule", name, err)
		}
	}
}

func TestValidateRule_LimitsDepth(t *testing.T) {
	c := leaf("amount", ">", float64(1))
	for i := 0; i < MaxConditionDepth; i++ {
		c = RuleCondition{Operator: "NOT", Conditions: []RuleCondition{c}}
	}
	if err := ValidateRule(&RiskRule{Name: "deep", Action: ActionBlock, Condition: c}); !errors.Is(err, ErrInvalidRule) {
		t.Fatalf("got %v, want ErrInvalidRule for a too-deep rule", err)
	}
}

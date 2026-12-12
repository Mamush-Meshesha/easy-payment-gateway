package domain

import (
	"fmt"
	"math"
	"strings"
)

// Rule limits. A rule is stored only if every condition can be evaluated, so a
// bad rule is refused when it is written, never skipped while a payment waits.
const (
	MaxRuleNameLen     = 100
	MaxRulePriority    = 1000
	MaxConditionDepth  = 4
	MaxConditionLeaves = 20
	MaxListValues      = 100
	MaxTextValueLen    = 100
)

type fieldKind int

const (
	kindNumber fieldKind = iota
	kindText
)

// RuleFields are the payment fields a rule can test (see DefaultRuleEvaluator).
var RuleFields = map[string]fieldKind{
	"amount":         kindNumber, // minor units of the payment's currency
	"currency":       kindText,
	"payment_method": kindText,
	"customer_id":    kindText,
	"ip_address":     kindText,
	"merchant_id":    kindText,
}

// upperCaseFields are compared without regard to case: values are stored and
// evaluated in upper case.
var upperCaseFields = map[string]bool{"currency": true, "payment_method": true}

// NormalizeFieldValue gives the form a field is compared in.
func NormalizeFieldValue(field string, v interface{}) interface{} {
	if s, ok := v.(string); ok {
		s = strings.TrimSpace(s)
		if upperCaseFields[field] {
			s = strings.ToUpper(s)
		}
		return s
	}
	return v
}

var validActions = map[RiskAction]bool{ActionAllow: true, ActionFlag: true, ActionReview: true, ActionBlock: true}

// ValidateRule checks a new rule and normalises its text values in place.
func ValidateRule(r *RiskRule) error {
	r.Name = strings.TrimSpace(r.Name)
	if len(r.Name) < 2 || len(r.Name) > MaxRuleNameLen {
		return fmt.Errorf("%w: name must be 2 to %d characters", ErrInvalidRule, MaxRuleNameLen)
	}
	if r.Priority < 0 || r.Priority > MaxRulePriority {
		return fmt.Errorf("%w: priority must be 0 to %d", ErrInvalidRule, MaxRulePriority)
	}
	if !validActions[r.Action] {
		return fmt.Errorf("%w: action must be ALLOW, FLAG, REVIEW or BLOCK", ErrInvalidRule)
	}
	leaves := 0
	if err := validateCondition(&r.Condition, 1, &leaves); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidRule, err)
	}
	return nil
}

func validateCondition(c *RuleCondition, depth int, leaves *int) error {
	if depth > MaxConditionDepth {
		return fmt.Errorf("conditions nest deeper than %d levels", MaxConditionDepth)
	}
	switch c.Operator {
	case "AND", "OR", "NOT":
		if c.Field != "" || c.Value != nil {
			return fmt.Errorf("%s takes only conditions", c.Operator)
		}
		if c.Operator == "NOT" && len(c.Conditions) != 1 {
			return fmt.Errorf("NOT takes exactly one condition")
		}
		if len(c.Conditions) == 0 {
			return fmt.Errorf("%s needs at least one condition", c.Operator)
		}
		for i := range c.Conditions {
			if err := validateCondition(&c.Conditions[i], depth+1, leaves); err != nil {
				return err
			}
		}
		return nil
	}

	*leaves++
	if *leaves > MaxConditionLeaves {
		return fmt.Errorf("a rule may test at most %d conditions", MaxConditionLeaves)
	}
	if len(c.Conditions) > 0 {
		return fmt.Errorf("%s does not take nested conditions", c.Operator)
	}
	kind, ok := RuleFields[c.Field]
	if !ok {
		return fmt.Errorf("unknown field %q", c.Field)
	}

	switch c.Operator {
	case "EXISTS":
		if _, ok := c.Value.(bool); !ok {
			return fmt.Errorf("EXISTS needs true or false")
		}
	case ">", ">=", "<", "<=":
		if kind != kindNumber {
			return fmt.Errorf("%s compares numbers; %s is text", c.Operator, c.Field)
		}
		if !isWholeNumber(c.Value) {
			return fmt.Errorf("%s %s needs a whole number", c.Field, c.Operator)
		}
	case "==", "!=":
		v, err := scalar(c.Field, kind, c.Value)
		if err != nil {
			return err
		}
		c.Value = v
	case "IN", "NOT_IN":
		list, ok := c.Value.([]interface{})
		if !ok || len(list) == 0 || len(list) > MaxListValues {
			return fmt.Errorf("%s needs a list of 1 to %d values", c.Operator, MaxListValues)
		}
		for i, item := range list {
			v, err := scalar(c.Field, kind, item)
			if err != nil {
				return err
			}
			list[i] = v
		}
	default:
		return fmt.Errorf("unknown operator %q", c.Operator)
	}
	return nil
}

func scalar(field string, kind fieldKind, v interface{}) (interface{}, error) {
	if kind == kindNumber {
		if !isWholeNumber(v) {
			return nil, fmt.Errorf("%s needs a whole number", field)
		}
		return v, nil
	}
	s, ok := v.(string)
	if !ok || strings.TrimSpace(s) == "" || len(s) > MaxTextValueLen {
		return nil, fmt.Errorf("%s needs text of 1 to %d characters", field, MaxTextValueLen)
	}
	return NormalizeFieldValue(field, s), nil
}

// isWholeNumber: JSON numbers decode as float64; amounts are whole minor units.
func isWholeNumber(v interface{}) bool {
	f, ok := v.(float64)
	return ok && f >= 0 && f == math.Trunc(f) && f <= 1<<53
}

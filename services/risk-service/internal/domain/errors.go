package domain

import (
	"errors"
	"fmt"

	"github.com/google/uuid"
)

var (
	ErrRuleNotFound     = errors.New("risk rule not found")
	ErrInvalidCondition = errors.New("invalid rule condition configuration")
	ErrVelocityExceeded = errors.New("velocity limit exceeded")
	// ErrInvalidRule wraps the reason a rule was refused (see ValidateRule).
	ErrInvalidRule = errors.New("invalid risk rule")
)

// RuleEvaluationError: a rule could not be evaluated for a payment. The
// payment is blocked (fail closed) and this message is recorded as the reason.
type RuleEvaluationError struct {
	RuleID   uuid.UUID
	RuleName string
	Err      error
}

func (e *RuleEvaluationError) Error() string {
	return fmt.Sprintf("rule %q (%s) failed to evaluate: %v", e.RuleName, e.RuleID, e.Err)
}

func (e *RuleEvaluationError) Unwrap() error { return e.Err }

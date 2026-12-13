package service

import (
	"context"
	"time"

	"payment-gateway/payment-service/internal/domain"
)

// clears lets every payment go on.
type clears struct{}

func (clears) CheckPayment(context.Context, *domain.Payment, domain.PayerDetails, string) (*domain.ComplianceAnswer, error) {
	return &domain.ComplianceAnswer{Action: domain.ComplianceAllow}, nil
}

func (clears) CheckLimit(context.Context, domain.LimitRequest) (*domain.LimitAnswer, error) {
	return &domain.LimitAnswer{}, nil
}

func cleared() Option { return WithCompliance(clears{}, time.Hour) }

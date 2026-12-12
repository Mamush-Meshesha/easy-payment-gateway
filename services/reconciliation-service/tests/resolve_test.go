package tests

import (
	"context"
	"testing"

	"payment-gateway/reconciliation-service/internal/domain"
	"payment-gateway/reconciliation-service/internal/service"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

func TestResolveException_RecordsWhoAndWhyInOneStep(t *testing.T) {
	repo := new(mockRepo)
	svc := service.NewReconciliationService(repo, nil, nil)
	id := uuid.Must(uuid.NewV7())

	repo.On("ResolveException", mock.Anything, mock.MatchedBy(func(a *domain.ReconciliationExceptionAction) bool {
		return a.ExceptionID == id && a.Action == domain.ActionResolved && a.ResolvedBy == "admin-1" &&
			a.ResolutionReason == "Settled late by provider" && a.ResolutionReference == "TKT-9"
	})).Return(nil).Once()
	assert.NoError(t, svc.ResolveException(context.Background(), id.String(), "admin-1", "Settled late by provider", "TKT-9"))

	repo.On("ResolveException", mock.Anything, mock.Anything).Return(domain.ErrAlreadyResolved).Once()
	assert.ErrorIs(t, svc.ResolveException(context.Background(), id.String(), "admin-1", "again", ""), domain.ErrAlreadyResolved)

	assert.ErrorIs(t, svc.ResolveException(context.Background(), "not-a-uuid", "admin-1", "reason", ""), domain.ErrExceptionNotFound)
	_, err := svc.GetExceptions(context.Background(), "not-a-uuid", "", 10, 0)
	assert.ErrorIs(t, err, domain.ErrJobNotFound)
	repo.AssertExpectations(t)
}

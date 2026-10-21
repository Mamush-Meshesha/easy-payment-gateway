package tests

import (
	"context"
	"payment-gateway/reconciliation-service/internal/domain"
	"payment-gateway/reconciliation-service/internal/engine"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

// MockRepo
type mockRepo struct {
	mock.Mock
}

func (m *mockRepo) CreateStatement(ctx context.Context, statement *domain.ReconciliationStatement) error {
	return m.Called(ctx, statement).Error(0)
}
func (m *mockRepo) CreateJob(ctx context.Context, job *domain.ReconciliationJob) error {
	return m.Called(ctx, job).Error(0)
}
func (m *mockRepo) UpdateJob(ctx context.Context, job *domain.ReconciliationJob) error {
	return m.Called(ctx, job).Error(0)
}
func (m *mockRepo) CreateException(ctx context.Context, exception *domain.ReconciliationException) error {
	return m.Called(ctx, exception).Error(0)
}
func (m *mockRepo) CreateExceptionAction(ctx context.Context, action *domain.ReconciliationExceptionAction) error {
	return m.Called(ctx, action).Error(0)
}
func (m *mockRepo) UpdateExceptionStatus(ctx context.Context, exceptionID string, status domain.ExceptionStatus) error {
	return m.Called(ctx, exceptionID, status).Error(0)
}
func (m *mockRepo) GetJobs(ctx context.Context, limit, offset int) ([]domain.ReconciliationJob, error) {
	args := m.Called(ctx, limit, offset)
	return args.Get(0).([]domain.ReconciliationJob), args.Error(1)
}
func (m *mockRepo) GetExceptions(ctx context.Context, jobID string, limit, offset int) ([]domain.ReconciliationException, error) {
	args := m.Called(ctx, jobID, limit, offset)
	return args.Get(0).([]domain.ReconciliationException), args.Error(1)
}

// MockLedger
type mockLedger struct {
	mock.Mock
}

func (m *mockLedger) GetLedgerEntriesByReferences(ctx context.Context, providerID string, providerTxIDs []string) ([]domain.LedgerEntry, error) {
	args := m.Called(ctx, providerID, providerTxIDs)
	return args.Get(0).([]domain.LedgerEntry), args.Error(1)
}

func TestReconciliationEngine_MatchingLogic(t *testing.T) {
	providerID := uuid.New()
	jobID := uuid.New()

	records := []domain.ProviderRecord{
		{ProviderTransactionID: "txn-1", Amount: 100, Currency: "ETB", Status: "SUCCESS"}, // Match
		{ProviderTransactionID: "txn-2", Amount: 200, Currency: "ETB", Status: "SUCCESS"}, // Amount Mismatch
		{ProviderTransactionID: "txn-3", Amount: 300, Currency: "USD", Status: "SUCCESS"}, // Currency Mismatch
		{ProviderTransactionID: "txn-4", Amount: 400, Currency: "ETB", Status: "FAILED"},  // Status Mismatch
		{ProviderTransactionID: "txn-5", Amount: 500, Currency: "ETB", Status: "SUCCESS"}, // Missing in Ledger
		{ProviderTransactionID: "txn-1", Amount: 100, Currency: "ETB", Status: "SUCCESS"}, // Duplicate Provider Record
	}

	ledgerEntries := []domain.LedgerEntry{
		{ProviderTransactionID: "txn-1", Amount: 100, Currency: "ETB"},
		{ProviderTransactionID: "txn-2", Amount: 150, Currency: "ETB"},
		{ProviderTransactionID: "txn-3", Amount: 300, Currency: "ETB"},
		{ProviderTransactionID: "txn-4", Amount: 400, Currency: "ETB"},
	}

	repo := new(mockRepo)
	ledger := new(mockLedger)
	eng := engine.NewReconciliationEngine(repo, ledger)

	// Expectations
	repo.On("UpdateJob", mock.Anything, mock.AnythingOfType("*domain.ReconciliationJob")).Return(nil)

	// Expectations for Exceptions
	repo.On("CreateException", mock.Anything, mock.MatchedBy(func(e *domain.ReconciliationException) bool {
		return e.ExceptionType == domain.ExceptionDuplicateProviderRec
	})).Return(nil).Once()

	repo.On("CreateException", mock.Anything, mock.MatchedBy(func(e *domain.ReconciliationException) bool {
		return e.ExceptionType == domain.ExceptionAmountMismatch
	})).Return(nil).Once()

	repo.On("CreateException", mock.Anything, mock.MatchedBy(func(e *domain.ReconciliationException) bool {
		return e.ExceptionType == domain.ExceptionCurrencyMismatch
	})).Return(nil).Once()

	repo.On("CreateException", mock.Anything, mock.MatchedBy(func(e *domain.ReconciliationException) bool {
		return e.ExceptionType == domain.ExceptionStatusMismatch
	})).Return(nil).Once()

	repo.On("CreateException", mock.Anything, mock.MatchedBy(func(e *domain.ReconciliationException) bool {
		return e.ExceptionType == domain.ExceptionMissingInLedger
	})).Return(nil).Once()

	ledger.On("GetLedgerEntriesByReferences", mock.Anything, providerID.String(), mock.Anything).Return(ledgerEntries, nil)

	// Execute
	err := eng.Run(context.Background(), jobID, providerID, records)
	assert.NoError(t, err)

	repo.AssertExpectations(t)
	ledger.AssertExpectations(t)
}

func TestReconciliationEngine_FeeSkewAndTimingFloat(t *testing.T) {
	providerID := uuid.New()
	jobID := uuid.New()

	records := []domain.ProviderRecord{
		{ProviderTransactionID: "tx-fee-skew", Amount: 10000, Fee: 250, Currency: "ETB", Status: "SUCCESS"}, // Provider deducted 2.50 ETB fee
		{ProviderTransactionID: "tx-matched", Amount: 5000, Fee: 75, Currency: "ETB", Status: "SUCCESS"},    // Provider deducted 0.75 ETB fee
	}

	ledgerEntries := []domain.LedgerEntry{
		{ProviderTransactionID: "tx-fee-skew", Amount: 10000, Fee: 150, Currency: "ETB"},                     // Ledger expected 1.50 ETB fee -> Skew = 1.00 ETB > 0.01 threshold
		{ProviderTransactionID: "tx-matched", Amount: 5000, Fee: 75, Currency: "ETB"},                       // Exact match
		{ProviderTransactionID: "tx-timing-float", Amount: 8000, Fee: 120, Currency: "ETB", ReferenceID: uuid.New().String()}, // In ledger, but not in bank batch (Timing float)
	}

	repo := new(mockRepo)
	ledger := new(mockLedger)
	eng := engine.NewReconciliationEngine(repo, ledger)

	repo.On("UpdateJob", mock.Anything, mock.AnythingOfType("*domain.ReconciliationJob")).Return(nil)

	// Expect Fee Skew exception
	repo.On("CreateException", mock.Anything, mock.MatchedBy(func(e *domain.ReconciliationException) bool {
		return e.ExceptionType == domain.ExceptionFeeSkew && e.ProviderTransactionID == "tx-fee-skew"
	})).Return(nil).Once()

	// Expect Timing Float exception
	repo.On("CreateException", mock.Anything, mock.MatchedBy(func(e *domain.ReconciliationException) bool {
		return e.ExceptionType == domain.ExceptionTimingFloat && e.ProviderTransactionID == "tx-timing-float"
	})).Return(nil).Once()

	ledger.On("GetLedgerEntriesByReferences", mock.Anything, providerID.String(), mock.Anything).Return(ledgerEntries, nil)

	err := eng.Run(context.Background(), jobID, providerID, records)
	assert.NoError(t, err)

	repo.AssertExpectations(t)
	ledger.AssertExpectations(t)
}

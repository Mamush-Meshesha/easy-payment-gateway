package domain

import (
	"context"
	"io"

	"github.com/google/uuid"
)

type ReconciliationRepository interface {
	CreateStatement(ctx context.Context, statement *ReconciliationStatement) error
	CreateJob(ctx context.Context, job *ReconciliationJob) error
	UpdateJob(ctx context.Context, job *ReconciliationJob) error
	CreateException(ctx context.Context, exception *ReconciliationException) error
	// ResolveException records the action and marks the exception RESOLVED in one
	// transaction, only if it is still unresolved.
	ResolveException(ctx context.Context, action *ReconciliationExceptionAction) error
	GetJobs(ctx context.Context, limit, offset int) ([]JobSummary, error)
	GetJob(ctx context.Context, id uuid.UUID) (*JobSummary, error)
	GetExceptions(ctx context.Context, jobID uuid.UUID, status string, limit, offset int) ([]ExceptionView, error)
}

type StatementSource interface {
	Parse(ctx context.Context, reader io.Reader) ([]ProviderRecord, error)
}

type ReconciliationService interface {
	ProcessStatement(ctx context.Context, providerID string, fileName string, fileHash string, reader io.Reader) (string, error)
	ResolveException(ctx context.Context, exceptionID string, resolvedBy string, reason string, reference string) error
	GetJobs(ctx context.Context, limit, offset int) ([]JobSummary, error)
	GetJob(ctx context.Context, id string) (*JobSummary, error)
	GetExceptions(ctx context.Context, jobID string, status string, limit, offset int) ([]ExceptionView, error)
}

// LedgerClient is used by the Engine to fetch exact JournalEntries
type LedgerClient interface {
	GetLedgerEntriesByReferences(ctx context.Context, providerID string, providerTxIDs []string) ([]LedgerEntry, error)
}

type LedgerEntry struct {
	JournalEntryID        string
	ReferenceType         string
	ReferenceID           string
	ProviderID            string
	ProviderTransactionID string
	Amount                int64
	Fee                   int64
	Currency              string
	EffectiveAt           string
}

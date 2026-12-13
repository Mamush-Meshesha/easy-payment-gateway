package service

import (
	"context"
	"payment-gateway/ledger-service/internal/domain"
	"testing"
	"time"

	"github.com/google/uuid"
)

type mockLedgerRepository struct {
	entries map[string]*domain.JournalEntry
}

func (m *mockLedgerRepository) RecordJournalEntry(ctx context.Context, entry *domain.JournalEntry, outboxEvent *domain.OutboxEvent) error {
	key := entry.ReferenceType + "-" + entry.ReferenceID
	if _, exists := m.entries[key]; exists {
		return domain.ErrDuplicatePosting
	}
	m.entries[key] = entry
	return nil
}

func (m *mockLedgerRepository) RecordJournalEntries(ctx context.Context, entries []*domain.JournalEntry, outboxEvents []*domain.OutboxEvent) error {
	for _, e := range entries {
		if err := m.RecordJournalEntry(ctx, e, nil); err != nil {
			return err
		}
	}
	return nil
}

func (m *mockLedgerRepository) GetJournalEntryByReference(ctx context.Context, refType, refID string) (*domain.JournalEntry, error) {
	key := refType + "-" + refID
	if entry, exists := m.entries[key]; exists {
		return entry, nil
	}
	return nil, nil
}

func (m *mockLedgerRepository) GetAccountByID(ctx context.Context, id uuid.UUID) (*domain.Account, error) {
	return nil, domain.ErrAccountNotFound
}

func (m *mockLedgerRepository) GetJournalEntriesByProviderReferences(ctx context.Context, providerID string, providerTxIDs []string) ([]domain.JournalEntry, error) {
	return nil, nil
}

func (m *mockLedgerRepository) ReserveFunds(ctx context.Context, merchantID uuid.UUID, environment string, currency string, amount int64, referenceID string) error {
	return nil
}

func (m *mockLedgerRepository) ReleaseReservedFunds(ctx context.Context, merchantID uuid.UUID, environment string, currency string, amount int64, originalReferenceID string) error {
	return nil
}

func (m *mockLedgerRepository) CompleteSettlement(ctx context.Context, merchantID uuid.UUID, environment string, currency string, amount int64, originalReferenceID string) error {
	return nil
}

func (m *mockLedgerRepository) GetPayables(context.Context, string) ([]domain.Account, error) {
	return nil, nil
}

func (m *mockLedgerRepository) GetHolderBalance(context.Context, string, string, string, string) (int64, error) {
	return 0, nil
}

func (m *mockLedgerRepository) GetSystemAccounts(context.Context, string, string) ([]domain.Account, error) {
	return nil, nil
}

func (m *mockLedgerRepository) GetAccountsByMerchant(ctx context.Context, merchantID uuid.UUID, environment string, currency *string) ([]domain.Account, error) {
	return nil, nil
}

func (m *mockLedgerRepository) GetOrCreateAccount(ctx context.Context, ownerID *uuid.UUID, group string, currency string, environment string) (*domain.Account, error) {
	return &domain.Account{
		ID:           uuid.New(),
		OwnerID:      ownerID,
		Name:         "Mock Account",
		Type:         domain.AccountTypeLiability,
		AccountGroup: group,
		Currency:     currency,
		Environment:  environment,
		Status:       domain.AccountStatusActive,
		Balance:      0,
	}, nil
}

func (m *mockLedgerRepository) GetLedgerEntriesPaginated(ctx context.Context, merchantID uuid.UUID, environment string, currency *string, limit int, after *domain.EntryCursor) ([]domain.JournalEntry, error) {
	return nil, nil
}

func (m *mockLedgerRepository) UnfreezeAccounts(context.Context, uuid.UUID) error { return nil }
func (m *mockLedgerRepository) GetMerchantStatement(context.Context, uuid.UUID, string, string, time.Time, time.Time) (*domain.MerchantStatement, error) {
	return &domain.MerchantStatement{}, nil
}

func (m *mockLedgerRepository) FreezeAccounts(ctx context.Context, merchantID uuid.UUID) error {
	return nil
}

func TestRecordTransaction_Idempotency(t *testing.T) {
	repo := &mockLedgerRepository{entries: make(map[string]*domain.JournalEntry)}
	svc := NewLedgerService(repo)

	req := &domain.RecordEntryRequest{
		ReferenceType: "PAYMENT",
		ReferenceID:   "txn-123",
		Currency:      "ETB",
		Lines: []domain.RecordLineRequest{
			{AccountID: uuid.New(), Direction: domain.DirectionDebit, Amount: 100},
			{AccountID: uuid.New(), Direction: domain.DirectionCredit, Amount: 100},
		},
	}

	// First call should succeed and create an entry
	entry1, err := svc.RecordTransaction(context.Background(), req)
	if err != nil {
		t.Fatalf("expected no error on first call, got %v", err)
	}

	// Second call with same reference should return the identical entry (Idempotency)
	entry2, err := svc.RecordTransaction(context.Background(), req)
	if err != nil {
		t.Fatalf("expected no error on second call, got %v", err)
	}

	if entry1.ID != entry2.ID {
		t.Errorf("expected idempotent return of same entry, got different IDs: %s vs %s", entry1.ID, entry2.ID)
	}
}

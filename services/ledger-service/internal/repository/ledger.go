package repository

import (
	"context"
	"errors"
	"fmt"
	"payment-gateway/ledger-service/internal/domain"
	"sort"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type LedgerRepositoryImpl struct {
	db *gorm.DB
}

func NewLedgerRepository(db *gorm.DB) domain.LedgerRepository {
	return &LedgerRepositoryImpl{db: db}
}

func (r *LedgerRepositoryImpl) GetAccountByID(ctx context.Context, id uuid.UUID) (*domain.Account, error) {
	var account domain.Account
	if err := r.db.WithContext(ctx).First(&account, "id = ?", id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, domain.ErrAccountNotFound
		}
		return nil, err
	}
	return &account, nil
}

func (r *LedgerRepositoryImpl) GetJournalEntryByReference(ctx context.Context, refType, refID string) (*domain.JournalEntry, error) {
	var entry domain.JournalEntry
	if err := r.db.WithContext(ctx).Preload("Lines").First(&entry, "reference_type = ? AND reference_id = ?", refType, refID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil // Return nil, nil to indicate not found but no database error
		}
		return nil, err
	}
	return &entry, nil
}

// RecordJournalEntry implements the core accounting invariant transaction.
func (r *LedgerRepositoryImpl) RecordJournalEntry(ctx context.Context, entry *domain.JournalEntry, outboxEvent *domain.OutboxEvent) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return recordEntry(tx, entry, outboxEvent)
	})
}

// RecordJournalEntries posts several entries in one transaction: all or none.
func (r *LedgerRepositoryImpl) RecordJournalEntries(ctx context.Context, entries []*domain.JournalEntry, outboxEvents []*domain.OutboxEvent) error {
	if len(outboxEvents) != 0 && len(outboxEvents) != len(entries) {
		return fmt.Errorf("%w: one outbox event per entry", domain.ErrInvalidEntry)
	}
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		for i, e := range entries {
			var ob *domain.OutboxEvent
			if len(outboxEvents) > 0 {
				ob = outboxEvents[i]
			}
			if err := recordEntry(tx, e, ob); err != nil {
				return err
			}
		}
		return nil
	})
}

// resolveSystemAccount returns the system account for a group in one currency
// and environment, creating it on first use. Accounts created before system
// accounts were per currency (the fixed IDs) are found here too. A group with
// holders has one account for each of them.
func resolveSystemAccount(tx *gorm.DB, group, holder, currency, environment string) (uuid.UUID, error) {
	accType, ok := domain.SystemAccountType(group)
	if !ok {
		return uuid.Nil, fmt.Errorf("%w: %s", domain.ErrUnknownGroup, group)
	}
	if currency == "" || environment == "" {
		return uuid.Nil, fmt.Errorf("%w: currency and environment are required for system account %s", domain.ErrInvalidEntry, group)
	}
	if domain.HasHolders(group) != (holder != "") {
		return uuid.Nil, fmt.Errorf("%w: account group %s with holder %q", domain.ErrInvalidEntry, group, holder)
	}
	var acc domain.Account
	if holder != "" {
		return resolveHolderAccount(tx, group, holder, currency, environment, accType)
	}
	err := tx.Where("owner_id IS NULL AND account_group = ? AND currency = ? AND environment = ?", group, currency, environment).
		Order("created_at").Take(&acc).Error
	if err == nil {
		return acc.ID, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return uuid.Nil, err
	}
	acc = domain.Account{
		ID:           domain.SystemAccountID(group, currency, environment),
		Name:         fmt.Sprintf("%s %s", group, currency),
		Type:         accType,
		AccountGroup: group,
		Currency:     currency,
		Environment:  environment,
		Status:       domain.AccountStatusActive,
	}
	if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&acc).Error; err != nil {
		return uuid.Nil, fmt.Errorf("create system account %s %s: %w", group, currency, err)
	}
	return acc.ID, nil
}

func resolveHolderAccount(tx *gorm.DB, group, holder, currency, environment string, accType domain.AccountType) (uuid.UUID, error) {
	owner := domain.HolderID(group, holder)
	acc := domain.Account{
		ID: uuid.New(), OwnerID: &owner, Name: holder, Type: accType, AccountGroup: group,
		Currency: currency, Environment: environment, Status: domain.AccountStatusActive,
	}
	if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&acc).Error; err != nil {
		return uuid.Nil, fmt.Errorf("create account %s %s %s: %w", group, holder, currency, err)
	}
	var found domain.Account // an earlier one, when it was there already
	err := tx.Where("owner_id = ? AND account_group = ? AND currency = ? AND environment = ?", owner, group, currency, environment).Take(&found).Error
	return found.ID, err
}

// recordEntry posts one balanced entry inside tx: idempotent on its reference,
// accounts locked in a fixed order, every account in the entry's currency.
func recordEntry(tx *gorm.DB, entry *domain.JournalEntry, outboxEvent *domain.OutboxEvent) error {
	// 1. Check Idempotency / Duplicate
	var count int64
	if err := tx.Model(&domain.JournalEntry{}).Where("reference_type = ? AND reference_id = ?", entry.ReferenceType, entry.ReferenceID).Count(&count).Error; err != nil {
		return fmt.Errorf("idempotency check failed: %w", err)
	}
	if count > 0 {
		return domain.ErrDuplicatePosting
	}

	// 2. Resolve system accounts (by group, or by a legacy fixed ID) to the
	// account for this entry's currency and environment.
	for i := range entry.Lines {
		l := &entry.Lines[i]
		group := l.SystemGroup
		if group == "" {
			group, _ = domain.LegacySystemGroup(l.AccountID)
		}
		if group == "" {
			continue
		}
		id, err := resolveSystemAccount(tx, group, l.Holder, entry.Currency, entry.Environment)
		if err != nil {
			return err
		}
		l.AccountID = id
	}

	// 3. Extract unique Account IDs and sort deterministically to prevent deadlocks
	accountIDMap := make(map[uuid.UUID]bool)
	for _, line := range entry.Lines {
		if line.Amount <= 0 {
			return domain.ErrInvalidAmount
		}
		accountIDMap[line.AccountID] = true
	}
	var accountIDs []string
	for id := range accountIDMap {
		accountIDs = append(accountIDs, id.String())
	}
	sort.Strings(accountIDs) // Deterministic ordering

	// 4. Lock Accounts for Update. An unknown account is an error: silently
	// opening one for a mistyped or forged ID would post real money to nowhere.
	var accounts []domain.Account
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id IN ?", accountIDs).Order("id").Find(&accounts).Error; err != nil {
		return fmt.Errorf("failed to lock accounts: %w", err)
	}
	if len(accounts) != len(accountIDs) {
		return domain.ErrAccountNotFound
	}
	lockedAccounts := make(map[uuid.UUID]*domain.Account)
	for i := range accounts {
		lockedAccounts[accounts[i].ID] = &accounts[i]
	}

	// 5. Validate accounts and calculate total Debits and Credits. Each entry
	// balances in its own currency; an account never changes currency.
	var totalDebit, totalCredit int64
	for _, line := range entry.Lines {
		acc := lockedAccounts[line.AccountID]
		if acc.Status != domain.AccountStatusActive {
			return domain.ErrAccountInactive
		}
		if acc.Currency != entry.Currency {
			return domain.ErrCurrencyMismatch
		}
		if line.NoOverdraft && acc.Balance < line.Amount {
			return domain.ErrInsufficientFunds
		}
		switch line.Direction {
		case domain.DirectionDebit:
			totalDebit += line.Amount
		case domain.DirectionCredit:
			totalCredit += line.Amount
		default:
			return fmt.Errorf("invalid line direction: %s", line.Direction)
		}
	}
	if totalDebit != totalCredit {
		return domain.ErrUnbalancedEntry
	}
	if totalDebit == 0 {
		return domain.ErrMissingLines
	}

	// 6. Update Balances
	for _, line := range entry.Lines {
		acc := lockedAccounts[line.AccountID]
		acc.ApplyJournalLine(line.Direction, line.Amount)
		if err := tx.Save(acc).Error; err != nil {
			return fmt.Errorf("failed to update account balance: %w", err)
		}
	}

	// 7. Insert Journal Entry and Lines
	if err := tx.Create(entry).Error; err != nil {
		return fmt.Errorf("failed to insert journal entry: %w", err)
	}

	// 8. Insert Outbox Event
	if outboxEvent != nil {
		if err := tx.Create(outboxEvent).Error; err != nil {
			return fmt.Errorf("failed to insert outbox event: %w", err)
		}
	}
	return nil
}

func (r *LedgerRepositoryImpl) GetJournalEntriesByProviderReferences(ctx context.Context, providerID string, providerTxIDs []string) ([]domain.JournalEntry, error) {
	var entries []domain.JournalEntry
	err := r.db.WithContext(ctx).
		Preload("Lines").
		Where("provider_id = ? AND provider_transaction_id IN ?", providerID, providerTxIDs).
		Find(&entries).Error
	return entries, err
}

// Settlement moves a merchant's money between its own accounts. The groups are
// the ones balances are read from: MERCHANT_PAYABLE is the available balance
// (payments credit it), SETTLEMENT_RESERVE is reserved for a payout in progress.
func (r *LedgerRepositoryImpl) ReserveFunds(ctx context.Context, merchantID uuid.UUID, environment string, currency string, amount int64, referenceID string) error {
	return r.transferFunds(ctx, merchantID, environment, currency, amount, referenceID, domain.GroupMerchantPayable, domain.GroupSettlementReserve, "SETTLEMENT_RESERVE", true)
}

func (r *LedgerRepositoryImpl) ReleaseReservedFunds(ctx context.Context, merchantID uuid.UUID, environment string, currency string, amount int64, originalReferenceID string) error {
	return r.transferFunds(ctx, merchantID, environment, currency, amount, "release-"+originalReferenceID, domain.GroupSettlementReserve, domain.GroupMerchantPayable, "SETTLEMENT_RELEASE", false)
}

func (r *LedgerRepositoryImpl) CompleteSettlement(ctx context.Context, merchantID uuid.UUID, environment string, currency string, amount int64, originalReferenceID string) error {
	return r.transferFunds(ctx, merchantID, environment, currency, amount, "complete-"+originalReferenceID, domain.GroupSettlementReserve, domain.GroupSettled, "SETTLEMENT_COMPLETE", false)
}

func (r *LedgerRepositoryImpl) transferFunds(ctx context.Context, merchantID uuid.UUID, environment string, currency string, amount int64, referenceID string, fromGroup string, toGroup string, refType string, checkBalance bool) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// Idempotency
		var count int64
		if err := tx.Model(&domain.JournalEntry{}).Where("reference_type = ? AND reference_id = ?", refType, referenceID).Count(&count).Error; err != nil {
			return err
		}
		if count > 0 {
			return domain.ErrDuplicatePosting
		}

		// The destination account is opened on first use (a merchant's first
		// reservation); the source must already exist, since it holds the money.
		toNew := domain.Account{
			ID: uuid.New(), OwnerID: &merchantID, Name: fmt.Sprintf("Merchant %s Account", toGroup),
			Type: domain.AccountTypeLiability, AccountGroup: toGroup, Currency: currency,
			Environment: environment, Status: domain.AccountStatusActive,
		}
		if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&toNew).Error; err != nil {
			return fmt.Errorf("open %s account: %w", toGroup, err)
		}

		// Get Accounts (locked in id order, so opposite transfers cannot deadlock)
		var accounts []domain.Account
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("owner_id = ? AND environment = ? AND currency = ? AND account_group IN ?", merchantID, environment, currency, []string{fromGroup, toGroup}).
			Order("id").Find(&accounts).Error; err != nil {
			return err
		}

		if len(accounts) != 2 {
			return fmt.Errorf("%w: found %d", domain.ErrMissingAccounts, len(accounts))
		}

		var fromAcc, toAcc *domain.Account
		for i := range accounts {
			if accounts[i].AccountGroup == fromGroup {
				fromAcc = &accounts[i]
			} else if accounts[i].AccountGroup == toGroup {
				toAcc = &accounts[i]
			}
		}

		if fromAcc == nil || toAcc == nil {
			return fmt.Errorf("could not resolve from/to accounts")
		}

		// A merchant Available account is a LIABILITY to the platform.
		// To decrease it, we DEBIT it.
		// However, to keep this generic, if fromAcc is a liability, we debit it.
		if checkBalance && fromAcc.Balance < amount {
			return fmt.Errorf("%w in %s account", domain.ErrInsufficientFunds, fromGroup)
		}

		entry := &domain.JournalEntry{
			ID:            uuid.New(),
			ReferenceType: refType,
			ReferenceID:   referenceID,
			Environment:   environment,
			Currency:      currency,
			Lines: []domain.JournalLine{
				{
					ID:        uuid.New(),
					AccountID: fromAcc.ID,
					Direction: domain.DirectionDebit, // Assuming Liability account (merchant balance)
					Amount:    amount,
				},
				{
					ID:        uuid.New(),
					AccountID: toAcc.ID,
					Direction: domain.DirectionCredit,
					Amount:    amount,
				},
			},
		}

		// Wait, if it's an asset we should credit to decrease.
		// The standard is Merchant Available = Liability.
		// Debit decreases Liability.
		fromAcc.ApplyJournalLine(domain.DirectionDebit, amount)
		toAcc.ApplyJournalLine(domain.DirectionCredit, amount)

		if err := tx.Save(fromAcc).Error; err != nil {
			return err
		}
		if err := tx.Save(toAcc).Error; err != nil {
			return err
		}

		return tx.Create(entry).Error
	})
}

func (r *LedgerRepositoryImpl) GetSystemAccounts(ctx context.Context, group, environment string) ([]domain.Account, error) {
	var accounts []domain.Account
	err := r.db.WithContext(ctx).Where("owner_id IS NULL AND account_group = ? AND environment = ?", group, environment).
		Order("currency").Find(&accounts).Error
	return accounts, err
}

func (r *LedgerRepositoryImpl) GetPayables(ctx context.Context, environment string) ([]domain.Account, error) {
	var accounts []domain.Account
	err := r.db.WithContext(ctx).
		Where("account_group IN ? AND environment = ?", []string{domain.GroupRevenueShare, domain.GroupTax}, environment).
		Order("account_group, name, currency").Find(&accounts).Error
	return accounts, err
}

func (r *LedgerRepositoryImpl) GetHolderBalance(ctx context.Context, group, holder, currency, environment string) (int64, error) {
	var balances []int64
	err := r.db.WithContext(ctx).Model(&domain.Account{}).
		Where("owner_id = ? AND account_group = ? AND currency = ? AND environment = ?", domain.HolderID(group, holder), group, currency, environment).
		Pluck("balance", &balances).Error
	if err != nil || len(balances) == 0 {
		return 0, err
	}
	return balances[0], nil
}

func (r *LedgerRepositoryImpl) GetAccountsByMerchant(ctx context.Context, merchantID uuid.UUID, environment string, currency *string) ([]domain.Account, error) {
	var accounts []domain.Account
	query := r.db.WithContext(ctx)
	if merchantID != uuid.Nil {
		query = query.Where("owner_id = ?", merchantID)
	}
	if environment != "" {
		query = query.Where("environment = ?", environment)
	}
	if currency != nil && *currency != "" {
		query = query.Where("currency = ?", *currency)
	}
	if err := query.Find(&accounts).Error; err != nil {
		return nil, err
	}
	return accounts, nil
}

func (r *LedgerRepositoryImpl) GetLedgerEntriesPaginated(ctx context.Context, merchantID uuid.UUID, environment string, currency *string, limit int, after *domain.EntryCursor) ([]domain.JournalEntry, error) {
	var entries []domain.JournalEntry

	// Create a subquery to find journal entries related to the merchant's accounts
	subQuery := r.db.Table("accounts").
		Select("journal_lines.journal_entry_id").
		Joins("JOIN journal_lines ON journal_lines.account_id = accounts.id")
	if merchantID != uuid.Nil {
		subQuery = subQuery.Where("accounts.owner_id = ?", merchantID)
	}

	query := r.db.WithContext(ctx).Preload("Lines").Where("id IN (?)", subQuery).Order("created_at DESC, id DESC").Limit(limit)
	if environment != "" {
		query = query.Where("environment = ?", environment)
	}

	if currency != nil && *currency != "" {
		query = query.Where("currency = ?", *currency)
	}

	if after != nil {
		query = query.Where("(created_at, id) < (?, ?)", after.CreatedAt, after.ID)
	}

	if err := query.Find(&entries).Error; err != nil {
		return nil, err
	}
	return entries, nil
}

// UnfreezeAccounts reactivates a merchant's frozen accounts; other statuses are left alone.
func (r *LedgerRepositoryImpl) UnfreezeAccounts(ctx context.Context, merchantID uuid.UUID) error {
	return r.db.WithContext(ctx).Model(&domain.Account{}).
		Where("owner_id = ? AND status = ?", merchantID, domain.AccountStatusFrozen).
		Update("status", domain.AccountStatusActive).Error
}

func (r *LedgerRepositoryImpl) FreezeAccounts(ctx context.Context, merchantID uuid.UUID) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var accounts []domain.Account
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("owner_id = ?", merchantID).Find(&accounts).Error; err != nil {
			return err
		}

		for i := range accounts {
			accounts[i].Status = domain.AccountStatusFrozen
			if err := tx.Save(&accounts[i]).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

func (r *LedgerRepositoryImpl) GetOrCreateAccount(ctx context.Context, ownerID *uuid.UUID, group string, currency string, environment string) (*domain.Account, error) {
	if environment == "" {
		environment = "LIVE"
	}
	if currency == "" {
		currency = "ETB"
	}
	if group == "" {
		group = "MERCHANT_PAYABLE"
	}

	var account domain.Account
	query := r.db.WithContext(ctx).Where("account_group = ? AND currency = ? AND environment = ?", group, currency, environment)
	if ownerID != nil && *ownerID != uuid.Nil {
		query = query.Where("owner_id = ?", *ownerID)
	} else {
		query = query.Where("owner_id IS NULL")
	}

	err := query.First(&account).Error
	if err == nil {
		return &account, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}

	// Create new account
	accType := domain.AccountTypeLiability
	name := fmt.Sprintf("Merchant %s Account", group)
	if group == "PROVIDER_RECEIVABLE" {
		accType = domain.AccountTypeAsset
		name = "Provider Receivable Account"
	} else if group == "PLATFORM_REVENUE" {
		accType = domain.AccountTypeRevenue
		name = "Platform Revenue Account"
	}

	newAcc := domain.Account{
		ID:           uuid.New(),
		OwnerID:      ownerID,
		Name:         name,
		Type:         accType,
		AccountGroup: group,
		Currency:     currency,
		Environment:  environment,
		Status:       domain.AccountStatusActive,
		Balance:      0,
	}

	if err := r.db.WithContext(ctx).Create(&newAcc).Error; err != nil {
		// In case of a race condition on unique index, fetch again
		var retryAcc domain.Account
		if retryErr := query.First(&retryAcc).Error; retryErr == nil {
			return &retryAcc, nil
		}
		return nil, err
	}
	return &newAcc, nil
}

// GetMerchantStatement reads the merchant's journal lines. Available balance
// is the MERCHANT_PAYABLE account (a liability: credit +, debit -). Every
// movement of it in the period lands in exactly one bucket, so the buckets
// always add up from opening to closing.
func (r *LedgerRepositoryImpl) GetMerchantStatement(ctx context.Context, merchantID uuid.UUID, environment, currency string, from, to time.Time) (*domain.MerchantStatement, error) {
	st := &domain.MerchantStatement{}
	db := r.db.WithContext(ctx)

	const signed = "CASE l.direction WHEN 'CREDIT' THEN l.amount ELSE -l.amount END"
	payable := `SELECT id FROM accounts WHERE owner_id = @m AND environment = @env AND currency = @cur AND account_group = 'MERCHANT_PAYABLE'`
	args := map[string]any{"m": merchantID, "env": environment, "cur": currency, "from": from, "to": to}

	if err := db.Raw(`SELECT
			COALESCE(SUM(`+signed+`) FILTER (WHERE l.created_at < @from), 0),
			COALESCE(SUM(`+signed+`) FILTER (WHERE l.created_at < @to), 0)
		FROM journal_lines l WHERE l.account_id IN (`+payable+`)`, args).
		Row().Scan(&st.Opening, &st.Closing); err != nil {
		return nil, fmt.Errorf("statement balances: %w", err)
	}

	type bucket struct {
		ReferenceType string
		Net           int64
		Entries       int64
	}
	var buckets []bucket
	if err := db.Raw(`SELECT e.reference_type, SUM(`+signed+`) AS net, COUNT(DISTINCT e.id) AS entries
		FROM journal_lines l JOIN journal_entries e ON e.id = l.journal_entry_id
		WHERE l.account_id IN (`+payable+`) AND l.created_at >= @from AND l.created_at < @to
		GROUP BY e.reference_type`, args).Scan(&buckets).Error; err != nil {
		return nil, fmt.Errorf("statement movements: %w", err)
	}
	for _, b := range buckets {
		switch b.ReferenceType {
		case "PAYMENT", "PAYMENT_FX":
			st.PaymentsNet += b.Net
			st.PaymentsCount += b.Entries
		case "REFUND", "REFUND_FX", "REFUND_CANCEL_FX":
			st.Refunds -= b.Net
		case "SETTLEMENT_RESERVE":
			st.Reserved -= b.Net
		case "SETTLEMENT_RELEASE":
			st.Released += b.Net
		default:
			st.Other += b.Net
		}
	}

	// Fees, with the tax on them: platform revenue and tax in this currency on entries that touch any of the
	// merchant's accounts (for cross-border payments the fee is in the payer's
	// currency, so it appears on that currency's statement).
	if err := db.Raw(`SELECT COALESCE(SUM(l.amount), 0)
		FROM journal_lines l
		JOIN accounts a ON a.id = l.account_id
		JOIN journal_entries e ON e.id = l.journal_entry_id
		WHERE a.account_group IN ('PLATFORM_REVENUE', 'TAX_PAYABLE')
		  AND a.currency = @cur AND a.environment = @env AND l.direction = 'CREDIT'
		  AND e.reference_type IN ('PAYMENT', 'PAYMENT_FX')
		  AND l.created_at >= @from AND l.created_at < @to
		  AND EXISTS (SELECT 1 FROM journal_lines ml JOIN accounts ma ON ma.id = ml.account_id
		              WHERE ml.journal_entry_id = e.id AND ma.owner_id = @m)`, args).
		Row().Scan(&st.Fees); err != nil {
		return nil, fmt.Errorf("statement fees: %w", err)
	}

	if err := db.Raw(`SELECT COALESCE(SUM(l.amount), 0)
		FROM journal_lines l JOIN accounts a ON a.id = l.account_id
		WHERE a.owner_id = @m AND a.environment = @env AND a.currency = @cur
		  AND a.account_group = 'SETTLED' AND l.direction = 'CREDIT'
		  AND l.created_at >= @from AND l.created_at < @to`, args).
		Row().Scan(&st.PaidOut); err != nil {
		return nil, fmt.Errorf("statement payouts: %w", err)
	}
	return st, nil
}

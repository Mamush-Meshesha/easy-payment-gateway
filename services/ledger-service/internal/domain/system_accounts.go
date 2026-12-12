package domain

import (
	"strings"

	"github.com/google/uuid"
)

// Platform-owned ("system") account groups. A system account has no owner and
// exists once per group, currency and environment, so an entry in one currency
// can never change another currency's balance.
const (
	GroupProviderReceivable = "PROVIDER_RECEIVABLE" // owed to us by collecting providers
	GroupPlatformRevenue    = "PLATFORM_REVENUE"
	GroupDisputeHold        = "DISPUTE_HOLD"
	GroupTreasuryFloat      = "TREASURY_FLOAT"       // bank accounts treasury exchanges currencies on
	GroupPayerReturnPayable = "PAYER_RETURN_PAYABLE" // owed back to payers after a failed payout
	// GroupFXPosition links the two currencies of a cross-border payment: the
	// source currency is credited to it and the target currency debited from it.
	// Its per-currency balances are the platform's open FX position.
	GroupFXPosition = "FX_POSITION"
)

// Merchant-owned account groups (read by payment-service and dashboard-service).
const (
	GroupMerchantPayable   = "MERCHANT_PAYABLE"   // available balance
	GroupSettlementReserve = "SETTLEMENT_RESERVE" // reserved for a payout in progress
	GroupSettled           = "SETTLED"            // paid out
)

var systemAccountTypes = map[string]AccountType{
	GroupProviderReceivable: AccountTypeAsset,
	GroupPlatformRevenue:    AccountTypeRevenue,
	GroupDisputeHold:        AccountTypeLiability,
	GroupPayerReturnPayable: AccountTypeLiability,
	GroupTreasuryFloat:      AccountTypeAsset,
	GroupFXPosition:         AccountTypeAsset,
}

// SystemAccountType reports whether group is a system group and its type.
func SystemAccountType(group string) (AccountType, bool) {
	t, ok := systemAccountTypes[strings.ToUpper(group)]
	return t, ok
}

// legacySystemIDs are the fixed IDs callers used before system accounts were
// per currency. They are still accepted and mean "this group, in the entry's
// currency".
var legacySystemIDs = map[uuid.UUID]string{
	uuid.MustParse("11111111-1111-1111-1111-111111111111"): GroupProviderReceivable,
	uuid.MustParse("33333333-3333-3333-3333-333333333333"): GroupPlatformRevenue,
	uuid.MustParse("44444444-4444-4444-4444-444444444444"): GroupDisputeHold,
}

// LegacySystemGroup returns the group a legacy fixed ID stands for.
func LegacySystemGroup(id uuid.UUID) (string, bool) {
	g, ok := legacySystemIDs[id]
	return g, ok
}

// SystemAccountID is the ID a new system account gets: stable, so concurrent
// first postings create one account, not two.
func SystemAccountID(group, currency, environment string) uuid.UUID {
	return uuid.NewSHA1(uuid.NameSpaceDNS, []byte("ledger.system."+strings.ToUpper(group)+"."+strings.ToUpper(currency)+"."+strings.ToUpper(environment)))
}

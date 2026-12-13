# Service-to-Service (S2S) Authorization Policy

**Policy Version**: v1
**Policy Owner**: Security / Platform
**Effective Environment**: production
**Default Decision**: DENY

This document defines the strict, zero-trust explicit authorization matrix for all internal gRPC and Kafka communications. 
This policy separates **S2S authorization** (who can call an operation) from **Business authorization** (can they perform this specific mutation), which must be handled at the application layer.

All services are identified by their verified SPIFFE URI extracted from the mTLS client certificate SAN:
Format: `spiffe://payment-gateway/ns/<environment>/sa/<service-name>` (e.g. `spiffe://payment-gateway/ns/production/sa/payment-service`)

## 1. gRPC Security Pipeline
Every gRPC server MUST enforce the following interceptor chain in order:
1. **TLS/mTLS Authentication Interceptor**: Validates client certificate chain against trusted CA, checking validity/usage.
2. **SPIFFE Identity Extraction**: Extracts exactly one authorized SPIFFE URI from the verified SAN. (Rejects on failure -> `UNAUTHENTICATED`)
3. **S2S Authorization Interceptor**: Checks caller identity against the matrix below. (Rejects on failure -> `PERMISSION_DENIED`)
4. **Request Correlation/Trace Interceptor**
5. **Audit/Security Logging Interceptor**

## 2. gRPC Authorization Matrix (ALLOW)

The policy that is enforced is `packages/go-grpc-auth/policy.go`; this table is taken from it. A method that is not there
is refused for everybody, so a new one needs a line there first, and here after.

| Caller (`client`) | gRPC service | Methods allowed |
| :--- | :--- | :--- |
| `payment-service` | `merchant.MerchantService` | `ValidateApiKey` |
| `settlement-service` | `merchant.MerchantService` | `ValidateApiKey`, `GetPayoutDestination` |
| `webhook-service` | `merchant.MerchantService` | `GetWebhookConfig` |
| `payment-service` | `risk.RiskService` | `CheckRisk` |
| `payment-service` | `provider.ProviderService` | `InitiatePayment`, `InitiateRefund`, `QueryStatus`, `VerifyCallback` |
| `settlement-service` | `provider.ProviderService` | `Payout`, `QueryStatus` |
| `liquidity-service` | `provider.ProviderService` | `GetBalance` |
| `reconciliation-service` | `provider.ProviderService` | `GetStatement`, `ListProviders` |
| `admin-service` | `provider.ProviderService` | `RunConformance`, `ListProviders`, `SetProviderStatus` |
| `payment-service` | `ledger.LedgerService` | `RecordJournalEntry`, `RecordCrossBorderEntry`, `RecordReturn`, `GetOrCreateMerchantAccount`, `GetLedgerBalances`, `GetLedgerEntriesPaginated` |
| `dispute-service` | `ledger.LedgerService` | `RecordJournalEntry`, `GetOrCreateMerchantAccount`, `GetLedgerBalances` |
| `fx-service` | `ledger.LedgerService` | `ListFxPositions` |
| `admin-service` | `ledger.LedgerService` | `RecordFxTrade`, `ListPayables`, `PayPayable` |
| `liquidity-service` | `ledger.LedgerService` | `RecordFxTrade` |
| `settlement-service` | `ledger.LedgerService` | `ReserveFunds`, `ReleaseReservedFunds`, `CompleteSettlement`, `GetMerchantStatement`, `GetOrCreateMerchantAccount`, `GetLedgerBalances` |
| `dashboard-service` | `ledger.LedgerService` | `GetOrCreateMerchantAccount`, `GetLedgerBalances`, `GetLedgerEntriesPaginated` |
| `reconciliation-service` | `ledger.LedgerService` | `RecordPartnerEntries`, `GetPartnerBalance` |
| `reporting-service` | `ledger.LedgerService` | `GetLedgerBalances`, `GetLedgerEntriesPaginated` |
| `dashboard-service` | `payment_read.PaymentReadService` | `GetPayment`, `GetPayments`, `GetRefunds`, `GetPaymentStatusHistory`, `GetPaymentStats`, `ListInvoices`, `ListQuotes`, `ListPayerCountries`, `GetTransactions` |
| `reporting-service` | `payment_read.PaymentReadService` | `GetPayment`, `GetPayments`, `GetRefunds`, `GetTransactions` |
| `admin-service` | `payment_read.PaymentReadService` | `GetCorridorPayments` |
| `payment-service` | `compliance.ComplianceService` | `CheckPayment`, `CheckLimit` |
| `merchant-service` | `compliance.ComplianceService` | `CheckMerchant` |
| `admin-service` | `compliance.ComplianceService` | `ListLists`, `SaveList`, `RefreshList`, `SearchName`, `ListCases`, `GetCase`, `AssignCase`, `AddCaseNote`, `DecideCase`, `GetPolicy`, `SaveRule`, `SaveCountryRule`, `SaveTierLimit`, `SaveReportFormat`, `ExportReport` |
| `compliance-service` | `payment_settlement.PaymentComplianceService` | `ResolveReview`, `GetPaymentStatuses` |
| `dashboard-service` | `payment_write.PaymentWriteService` | `RefundPayment`, `QuoteRefund` |
| `admin-service` | `payment_write.PaymentWriteService` | `ResolveReturn` |
| `settlement-service` | `payment_settlement.PaymentSettlementService` | `ListPayoutsDue`, `GetUnpaidAmount`, `RecordPayout` |
| `liquidity-service` | `payment_settlement.PaymentLiquidityService` | `ListSettlementsDue`, `CompleteSettlement`, `ExpectSettlement`, `GetPayoutOutcomes` |
| `dispute-service` | `payment_settlement.PaymentDisputeService` | `GetDisputeTerms` |
| `dashboard-service` | `settlement_read.SettlementReadService` | `GetSettlements` |
| `reporting-service` | `settlement_read.SettlementReadService` | `GetSettlements` |
| `dashboard-service` | `webhook_read.WebhookReadService` | `GetWebhookDeliveries`, `ReplayWebhookDelivery` |
| `reporting-service` | `webhook_read.WebhookReadService` | `GetWebhookDeliveries` |
| `payment-service` | `vault.VaultService` | `TokenizeCard` |
| `dashboard-service` | `vault.VaultService` | `TokenizeCard` |
| `provider-service` | `vault.VaultService` | `TokenizeCard`, `DetokenizeCard` |
| `payment-service` | `routing.RoutingService` | `DetermineRoute`, `ResolveCorridor`, `ListPayerOptions`, `ResolveRails`, `RecordRailResult`, `ListCorridors` |
| `settlement-service` | `routing.RoutingService` | `ResolveRails`, `RecordRailResult` |
| `dispute-service` | `routing.RoutingService` | `GetDisputeRules` |
| `admin-service` | `routing.RoutingService` | `UpsertCorridor`, `SetMerchantCorridor`, `ListKpiBaselines`, `UpsertKpiBaseline`, `DeleteKpiBaseline`, `ListCountries`, `UpdateCountry`, `ListCountryChanges`, `ListSchemes`, `SaveScheme`, `RecordConformance`, `ListSchemeChanges`, `ListCorridors` |
| `compliance-service` | `routing.RoutingService` | `ListCountries` |
| `liquidity-service` | `routing.RoutingService` | `ListCountries`, `ListCorridors` |
| `dashboard-service` | `routing.RoutingService` | `ListCorridors` |
| `payment-service` | `pricing.v1.PricingService` | `CalculateFee`, `EstimateCosts`, `SplitRevenue` |
| `admin-service` | `pricing.v1.PricingService` | `ListPrices`, `CreatePrice`, `UpdatePrice`, `DeletePrice`, `ListPriceChanges`, `ListSettings`, `SaveSetting` |
| `admin-service` | `liquidity.LiquidityService` | `ListPools`, `SavePool`, `RecordBalance`, `ListBankAccounts`, `SaveBankAccount`, `ListInstructions`, `ResolveInstruction` |
| `reconciliation-service` | `reconciliation.MovementSource` | `ListMovements` |
| `reconciliation-service` | `reconciliation.ReconciledPayments` | `MarkReconciled` |
| `admin-service` | `reconciliation.ReconciliationService` | `ListAccounts`, `SaveAccount`, `LoadStatement`, `FetchStatement`, `ListStatements`, `ListBreaks`, `GetBreak`, `AssignBreak`, `AddBreakNote`, `DecideBreak`, `GetProof` |
| `payment-service` | `fx.FxService` | `GetExchangeRate`, `LockExchangeRate`, `ConsumeExchangeRateLock` |
| `dashboard-service` | `fx.FxService` | `GetExchangeRate` |
| `reporting-service` | `fx.FxService` | `GetExchangeRate` |
| `admin-service` | `fx.FxService` | `ListFxPositions`, `SetPositionLimit`, `SetCorridorSpread`, `SetExchangeRate`, `RemoveExchangeRateSource`, `ListExchangeRates` |

## 3. Explicit DENY Boundaries (Financial Mutations)
While Default-Deny applies universally, the following sensitive boundaries are explicitly documented for security reviews:

| Caller Identity (`client`) | Target Service (`server`) | RPC Method | Permission |
| :--- | :--- | :--- | :--- |
| `payment-service` | `ledger-service` | `CompleteSettlement`, `ReserveFunds`, `ReleaseReservedFunds` | `DENY` |
| `reconciliation-service` | `ledger-service` | `RecordJournalEntry`, `CompleteSettlement` | `DENY` |
| `webhook-service` | `ledger-service` | `*` (Any mutation) | `DENY` |
| `reporting-service` | `ledger-service` | `*` (Any mutation) | `DENY` |
| `admin-service` | `ledger-service` | `*` (Any direct financial mutation) | `DENY` |

## 4. Kafka ACL Matrix
Kafka security follows the exact same zero-trust model. Application services are strictly denied from performing cluster actions (`CREATE`, `DELETE`, `ALTER` topics).

| Service Identity | Topic | Consumer Group | Operation | Permission |
| :--- | :--- | :--- | :--- | :--- |
| `payment-service` | `payment.events` | `N/A` (Producer) | `WRITE` | `ALLOW` |
| `payment-service` | `transaction.events` | `payment-service` | `READ` | `ALLOW` |
| `transaction-service` | `transaction.events` | `N/A` (Producer) | `WRITE` | `ALLOW` |
| `transaction-service` | `provider.webhook.events`| `transaction-service` | `READ` | `ALLOW` |
| `merchant-service` | `merchant.events` | `N/A` (Producer) | `WRITE` | `ALLOW` |
| `auth-service` | `merchant.events` | `auth-service` | `READ` | `ALLOW` |
| `webhook-service` | `payment.events` | `webhook-service` | `READ` | `ALLOW` |
| `webhook-service` | `transaction.events` | `webhook-service` | `READ` | `ALLOW` |

> **Event Transformation Trust Boundary**: Note that `payment-service` consumes `transaction.events` and produces `payment.events`. This is an explicit, authorized transformation boundary where external provider-level success is converted into merchant-facing payment logic.

### Explicit Kafka Denials for Application Services
- `DENY CREATE` (Topics)
- `DENY DELETE` (Topics)
- `DENY ALTER` (Topics/Configs)
- `DENY CLUSTER_ACTION`
- `DENY` Consumer Group impersonation

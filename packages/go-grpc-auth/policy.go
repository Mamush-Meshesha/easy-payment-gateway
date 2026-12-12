package grpcauth

var s2sPolicy = map[string][]string{
	// Merchant Service
	"/merchant.MerchantService/ValidateApiKey":       {"payment-service", "settlement-service"},
	"/merchant.MerchantService/GetWebhookConfig":     {"webhook-service"},
	"/merchant.MerchantService/GetPayoutDestination": {"settlement-service"},
	// Risk Service
	"/risk.RiskService/CheckRisk": {"payment-service"},
	// Provider Service
	"/provider.ProviderService/InitiatePayment":   {"payment-service"},
	"/provider.ProviderService/InitiateRefund":    {"payment-service"},
	"/provider.ProviderService/Payout":            {"settlement-service"},
	"/provider.ProviderService/QueryStatus":       {"payment-service", "settlement-service"},
	"/provider.ProviderService/GetBalance":        {"liquidity-service"},
	"/provider.ProviderService/VerifyCallback":    {"payment-service"},
	"/provider.ProviderService/RunConformance":    {"admin-service"},
	"/provider.ProviderService/ListProviders":     {"admin-service"},
	"/provider.ProviderService/SetProviderStatus": {"admin-service"},
	// Ledger Service — Financial write operations (strictly scoped)
	"/ledger.LedgerService/RecordJournalEntry":           {"payment-service", "dispute-service"},
	"/ledger.LedgerService/RecordCrossBorderEntry":       {"payment-service"},
	"/ledger.LedgerService/ListFxPositions":              {"fx-service"},
	"/ledger.LedgerService/RecordFxTrade":                {"admin-service", "liquidity-service"},
	"/ledger.LedgerService/RecordReturn":                 {"payment-service"},
	"/ledger.LedgerService/ReserveFunds":                 {"settlement-service"},
	"/ledger.LedgerService/ReleaseReservedFunds":         {"settlement-service"},
	"/ledger.LedgerService/CompleteSettlement":           {"settlement-service"},
	"/ledger.LedgerService/GetMerchantStatement":         {"settlement-service"},
	"/ledger.LedgerService/GetOrCreateMerchantAccount":   {"payment-service", "settlement-service", "dispute-service", "dashboard-service"},
	"/ledger.LedgerService/GetLedgerEntriesByReferences": {"reconciliation-service"},
	// Ledger Service — BFF Read APIs (business auth enforced inside handler)
	"/ledger.LedgerService/GetLedgerBalances":         {"dashboard-service", "reporting-service", "settlement-service", "dispute-service", "payment-service"},
	"/ledger.LedgerService/GetLedgerEntriesPaginated": {"dashboard-service", "reporting-service", "payment-service"},
	// Payment Read Service — BFF Read APIs
	"/payment_read.PaymentReadService/GetPayment":              {"dashboard-service", "reporting-service"},
	"/payment_read.PaymentReadService/GetPayments":             {"dashboard-service", "reporting-service"},
	"/payment_read.PaymentReadService/GetRefunds":              {"dashboard-service", "reporting-service"},
	"/payment_read.PaymentReadService/GetPaymentStatusHistory": {"dashboard-service"},
	"/payment_read.PaymentReadService/GetPaymentStats":         {"dashboard-service"},
	"/payment_read.PaymentReadService/GetCorridorPayments":     {"admin-service"},
	"/payment_read.PaymentReadService/GetTransactions":         {"dashboard-service", "reporting-service"},
	// Payment Write Service — dashboard refunds (role checked by dashboard-service, merchant/env by payment-service)
	"/payment_write.PaymentWriteService/RefundPayment": {"dashboard-service"},
	"/payment_write.PaymentWriteService/QuoteRefund":   {"dashboard-service"},
	// Payment Settlement Service — payouts of cross-border payments
	"/payment_settlement.PaymentSettlementService/ListPayoutsDue":    {"settlement-service"},
	"/payment_settlement.PaymentSettlementService/GetUnpaidAmount":   {"settlement-service"},
	"/payment_settlement.PaymentSettlementService/RecordPayout":      {"settlement-service"},
	"/payment_settlement.PaymentLiquidityService/ListSettlementsDue": {"liquidity-service"},
	"/payment_settlement.PaymentLiquidityService/CompleteSettlement": {"liquidity-service"},
	"/payment_settlement.PaymentLiquidityService/GetPayoutOutcomes":  {"liquidity-service"},
	"/payment_settlement.PaymentDisputeService/GetDisputeTerms":      {"dispute-service"},
	// Settlement Read Service — BFF Read APIs
	"/settlement_read.SettlementReadService/GetSettlements": {"dashboard-service", "reporting-service"},
	// Webhook Read Service — BFF Read APIs
	"/webhook_read.WebhookReadService/GetWebhookDeliveries":  {"dashboard-service", "reporting-service"},
	"/webhook_read.WebhookReadService/ReplayWebhookDelivery": {"dashboard-service"},
	// Vault Service — PCI-DSS Tokenization Enclave
	"/vault.VaultService/TokenizeCard":   {"payment-service", "dashboard-service", "provider-service"},
	"/vault.VaultService/DetokenizeCard": {"provider-service"},
	// Routing Service — Dynamic Acquirer Routing
	"/routing.RoutingService/DetermineRoute":      {"payment-service"},
	"/routing.RoutingService/ResolveCorridor":     {"payment-service"},
	"/routing.RoutingService/ResolveRails":        {"payment-service", "settlement-service"},
	"/routing.RoutingService/GetDisputeRules":     {"dispute-service"},
	"/routing.RoutingService/RecordRailResult":    {"payment-service", "settlement-service"},
	"/routing.RoutingService/UpsertCorridor":      {"admin-service"},
	"/routing.RoutingService/SetMerchantCorridor": {"admin-service"},
	"/routing.RoutingService/ListKpiBaselines":    {"admin-service"},
	"/routing.RoutingService/UpsertKpiBaseline":   {"admin-service"},
	"/routing.RoutingService/DeleteKpiBaseline":   {"admin-service"},
	"/routing.RoutingService/ListCountries":       {"admin-service", "liquidity-service"},
	"/routing.RoutingService/UpdateCountry":       {"admin-service"},
	"/routing.RoutingService/ListCountryChanges":  {"admin-service"},
	"/routing.RoutingService/ListSchemes":         {"admin-service"},
	"/routing.RoutingService/SaveScheme":          {"admin-service"},
	"/routing.RoutingService/RecordConformance":   {"admin-service"},
	"/routing.RoutingService/ListSchemeChanges":   {"admin-service"},
	"/routing.RoutingService/ListCorridors":       {"admin-service", "liquidity-service", "dashboard-service", "payment-service"},
	// Pricing Service
	"/pricing.v1.PricingService/CalculateFee":     {"payment-service"},
	"/pricing.v1.PricingService/ListPrices":       {"admin-service"},
	"/pricing.v1.PricingService/CreatePrice":      {"admin-service"},
	"/pricing.v1.PricingService/UpdatePrice":      {"admin-service"},
	"/pricing.v1.PricingService/DeletePrice":      {"admin-service"},
	"/pricing.v1.PricingService/ListPriceChanges": {"admin-service"},
	// Liquidity Service — pools and instructions (admin console)
	"/liquidity.LiquidityService/ListPools":          {"admin-service"},
	"/liquidity.LiquidityService/SavePool":           {"admin-service"},
	"/liquidity.LiquidityService/RecordBalance":      {"admin-service"},
	"/liquidity.LiquidityService/ListBankAccounts":   {"admin-service"},
	"/liquidity.LiquidityService/SaveBankAccount":    {"admin-service"},
	"/liquidity.LiquidityService/ListInstructions":   {"admin-service"},
	"/liquidity.LiquidityService/ResolveInstruction": {"admin-service"},
	// FX Service — Treasury and Exchange Rates
	"/fx.FxService/GetExchangeRate":          {"payment-service", "dashboard-service", "reporting-service"},
	"/fx.FxService/LockExchangeRate":         {"payment-service"},
	"/fx.FxService/ListFxPositions":          {"admin-service"},
	"/fx.FxService/SetPositionLimit":         {"admin-service"},
	"/fx.FxService/SetCorridorSpread":        {"admin-service"},
	"/fx.FxService/SetExchangeRate":          {"admin-service"},
	"/fx.FxService/RemoveExchangeRateSource": {"admin-service"},
	"/fx.FxService/ListExchangeRates":        {"admin-service"},
	"/fx.FxService/ConsumeExchangeRateLock":  {"payment-service"},
}

// GlobalPolicy is the centralized Zero-Trust authorization matrix for the payment gateway.
func GlobalPolicy(identity *Identity, fullMethod string) bool {
	allowedCallers, exists := s2sPolicy[fullMethod]
	if !exists {
		return false // Default Deny
	}
	for _, caller := range allowedCallers {
		if identity.ServiceName == caller {
			return true
		}
	}
	return false // Default Deny
}

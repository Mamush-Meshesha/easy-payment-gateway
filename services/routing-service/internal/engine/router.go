package engine

import (
	"strings"
	"sync"
	"time"
)

type CardScheme string

const (
	SchemeVisa       CardScheme = "visa"
	SchemeMastercard CardScheme = "mastercard"
	SchemeAmex       CardScheme = "amex"
	SchemeDiscover   CardScheme = "discover"
	SchemeEthSwitch  CardScheme = "ethswitch"
	SchemeUnknown    CardScheme = "unknown"
)

type CardType string

const (
	CardTypeDebit      CardType = "debit"
	CardTypeCredit     CardType = "credit"
	CardTypeCommercial CardType = "commercial"
)

type BINInfo struct {
	Scheme   CardScheme
	CardType CardType
	Country  string
	Issuer   string
}

type ProviderHealth struct {
	TotalRequests int64
	FailureCount  int64
	LastFailure   time.Time
	IsDown        bool
}

type RoutingEngine struct {
	mu           sync.RWMutex
	healthMap    map[string]*ProviderHealth
	binOverrides map[string]string // MerchantID -> forced ProviderID
}

func NewRoutingEngine() *RoutingEngine {
	return &RoutingEngine{
		healthMap:    make(map[string]*ProviderHealth),
		binOverrides: make(map[string]string),
	}
}

// LookupBIN inspects the first 6-8 digits of a card
func (e *RoutingEngine) LookupBIN(bin string) BINInfo {
	clean := strings.ReplaceAll(strings.ReplaceAll(bin, " ", ""), "-", "")
	if len(clean) > 8 {
		clean = clean[:8]
	}

	// Domestic Ethiopian EthSwitch Interbank Debit Card (6049xx)
	if strings.HasPrefix(clean, "6049") {
		return BINInfo{
			Scheme:   SchemeEthSwitch,
			CardType: CardTypeDebit,
			Country:  "ET",
			Issuer:   "EthSwitch/CBE",
		}
	}

	// Domestic Ethiopian Mobile Wallet (Telebirr 09xx, 2519xx)
	if strings.HasPrefix(clean, "09") || strings.HasPrefix(clean, "2519") || strings.HasPrefix(clean, "telebirr") {
		return BINInfo{
			Scheme:   CardScheme("telebirr_wallet"),
			CardType: CardTypeDebit,
			Country:  "ET",
			Issuer:   "Ethio Telecom",
		}
	}

	// Domestic Ethiopian Mobile Wallet (Safaricom M-PESA 07xx, 2517xx)
	if strings.HasPrefix(clean, "07") || strings.HasPrefix(clean, "2517") || strings.HasPrefix(clean, "mpesa") {
		return BINInfo{
			Scheme:   CardScheme("mpesa_wallet"),
			CardType: CardTypeDebit,
			Country:  "ET",
			Issuer:   "Safaricom Ethiopia",
		}
	}

	// Visa
	if strings.HasPrefix(clean, "4") {
		return BINInfo{
			Scheme:   SchemeVisa,
			CardType: CardTypeCredit,
			Country:  "US",
			Issuer:   "Visa International",
		}
	}

	// Mastercard
	if strings.HasPrefix(clean, "51") || strings.HasPrefix(clean, "52") ||
		strings.HasPrefix(clean, "53") || strings.HasPrefix(clean, "54") || strings.HasPrefix(clean, "55") {
		return BINInfo{
			Scheme:   SchemeMastercard,
			CardType: CardTypeCredit,
			Country:  "US",
			Issuer:   "Mastercard Worldwide",
		}
	}

	// Amex
	if strings.HasPrefix(clean, "34") || strings.HasPrefix(clean, "37") {
		return BINInfo{
			Scheme:   SchemeAmex,
			CardType: CardTypeCredit,
			Country:  "US",
			Issuer:   "American Express",
		}
	}

	// Discover
	if strings.HasPrefix(clean, "6011") || strings.HasPrefix(clean, "65") {
		return BINInfo{
			Scheme:   SchemeDiscover,
			CardType: CardTypeCredit,
			Country:  "US",
			Issuer:   "Discover Financial",
		}
	}

	return BINInfo{
		Scheme:   SchemeUnknown,
		CardType: CardTypeDebit,
		Country:  "GLOBAL",
		Issuer:   "Generic Card",
	}
}

// RouteResult contains the decision details
type RouteResult struct {
	ProviderID   string
	RouteReason  string
	EstimatedFee int32
	IsFailover   bool
}

// DetermineOptimalRoute resolves the best provider considering BIN, cost, and health
func (e *RoutingEngine) DetermineOptimalRoute(bin, currency string, amount int64, merchantID string) RouteResult {
	e.mu.RLock()
	// 1. Check merchant override
	if merchantID != "" {
		if forcedProvider, ok := e.binOverrides[merchantID]; ok && forcedProvider != "" {
			e.mu.RUnlock()
			return RouteResult{
				ProviderID:   forcedProvider,
				RouteReason:  "merchant_rule_override",
				EstimatedFee: 150,
			}
		}
	}
	e.mu.RUnlock()

	binInfo := e.LookupBIN(bin)

	primaryProvider := "telebirr"
	fallbackProvider := "cbebirr"
	reason := "domestic_least_cost"
	var estimatedFee int32 = 50 // 0.50 ETB / minor units

	// International / Foreign Currency Routing
	if currency == "USD" || currency == "EUR" || currency == "GBP" || binInfo.Country != "ET" {
		primaryProvider = "stripe"
		fallbackProvider = "cybersource"
		reason = "cross_border_card_optimized"
		estimatedFee = 250 // 2.50
	} else if binInfo.Scheme == SchemeEthSwitch {
		primaryProvider = "cbebirr"
		fallbackProvider = "telebirr"
		reason = "domestic_interbank_switch"
		estimatedFee = 40 // 0.40
	} else if binInfo.Scheme == CardScheme("mpesa_wallet") {
		primaryProvider = "mpesa"
		fallbackProvider = "telebirr"
		reason = "safaricom_mobile_network"
		estimatedFee = 50
	} else {
		// Domestic Mobile / Local ETB default
		primaryProvider = "telebirr"
		fallbackProvider = "cbebirr"
		reason = "domestic_mobile_network"
		estimatedFee = 50
	}

	// 2. Health & Failover Check
	e.mu.RLock()
	health, exists := e.healthMap[primaryProvider]
	e.mu.RUnlock()

	if exists && health.IsDown {
		return RouteResult{
			ProviderID:   fallbackProvider,
			RouteReason:  "failover_due_to_primary_outage",
			EstimatedFee: estimatedFee + 10,
			IsFailover:   true,
		}
	}

	return RouteResult{
		ProviderID:   primaryProvider,
		RouteReason:  reason,
		EstimatedFee: estimatedFee,
		IsFailover:   false,
	}
}

// ReportProviderOutage trips the circuit breaker for a provider
func (e *RoutingEngine) ReportProviderOutage(providerID string, isDown bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	h, ok := e.healthMap[providerID]
	if !ok {
		h = &ProviderHealth{}
		e.healthMap[providerID] = h
	}
	h.IsDown = isDown
	if isDown {
		h.LastFailure = time.Now()
		h.FailureCount++
	}
}

// SetMerchantOverride sets a custom provider route for a specific merchant
func (e *RoutingEngine) SetMerchantOverride(merchantID, providerID string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.binOverrides[merchantID] = providerID
}

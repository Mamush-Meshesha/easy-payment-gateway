#!/usr/bin/env bash
set -e

GREEN='\033[0;32m'
BLUE='\033[0;34m'
YELLOW='\033[1;33m'
RED='\033[0;31m'
NC='\033[0m'

echo -e "${BLUE}================================================================================${NC}"
echo -e "${BLUE}🚀 ENTERPRISE GATEWAY V3: FULL FLEET & FEATURE TEST SUITE${NC}"
echo -e "${BLUE}================================================================================${NC}"

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"

run_test() {
    local service_name="$1"
    local dir="$2"
    local cmd="$3"

    echo -e "\n${YELLOW}▶ Testing ${service_name}...${NC}"
    (cd "$ROOT_DIR/$dir" && eval "$cmd")
    echo -e "${GREEN}✔ ${service_name} PASSED${NC}"
}

# 1. Feature 1: Vault Service & Card Acquiring
run_test "Feature 1: PCI DSS Level 1 Card Vault & Detokenization" \
    "services/vault-service" \
    "go test -v ./internal/handler/grpc/... ./internal/kms/..."

run_test "Feature 1 (Acquiring): Provider Service Card Acquiring Integration" \
    "services/provider-service" \
    "go test -v ./internal/integration/... -run 'TestCardAcquiring'"

# 2. Feature 2: Smart Dynamic Routing & Health Failover
run_test "Feature 2: Smart Dynamic Routing & Provider Health Failover" \
    "services/routing-service" \
    "go test -v ./internal/handler/grpc/..."

# 3. Feature 3: Multi-Currency FX & Dynamic Currency Conversion
run_test "Feature 3: Multi-Currency FX & Guaranteed 15-Minute Rate Locks" \
    "services/fx-service" \
    "go test -v ./internal/handler/grpc/..."

# 4. Feature 4: Hosted Payment Links & Dynamic EMVCo QR Codes
run_test "Feature 4: Hosted Payment Links & Dynamic EMVCo QR Generator" \
    "services/payment-service" \
    "go test -v ./tests/... -run 'TestEMVCoQRGenerator|TestPaymentLinkLifecycle'"

# 5. Feature 5: Dispute Management & Automated Evidence Submissions
run_test "Feature 5: Dispute Management, Presigned S3 URLs & 7-Day Auto-Expiration" \
    "services/dispute-service" \
    "go test -v ./internal/service/... -run 'TestDisputeOrchestrator'"

# 6. Priority 1: Telecom Drivers & Inbound Callbacks
run_test "Priority 1: Telecom Drivers (Telebirr RSA-SHA256 & CBE Birr HMAC-SHA256)" \
    "services/provider-service" \
    "go test -v ./internal/integration/... -run 'TestTelebirr|TestCBEBirr'"

run_test "Priority 1 (Webhooks): Inbound Callback HTTP Handlers" \
    "services/payment-service" \
    "go test -v ./tests/... -run 'TestCallbacks_Telebirr|TestCallbacks_Cbebirr|TestCallbacks_Simulate'"

# 7. Priority 2: Settlement Engine & Automated 3-Way Reconciliation
run_test "Priority 2: Settlement Calculation & Payouts" \
    "services/settlement-service" \
    "go test -v ./tests/..."

run_test "Priority 2 (Recon): SWIFT MT940 & Clearing CSV Parser & 3-Way Matcher" \
    "services/reconciliation-service" \
    "go test -v ./tests/..."

# 8. Priority 3: Subscriptions & Autonomous Recurring Billing
run_test "Priority 3: Subscriptions, Exponential Dunning, Proration & VAT" \
    "services/billing-service" \
    "go test -v ./internal/service/..."

# 9. Priority 4: Merchant KYC & Admin Operations
run_test "Priority 4: Merchant Service (API Keys & Outbox Kafka Publisher)" \
    "services/merchant-service" \
    "npm test"

run_test "Priority 4: Admin Service (Account Freeze, Provider Routing Overrides, Fees & KYC Review)" \
    "services/admin-service" \
    "npm test"

# 10. Frontend Production Compilation
run_test "Frontend: TypeScript Typecheck & Production Vite Bundle" \
    "frontend" \
    "npm run build"

echo -e "\n${BLUE}================================================================================${NC}"
echo -e "${GREEN}🎉 100% OF ENTERPRISE FEATURES AND TEST SUITES SUCCESSFULLY VERIFIED!${NC}"
echo -e "${BLUE}================================================================================${NC}"

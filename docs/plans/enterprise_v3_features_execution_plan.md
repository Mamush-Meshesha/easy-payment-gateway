# Enterprise V3 Features Execution Plan (Tier-1 Gateway Standards)

This document establishes the architecture, service boundaries, data schemas, API contracts, and implementation blueprints for all **5 Advanced Enterprise Features** to elevate the Payment Gateway to Stripe/Adyen level.

---

## 🗺️ Architectural Ecosystem & Feature Matrix

```mermaid
graph TD
    classDef client fill:#0f172a,stroke:#38bdf8,stroke-width:1px,color:#e2e8f0;
    classDef edge fill:#1e293b,stroke:#3b82f6,stroke-width:2px,color:#fff;
    classDef internal fill:#1e1b4b,stroke:#818cf8,stroke-width:1px,color:#e0e7ff;
    classDef storage fill:#064e3b,stroke:#10b981,stroke-width:1px,color:#d1fae5;

    WebCheckout["Checkout / Hosted Links (F4)"]:::client -->|HTTPS| ALB["AWS ALB / Nginx Gateway"]:::edge
    MerchantUI["Merchant Portal / Disputes (F5)"]:::client -->|HTTPS| ALB

    ALB -->|/api/v1/tokens| VS["vault-service (F1)"]:::internal
    ALB -->|/api/v1/payment-links| PS["payment-service (F4)"]:::internal
    ALB -->|/api/v1/payments| PS
    ALB -->|/api/v1/fx| FX["fx-service (F3)"]:::internal
    ALB -->|/api/v1/disputes| DS["dispute-service (F5)"]:::internal

    PS -->|gRPC mTLS| ROUTE["routing-service (F2)"]:::internal
    PS -->|gRPC mTLS| FX
    PS -->|gRPC mTLS| PROV["provider-service"]:::internal
    PROV -->|mTLS Detokenize| VS
    DS -->|gRPC Dispute Hold/Release| LEDGER["ledger-service"]:::internal

    VS --> S3_VAULT[("Encrypted Vault / KMS")]:::storage
    FX --> REDIS_FX[("Redis FX Rates Cache")]:::storage
    DS --> S3_EVIDENCE[("S3 Dispute Evidence")]:::storage
```

---

## 💳 Feature 1: PCI-DSS Card Acquiring & Tokenization (`vault-service`)

### 1.1 Objective & Security Boundaries
Enable direct credit/debit card processing (Visa, Mastercard, Amex, Local EthSwitch Cards) with **Zero-PCI footprint** on merchant systems and main orchestrator databases.

* **PCI Isolation Rule**: Primary `payment-service`, `transaction-service`, and merchant databases must **NEVER** receive, log, or persist raw 16-digit PANs or 3-digit CVVs.
* **Token Standard**: Tokens are prefixed `tok_` with length 36 (`tok_<uuid>`), referencing AES-256-GCM encrypted records in the isolated vault database.
* **Strict Egress/Detokenization**: Only `provider-service` can call `DetokenizeCard` via authenticated mTLS when actively dispatching an authorization to the acquiring bank.

### 1.2 Data Schemas & Models
**`vault_db.card_tokens`**:
```sql
CREATE TABLE card_tokens (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    token VARCHAR(64) UNIQUE NOT NULL,             -- tok_9f3b1e7a...
    encrypted_payload TEXT NOT NULL,               -- AES-256-GCM ciphertext (PAN, Exp, CVV)
    key_id VARCHAR(64) NOT NULL,                   -- AWS KMS Key ARN / DEK version
    last4 VARCHAR(4) NOT NULL,                     -- 4242
    exp_month VARCHAR(2) NOT NULL,                 -- 12
    exp_year VARCHAR(4) NOT NULL,                  -- 2028
    brand VARCHAR(20) NOT NULL,                    -- visa, mastercard, amex
    fingerprint VARCHAR(64) NOT NULL,              -- SHA-256(PAN + Salt) for card deduplication
    created_at TIMESTAMP WITH TIME ZONE DEFAULT NOW()
);
CREATE INDEX idx_tokens_token ON card_tokens(token);
CREATE INDEX idx_tokens_fingerprint ON card_tokens(fingerprint);
```

### 1.3 API Contracts
* **Client Tokenization Endpoint**:
  ```http
  POST /api/v1/tokens
  Content-Type: application/json
  
  {
    "pan": "4242424242424242",
    "expMonth": "12",
    "expYear": "2028",
    "cvv": "123"
  }
  ```
  **Response `201 Created`**:
  ```json
  {
    "token": "tok_9f3b1e7a2c4e",
    "last4": "4242",
    "brand": "visa",
    "expMonth": "12",
    "expYear": "2028"
  }
  ```
* **Card Charge Execution** (`payment-service`):
  ```http
  POST /api/v1/payments
  X-API-Key: sk_live_...
  
  {
    "amount": 25000,
    "currency": "ETB",
    "paymentMethod": "card",
    "paymentToken": "tok_9f3b1e7a2c4e",
    "merchantReference": "ORDER-99182"
  }
  ```

---

## 🔀 Feature 2: Smart Dynamic Routing & Provider Health Failover (`routing-service`)

### 2.1 Objective & Decision Logic
Maximize authorization rates, minimize processing fees, and prevent downtime by dynamically routing transactions across Telebirr, CBE Birr, Stripe, CyberSource, and Bank of Abyssinia.

```mermaid
flowchart TD
    Req["Incoming Payment Request"] --> BIN{"BIN & Currency Analysis"}
    BIN -->|Local Currency ETB + Mobile| Telco["Telebirr / CBE Birr Switch"]
    BIN -->|Domestic Card 6049xx| EthSwitch["CBE EthSwitch Gateway"]
    BIN -->|International USD/EUR Card| Global["Stripe / Global Acquirer"]
    
    Telco --> HealthCheck{"Provider Healthy?<br/>(Error Rate < 15%)"}
    EthSwitch --> HealthCheck
    Global --> HealthCheck

    HealthCheck -->|Yes| Primary["Route to Primary Provider"]
    HealthCheck -->|No: Tripped| Fallback["Auto-Failover to Secondary Provider"]
```

### 2.2 BIN Database & Heuristic Engine
1. **6-Digit BIN Recognition**:
   - `4xxxxx` $\to$ Visa
   - `51xxxx - 55xxxx` $\to$ Mastercard
   - `6049xx` $\to$ CBE EthSwitch Domestic Debit Card
   - `9xxxxx` $\to$ Ethio Telecom / Telebirr Direct Account
2. **Dynamic Route Evaluation Matrix**:
   - **Cost Optimization**: If `currency == "ETB"` and domestic card, route to local acquirer (0.5% fee vs 2.9% international card gateway fee).
   - **Merchant Route Override**: Check if merchant has set a forced provider in `merchant_provider_configs` (from Priority 4).
   - **Circuit Breaker Status**: Check Redis key `circuit:provider:<provider_id>:state`. If `OPEN`, divert immediately to standby provider.

### 2.3 gRPC API & Telemetry Contract
```protobuf
message DetermineRouteRequest {
  string bin = 1;              // "424242"
  string currency = 2;         // "ETB"
  int64 amount = 3;            // 50000 (500.00 ETB)
  string merchant_id = 4;
}

message DetermineRouteResponse {
  string provider_id = 1;      // "cbebirr", "telebirr", "stripe"
  string route_reason = 2;     // "lowest_interchange", "primary_fallback_active"
  int32 estimated_fee = 3;     // 250 (2.50 ETB)
  bool is_failover = 4;        // true if switched due to outage
}
```

---

## 💱 Feature 3: Multi-Currency FX & Dynamic Currency Conversion (`fx-service`)

### 3.1 Objective & Economic Mechanism
Empower global buyers to pay in their local currency (USD, EUR, GBP) while settling Ethiopian merchants in Ethiopian Birr (ETB), locking exchange rates with zero slippage risk.

### 3.2 Live Rate Feeds & Redis Cache Strategy
* **Rate Ingestion Worker**:
  - Pulls National Bank of Ethiopia (NBE) & Interbank Forex rates every 60 seconds.
  - Applies configurable platform spread (e.g. `1.8%` FX margin):
    $$\text{Rate}_{\text{Quoted}} = \text{Rate}_{\text{Interbank}} \times (1 - \text{Spread})$$
  - Writes to Redis: `fx:rates:USD_ETB`, `fx:rates:EUR_ETB` with 120s TTL.
* **15-Minute Guaranteed Quote Lock (`fxlock_<uuid>`)**:
  - Client requests quote $\to$ `fx-service` returns guaranteed rate and `lock_id`.
  - Redis persists `fx:lock:fxlock_89a12b` for 900 seconds.
  - When payment is executed, orchestrator verifies the lock has not expired.

### 3.3 Double-Entry Ledger Invariant for FX
For a $10.00 USD payment settled as 1,200.00 ETB (with 20 ETB FX margin):
| Journal Account | Debit | Credit | Currency |
| :--- | :--- | :--- | :--- |
| `Customer Funds Receivable (Card)` | 10.00 | 0.00 | USD |
| `FX Clearing Clearing (USD)` | 0.00 | 10.00 | USD |
| `FX Clearing Clearing (ETB)` | 1,220.00 | 0.00 | ETB |
| `Merchant Settlement Payable` | 0.00 | 1,200.00 | ETB |
| `Platform FX Spread Revenue` | 0.00 | 20.00 | ETB |
| **Sum** | **Balanced** | **Balanced** | **Zero-Discrepancy** |

---

## 🔗 Feature 4: Hosted Payment Links & Dynamic QR Codes (`payment-service`)

### 4.1 Objective & Capabilities
Enable no-code payment collection across social commerce, SMS invoices, and point-of-sale checkout:
1. **Public Hosted Payment Page (`/pay/:slug`)**: Beautiful, branded checkout page accepting cards, Telebirr, and CBE Birr.
2. **Dynamic EMVCo QR Codes**: Generates real EMVCo compliant / Telebirr native QR code images for instant smartphone scanning.

### 4.2 Data Schemas & Models
**`payment_db.payment_links`**:
```sql
CREATE TABLE payment_links (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    merchant_id UUID NOT NULL,
    slug VARCHAR(64) UNIQUE NOT NULL,             -- plink_8x92nmq
    title VARCHAR(255) NOT NULL,                  -- "Consulting Invoice #104"
    description TEXT,
    amount BIGINT,                                -- Minor units (NULL allows customer to enter amount)
    currency VARCHAR(3) NOT NULL DEFAULT 'ETB',
    link_type VARCHAR(20) NOT NULL DEFAULT 'MULTI_USE', -- SINGLE_USE, MULTI_USE
    status VARCHAR(20) NOT NULL DEFAULT 'ACTIVE', -- ACTIVE, INACTIVE, COMPLETED
    expires_at TIMESTAMP WITH TIME ZONE,
    redirect_url TEXT,
    qr_code_url TEXT,                             -- Pre-rendered QR code SVG/PNG
    metadata JSONB,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT NOW(),
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT NOW()
);
CREATE INDEX idx_payment_links_slug ON payment_links(slug);
CREATE INDEX idx_payment_links_merchant ON payment_links(merchant_id);
```

### 4.3 Dynamic EMVCo QR Generation Engine
* Encodes Merchant Account Information, Merchant Category Code (`5999`), Transaction Currency (`230` for ETB), Amount, and Checksum (CRC-16 CCITT).
* Endpoint `GET /api/v1/payment-links/:id/qr` returns SVG vector or base64 PNG data URL directly renderable in mobile apps and printed POS flyers.

---

## ⚖️ Feature 5: Dispute Management & Automated Evidence Submission (`dispute-service`)

### 5.1 Objective & Regulatory Lifecycle
Provide an automated, auditable chargeback resolution workflow compliant with Visa/Mastercard and telecom dispute protocols.

```mermaid
stateDiagram-v2
    [*] --> NEEDS_RESPONSE: Chargeback Initiated (Provider Callback)
    NEEDS_RESPONSE --> UNDER_REVIEW: Merchant Uploads Evidence Packet
    NEEDS_RESPONSE --> ACCEPTED: Merchant Accepts Chargeback
    NEEDS_RESPONSE --> LOST: Response Window Expired (7 Days)
    UNDER_REVIEW --> WON: Acquirer/Network Rules in Favor of Merchant
    UNDER_REVIEW --> LOST: Acquirer/Network Rules in Favor of Buyer
    WON --> [*]: Dispute Hold Released
    LOST --> [*]: Funds Reversed + Network Fee
    ACCEPTED --> [*]: Funds Reversed
```

### 5.2 Key Capabilities & Ledger Safeguards
1. **Automated Ledger Reserve Lock**:
   - The moment a dispute is created (`NEEDS_RESPONSE`), `ledger-service` immediately debits `Merchant Available Balance` and credits `Dispute Hold Account`.
2. **Pre-signed S3 Evidence Uploads**:
   - `POST /api/v1/disputes/:id/evidence/upload-url` generates secure pre-signed PUT URLs for merchant receipts, signed delivery receipts, and communication logs.
3. **Automated Evidence Compilation**:
   - `POST /api/v1/disputes/:id/submit-evidence` validates uploaded files, locks evidence, compiles an audit manifest, and transitions status to `UNDER_REVIEW`.
4. **Resolution Settlement**:
   - If `WON`: Funds held in dispute reserve are released back to merchant available balance.
   - If `LOST` or `ACCEPTED`: Held funds are settled to provider, and an itemized dispute processing fee (e.g. 150 ETB / $15 USD) is deducted.

---

## 📅 Implementation Sequencing Plan

| Step | Feature | Scope & Deliverables | Target Services |
| :---: | :--- | :--- | :--- |
| **Phase 1** | **Feature 1: PCI Card Vault** | • KMS Envelope Encryption & token persistence.<br>• `POST /api/v1/tokens` endpoint.<br>• Zero-PCI card authorization flow in `payment-service`. | `vault-service`<br>`payment-service`<br>`provider-service` |
| **Phase 2** | **Feature 2: Dynamic Routing** | • BIN analysis & routing engine.<br>• Provider health monitoring & auto-failover.<br>• Connect orchestrator to `routing-service`. | `routing-service`<br>`payment-service` |
| **Phase 3** | **Feature 3: Multi-Currency FX** | • Live rate fetching & Redis quote cache.<br>• 15-minute guaranteed rate lock (`fxlock_`).<br>• Multi-currency ledger balancing. | `fx-service`<br>`ledger-service` |
| **Phase 4** | **Feature 4: Hosted Links & QR** | • `payment_links` CRUD & slug routing.<br>• Public hosted payment checkout (`/pay/:slug`).<br>• Dynamic EMVCo QR code generator. | `payment-service`<br>`frontend` |
| **Phase 5** | **Feature 5: Dispute Engine** | • Evidence S3 pre-signed upload & bundler.<br>• Automated 7-day expiration worker.<br>• Ledger dispute hold & resolution reversal. | `dispute-service`<br>`ledger-service` |

---
*All 5 features maintain zero breaking changes to existing database tables, adhere to 64-bit integer financial math, and run locally without requiring early git commits.*

# EasyPay — Pan-African Payment Gateway

EasyPay lets a business in one African country take payments from customers in
another, in the customer's own mobile wallet and currency, and receive the money
in its own currency. It also takes ordinary domestic payments.

It is built as 21 deployed microservices in Go and TypeScript (plus vault-service,
ready for cards, and a Python fraud-model stub), a React dashboard, and
infrastructure as code for AWS.

> **Status (December 2026).** The software runs end to end against partner
> sandboxes and simulated banks: collection, FX, compliance, payout, returns,
> netting, bank settlement over PAPSS with a correspondent-bank fallback,
> reconciliation and a double-entry ledger. Real partner connections outside
> Ethiopia, the settlement bank link, licences and a production AWS account are
> still open. The full list is in [docs/remaining-work.md](docs/remaining-work.md).

---

## Contents

1. [The business](#1-the-business)
2. [How a cross-border payment works](#2-how-a-cross-border-payment-works)
3. [Features](#3-features)
4. [Architecture](#4-architecture)
5. [Services](#5-services)
6. [Shared packages](#6-shared-packages)
7. [Data](#7-data)
8. [Security](#8-security)
9. [Frontend](#9-frontend)
10. [Infrastructure and deployment](#10-infrastructure-and-deployment)
11. [Observability and operations](#11-observability-and-operations)
12. [Testing](#12-testing)
13. [Running it locally](#13-running-it-locally)
14. [Repository layout](#14-repository-layout)
15. [Further documentation](#15-further-documentation)

---

## 1. The business

**The problem.** Paying a business in another African country usually means a
card (which most people do not have), a slow bank transfer, or a money-transfer
agent. Mobile wallets are everywhere, but they stop at the border.

**What EasyPay does.**

| For | What they get |
|---|---|
| **Payers** | Pay with the wallet they already use (M-Pesa, telebirr, CBE Birr, MTN, Orange Money …), in their own currency, on a hosted checkout in their language (English, French, Arabic, Portuguese, Swahili, Amharic), by link, QR code, or on another phone. |
| **Merchants** | One API and one dashboard for domestic and cross-border payments. A price and FX rate fixed before the payer pays. Payouts in their own currency to their own wallet or account. Refunds, disputes, reports, webhooks, a TEST mode with sandboxes. |
| **The operator** | An admin console to open countries, schemes and corridors, set prices and FX spreads, watch liquidity, approve risky changes with a second person, reconcile partners' statements and see corridor KPIs. |

**How the money moves.** EasyPay does not wire each payment across the border.
It keeps a **liquidity pool** with a partner in each country. The payer's money
lands in the pool of the payer's country; the merchant is paid out of the pool
of the merchant's country, at once. Once an hour the pools are **netted**: what
each pair of countries owes the other is offset, and only the difference is
settled between banks, over **PAPSS** (the Pan-African Payment and Settlement
System) as ISO 20022 messages, with a **correspondent bank** as the fallback and
**treasury** by hand after that.

**How it earns.**

- A **fee** per payment from a price list: a rate in basis points plus a fixed
  amount, per merchant and currency, with tax shown separately. The fee is fixed
  before the payer pays.
- An **FX spread** per corridor on top of the market rate.
- **Subscriptions** for merchants (billing-service).
- Part of the fee can be shared with partners (revenue share, booked in the ledger).

**Rules it keeps.**

- **Fail closed with money.** When something is unknown (a partner does not
  answer, a key is missing, a rate is too old), the system stops and asks rather
  than guesses.
- **Every cent is booked twice.** Every movement is a balanced double-entry
  journal entry; checks prove the books balance.
- **Nobody is charged twice or for nothing.** Idempotency keys, status queries
  for lost answers, and automatic returns when a payout cannot be made.
- **Compliance before money moves.** Sanctions screening, payer details where the
  law asks for them (travel rule), and limits by the merchant's KYC tier.

---

## 2. How a cross-border payment works

Example: a Kenyan payer pays an Ethiopian merchant.

```mermaid
sequenceDiagram
    participant M as Merchant
    participant P as payment-service
    participant R as routing / pricing / fx
    participant C as compliance-service
    participant PV as provider-service
    participant L as liquidity-service
    participant S as settlement-service
    participant LG as ledger-service

    M->>P: POST /quotes (amount in KES, paid in ETB)
    P->>R: corridor KE→ET, fee, FX rate locked
    P-->>M: quote: payer pays X KES, merchant gets Y ETB
    M->>P: POST /payments (quoteId, payer phone, payer details)
    P->>C: screen payer, check limits
    P->>PV: collect X KES from the payer's M-Pesa (Kenya)
    PV-->>P: SUCCEEDED (callback or status query)
    P->>LG: book collection and fee
    P->>L: payment waits for money in the ET pool
    L-->>S: covered: pay out
    S->>PV: pay Y ETB to the merchant's wallet (Ethiopia)
    PV-->>S: paid out → settlement PAID_OUT
    Note over L: every hour: net KE↔ET, send the difference<br/>over PAPSS (pacs.009); refused → correspondent bank<br/>(pacs.008); refused again → held for treasury
```

**Payment status** (`payments.status`): `CREATED` → `PENDING` /
`REQUIRES_ACTION` → `PROCESSING` → `SUCCEEDED` or `FAILED`; also `UNKNOWN`
(partner's answer lost — resolved by a status query), `EXPIRED`, `CANCELLED`,
`REFUNDED`. A payment that never reaches a partner fails after 5 minutes.

**Settlement status** (cross-border, the money's way to the merchant):
`PENDING` → `SETTLED` (covered by the pool) → `PAID_OUT`. If the payout is
refused: `RETURN_PENDING` → `RETURNED` (the payer gets everything back) or
`RETURN_FAILED` (a person must act).

---

## 3. Features

**Payments**
- Domestic and cross-border mobile-money collection; cards are designed for
  (vault-service tokenization) but not live.
- Quotes with locked fee and FX rate; idempotency keys on every write.
- Hosted checkout sessions, payment links (API), QR checkout, "pay on another phone".
- Refunds (full and partial), automatic returns when a payout fails.
- Lost or late partner answers resolved by status queries; a request that never
  reached the partner is failed safely.

**Cross-border network**
- Country registry (currencies, business days, PAPSS membership), scheme catalog
  of African wallets and banks, corridors with their own spread, netting switch,
  payout retries and return time.
- Liquidity pools per country, currency and partner, with minimum and target
  balances; hourly netting; bank settlement over PAPSS or a correspondent bank.
- FX from several sources, rejected when sources disagree or rates are too old.

**Merchant tools**
- Dashboard: payments, settlements, invoices, refunds, disputes, reports and
  exports, team members with roles, API keys, webhooks, TEST/LIVE switch.
- Webhooks signed with HMAC, with a second secret during rotation, retried with
  back-off.
- Node SDK ([sdks/node](sdks/node)) and OpenAPI description ([docs/openapi.yaml](docs/openapi.yaml)).

**Operator tools**
- Admin console: merchants and KYC, corridors, countries, schemes, price list,
  FX spreads, liquidity and currency positions, settlement instructions,
  reconciliation breaks, corridor KPIs, compliance cases.
- Two-person approval in LIVE for changes that move money or set prices.
- Reconciliation of partners' and banks' statements (CSV, MT940, camt.053, API).

---

## 4. Architecture

```mermaid
flowchart LR
    subgraph Clients
      FE[React dashboard & checkout]
      API[Merchant servers / SDK]
    end
    FE & API --> GW[Gateway: nginx locally · ALB + WAF on AWS]
    GW --> T1[Public APIs<br/>auth · payment · merchant · billing]
    GW --> T2[Admin & BFF<br/>admin · dashboard · reporting · dispute]
    T1 & T2 -- gRPC + mTLS --> T3[Core services<br/>ledger · risk · provider · settlement · pricing<br/>fx · routing · liquidity · compliance · reconciliation<br/>notification · webhook · vault]
    T1 & T3 -- outbox → Kafka --> K[(Kafka)]
    K --> W[transaction · webhook · ledger · reporting · notification consumers]
    T3 --> PV[Partners: M-Pesa, telebirr, CBE Birr, sandboxes]
    T3 --> BK[Banks: PAPSS, correspondent bank<br/>ISO 20022 files]
    T1 & T2 & T3 --> DB[(PostgreSQL)]
    T1 & T3 --> R[(Redis)]
```

**Styles and patterns used**

| Pattern | Where |
|---|---|
| Microservices, one bounded context each | 21 deployed services, see §5 |
| Synchronous gRPC with mutual TLS | every service-to-service call |
| Transactional outbox → Kafka | payment, transaction, merchant: events are written in the same DB transaction as the change, then relayed |
| Idempotent consumers | ledger, webhook, notification, reporting, settlement |
| Orchestration (not choreography) for payments | payment-service drives each payment's state machine |
| Double-entry ledger | ledger-service; every journal entry balances |
| Backend for frontend | dashboard-service for the merchant dashboard |
| Advisory-lock job guards | scheduled jobs run once even with several copies |
| Versioned migrations | `packages/go-migrate` (Go), Prisma Migrate (TypeScript) |
| ISO 20022 messaging | pacs.008/009 out, pacs.002, camt.053/054 in |
| Adapters behind one interface | provider-service partner integrations |

**Languages**

- **Go 1.26** — the money core: payments, ledger, settlement, FX, routing,
  liquidity, compliance, reconciliation (Gin, GORM, gRPC, kafka-go, go-redis).
- **TypeScript on Node 20** — accounts and management APIs: auth, merchants,
  admin, dashboard BFF, reporting, notifications (Express, Prisma, grpc-js, kafkajs).
- **Python** — `risk-ml-worker`, a fraud-model stub; not deployed.
- **React 19 + TypeScript** — dashboard and checkout.
- **Terraform** — AWS infrastructure; **Bash/Node** — operations and test scripts.

---

## 5. Services

Ports are the ones used on AWS (`infra/terraform/modules/ecs/main.tf`). "Tier"
is the network security group it runs in.

### Public APIs (tier 1, behind the load balancer)

| Service | Lang | HTTP / gRPC | Role |
|---|---|---|---|
| **payment-service** | Go | 8084 / 50051 | The orchestrator. Quotes, payments, checkout sessions, refunds, returns, FX quotes. Drives each payment through risk, compliance, routing, pricing, FX and the partner; resolves lost answers by status queries; writes events to its outbox. Public paths: `/api/v1/payments`, `/checkout`, `/quotes`, `/fx/quote`. |
| **auth-service** | TS | 3001 / 50051 | Sign-in, refresh tokens (Redis), password reset, invitations, roles. Validates tokens for other services over gRPC. |
| **merchant-service** | TS | 3002 / 50052 | Merchants, KYC and tiers, API keys (stored as SHA-256 hashes), webhook configuration (secrets encrypted), payout destinations, preferences. |
| **billing-service** | Go | 3016 / — | Merchant subscriptions and invoices for the platform's own charges. |

### Admin and backend-for-frontend (tier 2)

| Service | Lang | HTTP | Role |
|---|---|---|---|
| **admin-service** | TS | 3003 | The operator's API: merchants, network (countries, schemes, corridors), prices, FX spreads, liquidity, treasury, reconciliation, approvals (two people in LIVE). |
| **dashboard-service** | TS | 3009 | BFF for the merchant dashboard; gathers data from the Go services over gRPC. Merchants reach disputes through it. |
| **reporting-service** | TS | 3008 | Builds reporting projections from Kafka events; charts and exports. |
| **dispute-service** | Go | 3017 | Disputes and chargebacks, evidence in object storage, deadlines. |

### Core (tier 3, private, gRPC only unless noted)

| Service | Lang | gRPC | Role |
|---|---|---|---|
| **ledger-service** | Go | 50053 | Double-entry journal and balances for every account: payer funds, merchant balances, fees, tax, pools, partners. |
| **risk-service** | Go | 50054 | Limits and velocity rules checked before collecting. ML scoring is off (`RISK_ML_ADDR` unset). |
| **provider-service** | Go | 50055 | Partner adapters: M-Pesa (Ethiopia), telebirr, CBE Birr, and sandboxes per country; collection, payout, refund, status query; signed callbacks; a conformance kit to certify a scheme. |
| **settlement-service** | Go | 50057 | Merchant payouts and their state machine, retries, returns when refused, tax rates. |
| **reconciliation-service** | Go | 50071 | Reads partners' and banks' statements (CSV, MT940, camt.053, API), matches them with what the services recorded, books them, keeps every break until explained. |
| **notification-service** | TS | 50058 | Emails (SMTP) from events, with retries and delivery leases. |
| **pricing-service** | Go | 50064 | Price list per merchant and currency, fees and tax, partners' revenue share. |
| **fx-service** | Go | 50067 | Rates from several sources (median within a band, at least N fresh sources, max age), spreads per corridor, rate locks for quotes. |
| **routing-service** | Go | 50066 | Country registry, scheme catalog, corridors, rail health and KPI baselines; chooses how a payment is collected and paid out. |
| **liquidity-service** | Go | 50069 | Pools per country/currency/partner, covering payouts, hourly netting, settlement instructions to PAPSS / correspondent bank / treasury as ISO 20022 files. |
| **compliance-service** | Go | 50070 | Sanctions lists and screening, travel-rule checks, KYC limits, cases and clearances, merchant re-screening. |
| **webhook-service** | Go | 50056 | Delivers signed webhooks to merchants with retries; own security group with outbound internet. |
| **vault-service** | Go | 50059 | Card tokenization (AES-256-GCM). Not called yet; deployed when card acquiring arrives. |

### Workers (tier 4, no inbound traffic)

| Service | Lang | Role |
|---|---|---|
| **transaction-service** | Go | Read model of transactions for dashboards and reports; relays its outbox to Kafka. |
| **risk-ml-worker** | Python | Fraud-score stub, not deployed (see remaining-work U4). |

Who may call which gRPC method is fixed in one place,
[packages/go-grpc-auth/policy.go](packages/go-grpc-auth/policy.go), and
documented in [docs/security/s2s-authorization-matrix.md](docs/security/s2s-authorization-matrix.md).

---

## 6. Shared packages

| Package | Purpose |
|---|---|
| `go-money` | Minor units (int64) ↔ decimal strings per currency; no floats for money. |
| `go-iso20022` | Build and read ISO 20022 messages (pacs.008, pacs.009, pacs.002, camt.053, camt.054). |
| `go-schemes` | Starting catalog of African payment schemes. |
| `go-msisdn` | Mobile-number checks for every country in the registry. |
| `go-pii` | AES-256-GCM sealing of personal data plus a keyed hash to find a person without storing who they are. |
| `go-grpc-auth` / `ts-grpc-auth` | mTLS credentials and the service-to-service method policy. |
| `go-callbackauth` | Verifies partners' callbacks (signatures). |
| `go-migrate` | Versioned SQL migrations with checksums and advisory locks; job locks. |
| `go-observability` / `shared-observability` | Metrics, tracing, database pool limits. |
| `go-logger`, `go-apierrors`, `api-errors` | Structured logs and one error format for every API. |
| `shared-kafka`, `event-schemas` | Kafka client (TLS, SCRAM) and event shapes. |
| `shared-auth` | Token checks for the TypeScript services. |
| `protobuf` | gRPC contracts for every service. |

---

## 7. Data

- **PostgreSQL** (one cluster; each service owns its tables or schema). Go
  services use SQL migrations in `services/<svc>/migrations`; TypeScript
  services use `prisma/migrations`. Nothing is created by the application at
  start in staging or production (`DB_MIGRATE_MODE=verify`); a release task runs
  [infra/scripts/run-migrations.sh](infra/scripts/run-migrations.sh) first.
- **Money** is always an integer of minor units with its currency.
- **Redis** — refresh tokens, rate limits, short-lived caches.
- **Kafka** — events (`payment.events`, `merchant.events`, `merchant.created`,
  `merchant.status.changed`, `merchant.config_updated`, …), 14-day retention.
- **Object storage** (S3; SeaweedFS locally) — KYC documents, dispute
  evidence, statements, reports.
- **Personal data** can be kept in a database in the person's own country
  ([docs/security/data-residency.md](docs/security/data-residency.md)).

---

## 8. Security

| Layer | What is in place |
|---|---|
| Edge | HTTPS only (TLS 1.2/1.3), AWS WAF with rate limits, nginx rate limit locally; production refuses to plan without a real domain and certificate. |
| Users | Passwords hashed with bcrypt (12 rounds); short-lived access tokens and refresh tokens kept in Redis; roles `SUPER_ADMIN`, `MERCHANT_OWNER`, `MERCHANT_ADMIN`, `MERCHANT_DEV`, `MERCHANT_MEMBER`. |
| Merchants' servers | API keys per environment (TEST/LIVE), stored as SHA-256 hashes, shown once. |
| Service to service | Mutual TLS on every gRPC call, a per-method allow-list; a service will not start without its certificate in staging or production. |
| Partners | Callbacks verified by signature; outbound to partners over TLS. |
| Webhooks | HMAC-signed; signing secrets encrypted at rest (AES-256-GCM); live endpoints must be HTTPS. |
| Data at rest | Personal data sealed with AES-256-GCM (separate keys per purpose); card data only in vault-service; RDS, S3, MSK, SNS and secrets encrypted with KMS. |
| Kafka | TLS with certificate checking, SASL/SCRAM-SHA-512 on MSK. |
| Secrets | AWS Secrets Manager in the cloud; never in git. |
| Operator actions | Two-person approval in LIVE for money and price changes; audit trail of who changed what. |
| Card checks | A LIVE payment that needs 3-D Secure is refused until a real acquirer is connected. |
| Supply chain | CI runs `npm audit`, `govulncheck` for every Go module, and Trivy on code and every image before it is pushed. |

There is no end-to-end encryption in the strict sense (the gateway must read a
payment to route it). Field-level encryption from the payer's device is planned
(remaining-work S6). Details: [docs/security.md](docs/security.md),
[docs/security/scanning.md](docs/security/scanning.md).

---

## 9. Frontend

[frontend/](frontend) — **React 19, TypeScript 6, Vite 8, Tailwind CSS 4,
React Router 7, Recharts, Zod**; light and dark themes.

- **Merchant dashboard** — payments, settlements, invoices, disputes, reports,
  team, API keys, webhooks, TEST/LIVE.
- **Admin console** — network (countries, schemes, corridors), price list,
  liquidity and currency positions, corridor KPIs, reconciliation, approvals.
- **Public pages and hosted checkout** — checkout sessions, QR, pay on another
  phone; six languages.

Routes: [docs/frontend/route-map.md](docs/frontend/route-map.md). Tests: unit
tests (`npm test`) and Playwright end-to-end and accessibility tests (axe) in
[frontend/e2e](frontend/e2e).

---

## 10. Infrastructure and deployment

**AWS (eu-north-1), Terraform in [infra/terraform](infra/terraform):**

| Part | Detail |
|---|---|
| Network | VPC over two availability zones: public, private-app and private-data subnets; a NAT gateway per zone; VPC endpoints for ECR, Secrets Manager, logs. |
| Ingress | Application Load Balancer with ACM certificate, Route 53, WAFv2; CloudFront for the frontend. |
| Compute | ECS Fargate, at least two copies of every service in production, rolling deploys with automatic rollback, Cloud Map service discovery. |
| Data | RDS PostgreSQL Multi-AZ (≥ db.t4g.medium) behind RDS Proxy, 30-day backups, deletion protection; ElastiCache Redis with failover; Amazon MSK (Kafka); S3 with KMS. |
| Monitoring | CloudWatch alarms (database, load balancer, Redis, ECS, `ALERT:` log lines) to an SNS topic with email, SMS and webhook receivers. |
| State | Terraform state in encrypted S3 with DynamoDB locking. |

Environments: `environments/staging` and `environments/production`
(production refuses unsafe settings at plan time).

**Releases** ([docs/deployment/production-release.md](docs/deployment/production-release.md)):
- *Staging* — every push to `main`: build, scan, push images tagged with the
  commit SHA, run migrations as a one-off ECS task, roll each changed service.
- *Production* — `Production Deploy` workflow for one commit of `main`, after a
  reviewer approves: same steps, image tags are immutable.
- *Infrastructure* — `Terraform Production` workflow (plan / apply).

---

## 11. Observability and operations

- **Metrics** — Prometheus and Grafana (`make monitoring`), alert rules with
  tests (`make test-alerts`), SLOs in [docs/operations/slo.md](docs/operations/slo.md).
- **Tracing** — OpenTelemetry to Jaeger locally.
- **Logs** — structured JSON; `ALERT:` lines become alarms in the cloud; Dozzle locally.
- **Runbooks** — [docs/operations/runbooks.md](docs/operations/runbooks.md);
  capacity and connection budget — [docs/operations/capacity.md](docs/operations/capacity.md);
  backups and restore drill — [docs/database/backup-and-recovery.md](docs/database/backup-and-recovery.md).

---

## 12. Testing

| Kind | How |
|---|---|
| Go unit and integration | `go test ./...` per module; coverage floors per module in CI ([scripts/ci/go-coverage.txt](scripts/ci/go-coverage.txt)) |
| TypeScript services | Jest with coverage thresholds |
| Frontend | unit tests, Playwright end-to-end and accessibility (15 scenarios) |
| On the running stack | [scripts/tests](scripts/tests): auth and roles, payment flow and state machine, idempotency and concurrency, ledger invariants, failure recovery, notifications, reporting, admin, compliance, reconciliation, load and chaos (`18`), corridor scenarios (`19`), bank refusal and reroute (`20`) |
| Partners | conformance kit in provider-service |
| Security | CI scans (§8) |

Sandbox behaviour is driven by the payer's phone number (last digit: `1` pays,
`0` declines, `7` insufficient funds, …) — see [docs/cross-border-quickstart.md](docs/cross-border-quickstart.md).

---

## 13. Running it locally

Requirements: Docker with Compose, Node 20, Go 1.26 (only to run Go tests outside containers).

```bash
cp .env.example .env              # then fill in the secrets it asks for
make dev-up                       # whole stack with live reload (Go and Node)
cd frontend && npm install && npm run dev   # dashboard on http://localhost:5173
```

| URL | What |
|---|---|
| http://localhost:8080 | API gateway (nginx) |
| http://localhost:5173 | Dashboard and checkout (Vite) |
| http://localhost:8025 | Mailhog (emails sent by the system) |
| http://localhost:16686 | Jaeger (traces) |
| http://localhost:8765 | Dozzle (container logs) |
| http://localhost:3030 | Grafana (after `make monitoring`) |
| localhost:5433 | PostgreSQL (`make db` for a shell) |

More: [docs/local-development.md](docs/local-development.md) and
[docs/cross-border-quickstart.md](docs/cross-border-quickstart.md).

---

## 14. Repository layout

```
services/          23 service folders: 21 deployed, vault-service, risk-ml-worker stub (one folder each: cmd/, internal/, migrations/ or src/, prisma/)
packages/          shared Go modules, TypeScript packages and protobuf contracts
frontend/          React dashboard, admin console and checkout
sdks/node/         Node SDK for merchants
infra/
  terraform/       AWS modules and the staging / production environments
  migrator/        release image that applies all migrations
  scripts/         migration and ECS deploy scripts
  nginx/ prometheus/ monitoring/ certs/   local gateway, alerting, dev certificates
scripts/
  tests/           tests against the running stack
  ci/ ops/ dev/    CI helpers, operations checks, dev tooling
docs/              architecture, security, operations, deployment, API (OpenAPI)
.github/workflows/ CI, security scans, staging deploy, production deploy, Terraform
```

---

## 15. Further documentation

| Topic | Document |
|---|---|
| What is left before live payments | [docs/remaining-work.md](docs/remaining-work.md) |
| Cross-border quick start | [docs/cross-border-quickstart.md](docs/cross-border-quickstart.md) |
| Payment lifecycle | [docs/payment-lifecycle.md](docs/payment-lifecycle.md) |
| Ledger | [docs/ledger.md](docs/ledger.md) |
| Settlement and reconciliation | [docs/settlement.md](docs/settlement.md), [docs/reconciliation.md](docs/reconciliation.md) |
| Webhooks | [docs/webhook.md](docs/webhook.md) |
| Partner integration | [docs/provider-integration.md](docs/provider-integration.md) |
| gRPC dependencies | [docs/architecture/grpc-dependency-matrix.md](docs/architecture/grpc-dependency-matrix.md) |
| Kafka | [docs/kafka.md](docs/kafka.md) |
| Environment variables | [docs/deployment/environment-variable-matrix.md](docs/deployment/environment-variable-matrix.md) |
| API reference | [docs/openapi.yaml](docs/openapi.yaml) |

# Does our payment gateway solve EAG-03? — Codebase Gap Analysis

> Companion to [EAG-03-payment-network-plan.md](EAG-03-payment-network-plan.md).
> Scope: every service under `services/`, the provider adapters, the gateway configs, and the deployment configs, read on 9 Dec 2026.

---

## 1. Short answer

**No — not yet. It solves a different problem.**

| | Our gateway today | What EAG-03 needs |
|---|---|---|
| Problem solved | A merchant **in Ethiopia** collects **ETB** from local customers (telebirr, CBE Birr, M-Pesa Ethiopia, cards) and is paid out locally | A business **in country B** collects from a customer **in country A** on the customer's own mobile money, and is paid **in its own currency** |
| Direction | Domestic acquiring (one country, one currency per payment) | Cross-border collection + FX + inter-country settlement (PAPSS) + payout |
| Rails | Ethiopian wallets and cards | ET's 18-country mobile-money network (MTN MoMo, Airtel, Orange, Wave, M-Pesa KE, …) + PAPSS |

It is still a **strong foundation**: roughly **40–50%** of the building blocks a cross-border network needs already exist (double-entry ledger, payment state machine with idempotency and recovery, merchant/KYC model with country fields, reconciliation engine, payout state machine, observability, SDK, webhooks). What is missing is the cross-border core (multi-currency payment model, live FX, PAPSS, mobile-money payouts, netting, multi-country compliance). There are also **security and money-correctness defects that must be fixed before any real money moves** (Section 4).

This is a good story for the KAMA application: *"we are not starting from slides — we have a working domestic gateway, and the pilot extends it cross-border."* But do not claim it already solves the challenge.

---

## 2. Service-by-service assessment

Legend: ✅ reusable as-is · 🟡 reusable with changes · 🔴 missing or stub

| Service | What it does today | Fit for EAG-03 | Gap |
|---|---|---|---|
| `payment-service` (orchestrator, 4.5k LOC) | Collect a payment from one provider in one currency; idempotency, OCC, state history, recovery workers, outbox | 🟡 | `Payment` has a single `Currency`, no payer country, no payee/settlement currency, no FX lock reference, no corridor ([payment.go](../../../services/payment-service/internal/domain/payment.go)). Needs a cross-border payment aggregate with collection leg, FX leg, settlement leg, payout leg |
| `provider-service` | Adapters: telebirr (real RSA signing), M-Pesa (Safaricom **Ethiopia** Daraja STK push), CBE Birr (HMAC), AwashPay (stub), card (fake) | 🟡 | All Ethiopia-only. No MTN MoMo, Airtel Money, Orange Money, Wave, M-Pesa Kenya, or ET's aggregators. Adapter interface has only `InitiatePayment`/`InitiateRefund` — no **payout/disbursement (B2C)**, no **status query**, payer phone passed through `ctx` ([provider.go](../../../services/provider-service/internal/domain/provider.go)). Phone normalisation is Ethiopian-only (`NormalizeEthiopianPhone`). Adapters are built per request with placeholder URLs ([service/provider.go](../../../services/provider-service/internal/service/provider.go)) |
| `fx-service` | In-memory FX engine with 8 **hard-coded** rates, 1.8% spread, 15-min locks | 🔴 | **Not called by any other service** (no `LockExchangeRate`/`GetExchangeRate` callers). Rates hard-coded ([fx_engine.go](../../../services/fx-service/internal/engine/fx_engine.go)); locks held in memory (lost on restart, not shared across replicas); `float64` money math; no XOF/GHS/NGN/UGX/TZS/RWF etc.; no rate source |
| `ledger-service` | Double-entry, balanced entries, unique reference, accounts keyed by owner+group+currency+env, reserve/release/settle | ✅/🟡 | Each `JournalEntry` has **one currency** — correct, but cross-currency flows need two linked entries through **FX position / clearing accounts**. No country dimension, no partner nostro/float accounts, no liquidity pools for netting, no cost ledger |
| `settlement-service` | Payout state machine (reserve → submit → complete/release), idempotency, statements | 🟡 | The only payout provider is a **stub that returns UNKNOWN** ([bank_transfer.go](../../../services/settlement-service/internal/infrastructure/provider/bank_transfer.go)). No mobile-money payout, no PAPSS, no cross-border payout |
| `routing-service` | BIN lookup + provider health | 🟡 | Card-BIN and Ethiopian-prefix based; every wallet is tagged `Country: "ET"` ([router.go](../../../services/routing-service/internal/engine/router.go)). Needs corridor routing: (payer country, scheme) → collection partner; (payee country) → payout partner; netting vs PAPSS decision |
| `reconciliation-service` | Statement ingestion + matcher against ledger; samples for telebirr CSV, CBE CSV, Bank of Abyssinia MT940 | ✅/🟡 | Good base. Needs parsers per country partner, PAPSS/bank camt.053 statements, and **multi-leg** matching (one cross-border payment = 3–4 external records) |
| `merchant-service` | Merchants with `country`, `defaultCurrency`, KYC profile + documents, limits per currency, payment methods | ✅/🟡 | Good base. Needs per-country KYB rules, enabled corridors, payout destinations per country (mobile money or bank) |
| `compliance-worker` | Cron that flags merchants whose **name contains** "sanctioned", "cartel", … ([app.ts](../../../services/compliance-worker/src/app.ts)) | 🔴 | A demo, not compliance. Needs real sanctions lists (UN, OFAC, EU, local), payer screening, transaction monitoring, per-country limits, regulatory report exports for the licensed partner |
| `risk-service` / `risk-ml-worker` | Rules-based risk; ML worker folder is **empty** | 🟡/🔴 | Add corridor velocity/limits; ML worker has no code |
| `pricing-service` / `billing-service` | Fee calculation, merchant billing | 🟡 | Needs corridor pricing (fee + FX spread + partner/PAPSS costs) and the all-in cost per payment for the KPI |
| `transaction-service`, `dashboard-service`, `reporting-service` | Read models, merchant dashboard, reports | 🟡 | Add corridor KPIs: settlement time per leg, cost per payment vs baseline |
| `webhook-service`, `notification-service` | Merchant webhooks & notifications | ✅ | New event types only |
| `dispute-service` | Disputes | 🟡 | Cross-border refund/dispute rules per scheme |
| `auth-service`, `vault-service`, `admin-service`, `packages/*` | Auth, KMS/vault, admin, mTLS, observability, shared libs | ✅ | Reusable |
| `sdks/node` | Merchant SDK (incl. new `wallet.ts`) | ✅/🟡 | Add cross-border collection + payout calls |
| Observability (OTel, Prometheus, Jaeger) + `PaymentStateHistory` | Timestamps on every state change | ✅ | This is exactly what the **settlement-time KPI** needs — a real advantage |

---

## 3. Mapping to the EAG-03 requirements

| EAG-03 requirement | Status | Notes |
|---|---|---|
| Collect from a customer's mobile money in another African country | 🔴 | Only Ethiopian wallets. Need ET's aggregator(s) or the MNOs in the pilot countries |
| Merchant receives own currency | 🔴 | No FX in the payment path; payout provider is a stub |
| FX quote / lock | 🔴 | Engine exists but unused, hard-coded, in memory |
| PAPSS bank-to-bank leg (ISO 20022) | 🔴 | Nothing |
| Netting with ET local balances | 🔴 | Nothing (ledger can model it once pool accounts exist) |
| Payout to mobile money / bank in country B | 🔴 | Settlement state machine ✅, provider 🔴 |
| Double-entry ledger, idempotency, recovery | ✅ | Strong |
| End-to-end reconciliation | 🟡 | Engine ✅, multi-leg + new parsers 🔴 |
| Measure settlement time | 🟡 | State history + traces ✅; per-leg timestamps for new legs 🔴 |
| Measure total cost per payment | 🔴 | No cost ledger (scheme + partner + PAPSS + FX costs) |
| Multi-country KYC/AML | 🔴 | KYC data model ✅; screening/monitoring 🔴 |
| Licensing path | n/a | Not a code problem — see the plan doc §7 |
| Merchant API, dashboard, webhooks, SDK | ✅ | Reusable |

---

## 4. Defects that must be fixed before any real money moves

These are independent of EAG-03. Fix them first: an enterprise partner (and any security review in the pilot) will find them.

### 🔴 Critical

**C1. Provider callbacks are unauthenticated and unsigned → anyone can mark a payment as paid.**
`HandleTelebirrCallback`, `HandleCbebirrCallback`, `HandleMpesaCallback` ([payment.go:562](../../../services/payment-service/internal/handler/http/payment.go#L562), [:617](../../../services/payment-service/internal/handler/http/payment.go#L617), [:676](../../../services/payment-service/internal/handler/http/payment.go#L676)) parse the JSON and call `ResolvePaymentStatus(... "SUCCESS" ...)` with **no signature check, no source check, and no amount/currency check**. The verification functions already exist (`VerifyCbeSignature`, `TelebirrAdapter.VerifySignature`) but are never called. `ResolvePaymentStatus` then posts the full amount to the merchant's ledger ([orchestrator.go:292](../../../services/payment-service/internal/service/orchestrator.go#L292)).
*Failure:* a merchant creates a payment, POSTs a fake "Completed" callback with its ID → balance credited → paid out.
*Fix:* verify signatures; confirm with the provider's status-query API before crediting; check amount and currency match; allow-list provider IPs.

**C2. `/api/v1/payments/callbacks/simulate` is registered in the production router.**
[router.go:64](../../../services/payment-service/internal/infrastructure/router/router.go#L64) — no environment guard, no auth. `nginx.monolith.conf` forwards the whole `/api/v1/payments` prefix, so in the monolith deployment (`render.yaml`) this endpoint is public. Same impact as C1 with even less effort.
*Fix:* register only when `ENV != production`, and scope it to TEST-environment payments.

**C3. The card adapter returns `SUCCESS` without calling any network.**
[card_acquiring.go:39](../../../services/provider-service/internal/integration/card_acquiring.go#L39) — any LIVE payment routed to `card`/`stripe`/`cybersource`/`ethswitch` succeeds and is credited without money moving.
*Fix:* return an error (`not implemented`) in LIVE until a real acquirer is integrated.

**C4. Refunds report `SUCCESS` when nothing was refunded.**
- CBE Birr: always `SUCCESS`, never calls the API ([cbebirr.go:141-143](../../../services/provider-service/internal/integration/cbebirr.go#L141)).
- AwashPay: `SUCCESS` stub ([awashpay.go:41](../../../services/provider-service/internal/integration/awashpay.go#L41)).
- telebirr: `SUCCESS` when credentials are missing ([telebirr.go:456](../../../services/provider-service/internal/integration/telebirr.go#L456)), and `SUCCESS` synchronously after the request without confirming ([telebirr.go:515](../../../services/provider-service/internal/integration/telebirr.go#L515)).
- M-Pesa: `SUCCESS` when credentials are missing **or when the OAuth token call fails** ([mpesa.go:338-345](../../../services/provider-service/internal/integration/mpesa.go#L338)).
*Failure:* the ledger debits the merchant and marks the refund done; the customer never receives the money; reconciliation breaks.
*Fix:* missing config or a failed call → `FAILED`/`UNKNOWN`, never `SUCCESS`; resolve refunds through callbacks or status queries.

### 🟠 High

**H1. M-Pesa charges a default phone number when none is supplied.**
`extractPhoneNumber` falls back to `MPESA_TEST_PHONE` or `251700000000` ([mpesa.go:205](../../../services/provider-service/internal/integration/mpesa.go#L205)). Worse: the checkout collects `phoneNumber`, but `InitiatePaymentRequest` in `provider.proto` has **no phone field**, so the phone never reaches provider-service and M-Pesa **always** uses the fallback. In LIVE the payment prompt goes to the wrong number. *Fix:* phone is a required, validated field on the request (not `ctx`); fail if absent.

**H2. Silent fee fallback.** If pricing-service fails, the orchestrator charges a hard-coded `2.9% + 30` ([orchestrator.go:244](../../../services/payment-service/internal/service/orchestrator.go#L244), [:315](../../../services/payment-service/internal/service/orchestrator.go#L315)) with `float64` math. In a cross-border product the fee is part of a quoted price — this must fail closed or use the fee locked at quote time.

**H3. compliance-worker impersonates admin-service.** It loads `admin-service.crt` "to bypass policy for MVP" and falls back to **insecure** gRPC credentials ([app.ts:24](../../../services/compliance-worker/src/app.ts#L24)). Give it its own identity and policy; never fall back to insecure.

**H4. FX locks are in memory.** A restart or a second replica loses or doesn't see locks → quoted rate cannot be honoured. Persist locks (Postgres/Redis), use integer or decimal math.

### 🟡 Medium

**M1. Microservices gateway doesn't route provider callbacks.** `infra/nginx/nginx.conf` exposes only `^/api/v1/payments/[^/]+$` and similar, so `/api/v1/payments/callbacks/*` is unreachable there — real callbacks would never arrive in that deployment (the reverse of C2). Decide the callback ingress once, and secure it (C1).

**M2. Placeholder credentials / URLs in code** (`https://api.telebirr.example`, `"app-id"`, `"client-id"`, `"secret"` in [service/provider.go](../../../services/provider-service/internal/service/provider.go)). Load all provider config from vault/env per environment and per country; fail at startup if missing in LIVE.

**M3. `risk-ml-worker` is empty** while README presents it as a service. Either remove it from docs/compose or implement it.

---

## 5. What to build for EAG-03 (on top of what exists)

### 5.1 Domain changes
1. **`CrossBorderPayment` aggregate** (in payment-service or a new `corridor-service`): payer country/currency/MSISDN, payee merchant country/currency, FX lock ID, fees quoted, and four legs: `collection`, `fx`, `settlement` (netting | PAPSS), `payout` — each with its own state, external reference, and timestamps.
2. **Ledger chart of accounts for corridors:** per-country **collection float** (asset), **partner payable**, **FX position** per currency pair, **PAPSS clearing** (asset in transit), **netting pool** (ET local balance, if agreed), **cost** (expense) accounts per fee type. Cross-currency = two balanced single-currency entries linked by a shared `corridor_payment_id`.

### 5.2 New / extended components
| # | Component | Where | Notes |
|---|---|---|---|
| 1 | Provider adapter interface v2: `Collect`, `Payout`, `QueryStatus`, `Refund`, `VerifyCallback`; explicit `PayerMSISDN`, `Country` | provider-service | Keep v1 adapters working behind it |
| 2 | Adapters for ET's aggregator(s) and pilot-country MNOs | provider-service | Determined in immersion week 1 |
| 3 | Mobile-money payout providers (B2C) | settlement-service | Replace `BankTransferProvider` stub |
| 4 | PAPSS adapter via partner bank (ISO 20022 pacs.008/pacs.002/camt.053) | new `papss-adapter` or settlement-service | Probably file/API through the bank, not direct |
| 5 | FX: persistent locks, rate source per corridor, integer math, wired into the payment flow | fx-service + payment-service | |
| 6 | Liquidity & netting engine | new `liquidity-service` | Pools per currency, net settlement cycles, thresholds |
| 7 | Corridor routing | routing-service | (country, scheme) → partner; netting vs PAPSS |
| 8 | Cost ledger + KPI dashboard | ledger, pricing, dashboard | Settlement time per leg; all-in cost vs baseline |
| 9 | Compliance: sanctions lists, payer screening, per-country limits, monitoring, licensee report exports | compliance-worker / risk-service | |
| 10 | Multi-leg reconciliation + new parsers | reconciliation-service | |

### 5.3 Suggested order
| Phase | When | Work |
|---|---|---|
| **0 — Harden** | Before applying / Dec 2026 | Fix C1–C4, H1–H4 (≈1–2 weeks). Do this regardless of KAMA |
| **1 — Model** | Dec–Jan | CrossBorderPayment aggregate, ledger accounts, FX persistence + wiring, adapter interface v2, cost ledger. Demo in sandbox with mock partners: ETB ↔ KES end to end |
| **2 — Integrate** | Immersion (Jan 2027) | Adapters for ET's actual partners in the 2 pilot countries; partner bank / PAPSS interface spec |
| **3 — Pilot** | Mar–May 2027 | Live corridor, netting, compliance, KPI dashboard (see plan doc §6) |

### 5.4 Demo to attach to the KAMA application (achievable before 7 Jan)
A sandbox video: customer pays on (mock) mobile money in country A → FX locked → ledger entries in both currencies → (mock) PAPSS settlement → payout to merchant in country B → reconciliation clean → dashboard shows settlement time and cost per leg. Built on the real ledger, orchestrator, settlement and reconciliation services, with mock partner adapters clearly labelled as mocks.

---

## 6. How to describe the system honestly in the application

> "We have built a working multi-service payment gateway for Ethiopian merchants — double-entry ledger, idempotent payment orchestration with recovery, telebirr / M-Pesa / CBE Birr integrations, payouts, reconciliation, webhooks and an SDK. For EAG-03 we will extend it from domestic acquiring to cross-border collection: multi-currency payments with FX, PAPSS settlement through a partner bank, mobile-money payouts in the destination country, and netting against Ethiopian Airlines' local balances."

Avoid claiming: live cross-border payments, PAPSS integration, live FX, multi-country compliance, or production card acquiring — none exist yet.

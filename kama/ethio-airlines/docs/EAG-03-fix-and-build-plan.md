# EAG-03 · Fix & Build Plan (step by step)

> Input: [EAG-03-codebase-gap-analysis.md](EAG-03-codebase-gap-analysis.md) · Target: [EAG-03-payment-network-plan.md](EAG-03-payment-network-plan.md)
> Status: **Phases 1–2 done; Phase 3 in progress (3.1–3.6 and 3.9 done, 3.2 real partners pending).**

## Progress (9 Dec 2026)

| Step | Status | Notes |
|---|---|---|
| 1.1 Verify callbacks | ✅ Done | New shared package `packages/go-callbackauth`. Telebirr RSA, CBE Birr HMAC (header or body), M-Pesa per-payment URL token. Amount and currency checked against the payment (`ResolveProviderCallback`). A missing key means callbacks are rejected (503). |
| 1.2 Simulator | ✅ Done | Registered only with `ENABLE_CALLBACK_SIMULATOR=true`, TEST payments only, and blocked (404) in both production nginx configs. |
| 1.3 Card adapter | ✅ Done | Refuses with `ErrProviderNotIntegrated`. The gRPC handler now returns `FAILED` (not a transport error, which payment-service read as TIMEOUT/UNKNOWN). |
| 1.4 Refunds | ✅ Done | No adapter reports refund `SUCCESS` without the provider confirming it. A failed refund now releases the amount it reserved on the payment. |
| 1.5 Payer phone | ✅ Done | `payer_msisdn` and `payer_country` added to `provider.proto` and passed from API and checkout to the adapter. No default number. Payer phone is never serialised. |
| 1.6 Status query | ✅ Done (in 3.1) | payment-service stores the provider's reference (`provider_ref`) when a payment starts. A worker asks the provider about payments that have waited 2 min–24 h. Only a final answer (SUCCESS/FAILED) changes the payment; PENDING/UNKNOWN leave it waiting. SUCCESS goes through the same completion path as a callback. |
| 1.7 Fee fallback | ✅ Done | No `2.9% + 30` anywhere. Synchronous success, callback and recovery worker all use one `completePayment`: if pricing or the ledger is down, the payment stays `COMPLETION_PENDING` and is retried (it used to go to `UNKNOWN` and never be recovered). The provider transaction ID is stored and sent to the ledger. The ledger client no longer credits the placeholder account `2222…` when the merchant account lookup fails. |
| 1.8 Compliance identity | ✅ Done | Own certificate (`infra/certs/compliance-worker.*`) and merchant-service policy entry. No insecure fallback. Nightly cron (`COMPLIANCE_CRON`). |
| 1.9 Gateway routing | ✅ Done | `/api/v1/payments/callbacks/` routed in `nginx.conf` and `nginx.local.conf`. All three configs pass `nginx -t`. |
| 2.1 Provider config | ✅ Done | Adapters built once at startup from `PROVIDERS_ENABLED` plus each provider's keys (`internal/integration/config.go`). An enabled provider with missing config stops startup. TEST always uses the mock; LIVE to a provider that isn't enabled is refused. `knownCodes` fallback removed: providers come from the `providers` table, seeded once from a catalog with stable IDs (`ProviderIDForCode`, shared with payment- and reconciliation-service). Rows carry `country`. Telebirr `InsecureSkipVerify` is opt-in only; the Vercel "simulate" redirect is gone. Config is per provider, not yet per country, and capabilities (`COLLECT`/`PAYOUT`) arrive with the 3.1 interface. |
| 2.2 Phone numbers | ✅ Done | `NormalizeMSISDN(phone, country)` with ET, KE, UG, TZ, RW, GH, SN, NG rules. `NormalizeEthiopianPhone` removed. |
| 2.3 Currency table | ✅ Done | New shared `packages/go-money`: ISO 4217 exponent and numeric code per currency, parse/format with no floats, unknown currency rejected. Used by payment-service (amount parsing, `currency` validator on every API request, EMVCo QR amount and currency code), provider-service (Telebirr, CBE Birr amounts; M-Pesa whole units) and reconciliation-service (CSV/MT940 parsers). |
| 2.4 FX rates | ✅ Done | No rates in code. `fx_rates` and `fx_rate_locks` tables; rates set with the new `SetExchangeRate` gRPC method (admin-service only). `FX_SPREAD_BPS` and `FX_MAX_RATE_AGE` required, `FX_LOCK_TTL` optional. Stale rate → quote refused. Exact math (`math/big`), conversion uses each currency's decimals and rounds down. Locks persist across restarts. Responses carry `rate_decimal` and `converted_amount`. |
| 2.5 Cleanups | ✅ Done | `risk-ml-worker` marked as a stub; risk-service calls it only if `RISK_ML_ADDR` is set, and ML can no longer soften a rules BLOCK/REVIEW. `ENVIRONMENT` is read once for public payments and documented. dispute-service uses the merchant's own ledger account. The ledger no longer creates accounts for unknown IDs. Settlement `/calculate` no longer invents a 100,000 ETB gross and respects the period. Payment links authenticate by API key and check ownership. `.env.example` lists every new variable. |
| 3.1 Adapter interface v2 | ✅ Done | `Collect`, `Payout`, `Refund`, `QueryStatus`, each returning `Result{Status, ExternalRef, Fee, RedirectURL}` (the `"REDIRECT:<url>"` status string is gone). New gRPC `Payout` and `QueryStatus`. M-Pesa: STK query (status), B2C payout, reversal with the original receipt (`MPESA_RESULT_URL`/`MPESA_TIMEOUT_URL`; all four initiator values or none). Telebirr now refuses non-ETB (it used to charge any amount as ETB). Refunds send the provider's reference of the original payment. **Deviation:** `VerifyCallback` is not on the adapter: callbacks arrive at payment-service and are verified there (one tested path). **Open:** Telebirr refund/payout/query and CBE Birr refund/payout/query are refused until their APIs are confirmed (3.2); reversal and B2C results arrive at `MPESA_RESULT_URL`, which is handled in 3.6. |
| 3.2 Partner adapters | 🟡 Sandbox done; real partners wait for immersion week 1 | `SANDBOX_PROVIDERS` declares simulated schemes (`sandbox_ke:KE:KES:150`, …), seeded into the provider catalog and served for TEST payments only (enabling one for LIVE fails at startup). They behave like a real async scheme: accepted as PENDING, resolved by status query (the 3.1 worker), with a simulated provider fee for the cost KPI. Outcome by the party's last digit: 0 declined, 9 never completes, else paid. A real partner adapter implements the same 4 methods and is added to `RegistryFromEnv` with its config loader. |
| 3.3 FX wired into payments | ✅ Done | Locks were already persisted with exact math (2.4). New `ConsumeExchangeRateLock`: a conditional update binds an unexpired lock to one payment (a race test confirms exactly one of 10 concurrent payments wins; a retry by the same payment is safe; once bound, the rate holds past expiry). Amount and currency pair must match the quote. Locks record the FX margin (`spread_cost`). payment-service calls it **before** risk and the provider, so no money moves without a rate. fx-service now has a Dockerfile, a compose service and `FX_SERVICE_ADDR`; both images build. |
| 3.4 Cross-border payment + legs | ✅ Done (collection + FX legs) | `POST /api/v1/payments` takes `settlementCurrency` and optional `fxLockId`; `GET /api/v1/fx/quote` returns a lock to show the price first. New nullable payment fields: `is_cross_border`, `settlement_currency`, `settlement_amount`, `fx_lock_id`, `fx_rate`, `fee_amount`, `settlement_status`. New `payment_legs` table, written **in the same transaction** as the payment's state change, so legs never disagree with the payment; later updates merge, never erase a reference or cost. COLLECTION leg (provider ref, provider fee, start/end) and FX leg (converted amount, spread cost) are recorded; SETTLEMENT and PAYOUT legs come with 3.6/3.7. Domestic payments are unchanged (no legs). Without fx-service, cross-border is refused with 422 before a payment is created. **Open:** the ledger entry is still posted in the collection currency; the two-currency entry through `FX_POSITION` is 3.9. Checkout/QR payments stay domestic. |
| 3.5 Corridors | ✅ Done (payout destinations → 3.6) | routing-service now has a database (`DATABASE_URL`) with `corridors` (src/dst country and currency, collect and payout provider, enabled, min/max amount, daily limit, netting flag; ID derived from the key), `merchant_corridors` and `corridor_usage`. New gRPC: `ResolveCorridor` (payment-service), `UpsertCorridor` / `SetMerchantCorridor` (admin-service), `ListCorridors`. Resolve fails closed: no corridor → NotFound, merchant not enabled (the default) → PermissionDenied, disabled or ambiguous → FailedPrecondition, outside min/max or over the daily limit → OutOfRange. The daily limit is reserved per payment under a row lock (retry-safe); a failed payment's reservation is **not** released, so the limit can be reached early but never exceeded. payment-service calls it right after creating a cross-border payment and before FX, risk and the provider; the corridor's collect provider replaces `providerId`/`paymentMethod` (both now optional when `settlementCurrency` is set), `corridor_id` is stored, `payerCountry` is required (400). Without `ROUTING_SERVICE_ADDR` cross-border is refused (422). Ethiopia-only phone-prefix rules removed from `router.go` (card BINs kept). routing-service has a Dockerfile, compose service and cert entry. **Deviation:** merchant enablement lives in routing-service (one place to check, no extra hop) instead of merchant-service. **Open:** payout destinations per country → 3.6; no admin HTTP endpoints yet (gRPC only); `DetermineRoute` still has fixed domestic provider choices. |
| 3.6 Payouts that actually pay | ✅ Done (mobile money; bank → 3.7) | **Destinations:** merchant-service had a hard-coded `tok_default123` / `BANK_OF_TEST` for every merchant. New `PayoutDestination` table (one per merchant and currency: country, provider, payee MSISDN); set by the merchant owner at `PUT /api/v1/merchants/:id/payout-destinations/:currency` (logged; numbers masked when read back); `GetPayoutDestination` returns NOT_FOUND when there is none. BANK is refused until the bank/PAPSS channel exists, so no raw bank details are stored. **Payouts:** the always-UNKNOWN stub is replaced by a provider-service client (`Payout`, `QueryStatus`). No destination → no payout is created and nothing is reserved. `PAYOUT_ENVIRONMENT` (LIVE/TEST, required) picks real adapters or the mock/sandboxes. A worker queries payouts that are PROCESSING, UNKNOWN or stuck in SUBMITTING (2 min–24 h): SUCCESS completes the ledger reservation, FAILED releases it, anything else waits. **M-Pesa results:** B2C and reversal requests now carry a per-request signed `ResultURL`; provider-service stores Daraja's result (`provider_async_results`, first result wins, forged or cross-reference tokens refused, success without a receipt ignored) and `QueryStatus` answers from it; a queue timeout leaves the outcome unknown. **Also fixed:** `QueryStatus` and `Payout` were missing from the gRPC policy, so the 3.1 status worker would have been denied in production. **Deviation:** settlement payouts pay a merchant's balance, not one payment, so the payment's `PAYOUT` leg is written with netting/settlement in 3.7. **Open:** if the ledger is down when a payout succeeds, the payout is COMPLETED but the reservation stays open and is only logged (needs a retry); payout refunds' results are stored but payment-service does not poll refunds yet; Telebirr/CBE Birr payouts are refused until their APIs are confirmed. |
| 3.9 Ledger entries for cross-border | ✅ Done (FX_POSITION; netting/PAPSS groups with 3.7) | **System accounts per currency:** platform accounts (`PROVIDER_RECEIVABLE`, `PLATFORM_REVENUE`, `DISPUTE_HOLD`, new `FX_POSITION`) now exist once per group, currency and environment (stable IDs, created on first use). Lines can name a group (`account_group`) instead of an ID; the old fixed IDs `1111…`/`3333…`/`4444…` still work and resolve per currency, and existing fixed-ID accounts keep receiving postings in their currency. The hack that **rewrote a system account's currency** to match each entry is gone: a currency mismatch is refused. **New `RecordCrossBorderEntry`** (payment-service only): two entries in one DB transaction, each balanced in its own currency: `PAYMENT` (source: DR provider receivable / CR platform fee / CR FX_POSITION) and `PAYMENT_FX` (target: DR FX_POSITION / CR merchant payable). Merchant credit = locked conversion of the amount after fee, rounded down (`floor(target × (amount − fee) / amount)`); the FX margin stays in FX_POSITION, whose per-currency balances are the platform's open position. Idempotent per payment; a retry with other amounts is refused; a test proves the two sides commit together or not at all. payment-service posts cross-border payments this way (ledger down → COMPLETION_PENDING, retried). **Also fixed:** (1) settlement reserved from an `AVAILABLE` account that nothing ever credited, so every payout (3.6) would have failed; it now reserves from `MERCHANT_PAYABLE` into `SETTLEMENT_RESERVE`, the groups the wallet and dashboard already read; (2) refunds were posted backwards (they **credited** the merchant again); now DR merchant payable / CR provider receivable. **Open:** refunds of cross-border payments are refused (422) until they get their own two-currency posting; provider costs are on the legs but not yet in the ledger (`PROVIDER_COST`, with 3.8); `COLLECTION_FLOAT`, `SETTLEMENT_CLEARING`, `NETTING_POOL`, `PAYOUT_PAYABLE` come with 3.7; a completed payout still lands in a merchant `SETTLED` account rather than reducing a platform cash/float asset (3.7); a legacy receivable whose currency was already rewritten keeps its mixed balance and needs a one-off review. |
| 3.11 KPI dashboard and baseline | ✅ Done (settlement time waits for PAYOUT legs, 3.7) | `kpi_baselines` in routing-service with the corridors (band in minor units, route, settlement minutes, cost in basis points, source, measured on, who set it); admin-only gRPC. payment-service `GetCorridorPayments` (super admins, caller's environment) measures each collected cross-border payment exactly: leg costs summed in the payer currency, settlement-currency costs converted at the locked rate with `big.Rat`; a cost in any other currency or without a rate is "unknown", never guessed; settlement time only once the PAYOUT leg completes. admin-service `/api/v1/admin/kpis/*` joins them (nearest-rank median/p90 per corridor and band) and the admin console shows it with CSV export. Payments on the ETB→KES sandbox corridor: 2.83% all-in. "Non-airline" is not yet distinguishable: the count is all payments settled end to end. |
| 3.13 SDK and docs | ✅ Done (settled/paid-out events → 3.7) | **SDK** (`sdks/node`): `payments.create` takes `payerCountry`, `payerPhone`, `settlementCurrency`, `fxLockId` (`paymentMethod`/`providerId` optional for cross-border) and returns what the API really returns (`id`, `status`, `reason`, `settlementAmount`, `fxRate`); a declined payment (422 FAILED) throws `PaymentFailedError` carrying the payment id and reason; new `fx.quote()` and `payouts.list()`; webhook types. **Payouts API:** new `GET /api/v1/payouts` in settlement-service, authenticated by API key through merchant-service `ValidateApiKey` (settlement-service added to both gRPC policies); the key fixes the merchant and environment; accounts masked; merchant-service down → 503. **Gateway:** nginx (all three configs) now routes `/api/v1/fx/quote`, `/api/v1/wallet/{balance,transactions}`, `/api/v1/balance` (all existed in payment-service but were unreachable) and exactly `= /api/v1/payouts`; the rest of settlement-service stays off the gateway. **Webhooks:** `payment.status.changed` now carries `settlementCurrency`, `settlementAmount`, `fxRate` for cross-border payments (payment-service payload and webhook-service envelope). **Docs:** `docs/openapi.yaml` (cross-border request/response, 422 FAILED vs APIError, FX quote, payouts, webhook body and signature format) and `docs/cross-border-quickstart.md` for merchant developers. **Also fixed:** (1) the SDK's `verifySignature` compared the header to a bare hex digest, but webhook-service sends `v1=<hex>` (two entries during secret rotation), so **every real webhook failed verification**; it now accepts any `v1=` entry, constant-time; examples updated. (2) The outbox payload had no `environment`, so webhook-service treated every event as LIVE and sent **TEST payment events to the merchant's LIVE endpoint**; fixed. **Deviation:** `payment.settled` / `payment.paid_out` are not added: nothing emits them until settlement/netting (3.7) works per payment; the SDK does not advertise events that never fire. **Open:** no dashboard page for payout destinations (API only); the webhook signature does not cover `X-Webhook-Timestamp`, so a captured event can be replayed (needs a versioned `v2` scheme, Phase 4); SDK package name in README (`@payment-gateway/node`) differs from `package.json` (`easypay-node-sdk-uni`). |

**Found while fixing (added to later steps):**
- Checkout payments never saved their `provider_id` or `payment_method`, so refunds failed with "original payment has no provider". **Fixed** in 1.5 (state updates now persist them).
- M-Pesa reversal sends our refund ID, but Daraja needs the original M-Pesa receipt, and its `ResultURL` has no handler. Telebirr refund omits the original trade number. → 3.1
- Telebirr without credentials redirects to a hard-coded Vercel "simulate" page; M-Pesa without credentials returns `PENDING` without sending anything. → 2.1
- `dispute-service` posts to the hard-coded account `2222…`. → 2.5
- Ledger system accounts `1111…` (provider receivable) and `3333…` (platform fee) are single fixed IDs and can't hold several currencies. → 3.9
- Payment-service still derives provider UUIDs from codes (`uuid.NewSHA1("provider."+method)`), mirroring provider-service's `knownCodes` fallback. → 2.1 (**done**: that ID is now the one canonical scheme in all three services)

**Found in Phase 2 (fixed unless marked →):**
- Reconciliation parsers converted amounts through `float64 × 100`, and an MT940 line that did not parse silently reused the previous record's amount. Fixed: exact parsing; a bad line rejects the file; `1,234.50` (thousands separator) is rejected, not guessed.
- EMVCo QR labelled every currency other than USD/EUR as ETB (`230`). Fixed with ISO numeric codes.
- risk-service dialled a hard-coded `localhost:50068`. When the stub answered, it challenged every customer outside 192.168.x and could turn a rules BLOCK into CHALLENGE. Fixed (see 2.5).
- Ledger `RecordJournalEntry` created an account for **any** unknown ID, so a mistyped or forged ID silently posted money to a new account. Fixed: only the four system accounts are created on first use.
- Ledger system accounts also have their currency **overwritten** by the entry's currency (`acc.Currency = entry.Currency`), so a USD entry flips the single ETB receivable to USD. (**done** in 3.9: per-currency system accounts)
- Payment links trusted `X-Merchant-Id` and created a random merchant if it was missing; any caller could deactivate any link. Fixed. Note: payment-link routes are **not mounted** in `cmd/server/main.go`; wiring is one line (`NewPaymentLinkHandler(repo, merchantClient)`).
- Payment-link QR still uses country `ET` and city `Addis Ababa`: the merchant profile has no location. → 3.x merchant onboarding per country
- Settlement `/calculate` still estimates refunds, disputes and fees with fixed percentages from past payouts. → compute from the ledger with the settlement/netting work (3.x)
- fx-service has no Dockerfile and is not in `docker-compose.yml`; nothing calls it yet. (**done** in 3.3/3.4)
- routing-service had no database, was not in compose and nothing called it. (**done** in 3.5)
- merchant-service `GetPayoutDestination` returned a hard-coded test account for every merchant. (**done** in 3.6)
- `POST /api/v1/providers` (create provider) is routed by nginx with no authentication and the handler has none either. → restrict to admin-service (Phase 4 hardening)
- `infra/terraform/modules/ecs/main.tf` hard-codes `JWT_SECRET` for every ECS task, so it is committed and shared by all environments using the module. → move it to Secrets Manager (`secrets` in the task definition) and rotate it (owner's decision)
- Services still fall back to insecure gRPC when certificates are missing (not changed in Phase 2). → Phase 4 hardening
- settlement-service exposes `/api/v1/settlements/trigger` and `/calculate` with no authentication (reachable only inside the network; the gateway routes only `= /api/v1/payouts`). → Phase 4 hardening
- Webhook signature does not include the timestamp (replayable). → Phase 4 hardening

## Rules for this work

1. **Fix before build.** No cross-border feature lands until every Phase 1 item is closed.
2. **No over-engineering.** Extend existing services and tables. No new microservices. One new table is added only where a KPI needs it (`payment_legs`).
3. **No hard-coded values.** Every URL, credential, rate, fee and country rule comes from config (env/vault) or a DB table. In LIVE the service **fails at startup** if a required value is missing. No silent defaults.
4. **Fail closed with money.** Missing config, a failed call or an unknown result → `FAILED` or `UNKNOWN`, **never `SUCCESS`**.
5. **Each step is one small PR** with tests. Steps are numbered in the order they should be done.

---

## How the plan maps to the EAG-03 brief

| EAG-03 requirement (from the brief) | Steps |
|---|---|
| Customer pays **on their own mobile money** in another country | 2.1, 2.2, 3.1, 3.2 |
| Business is **paid in its own currency** | 3.3, 3.4, 3.6 |
| **PAPSS** carries the bank-to-bank leg | 3.7 |
| Uses **ET's network and payment partners** | 3.2, 3.5 (adapters/config per ET partner, filled in during immersion) |
| **Ticket sales out of scope** | 3.5 (corridors are for non-airline merchants only; no ticketing code) |
| **Licensed partner** route | 2.1 (partner = config per country), 3.10 (exports for the licensee) |
| KPI: **first non-airline payments settled end to end in two countries** | 3.4, 3.6, 3.7, 3.9, 4.2 |
| KPI: **settlement time vs current route** | 3.4 (`payment_legs` timestamps), 3.11 |
| KPI: **total cost per payment vs current route** | 3.4 (`cost` per leg), 3.8, 3.11 |
| KPI: **costed licensing path, country by country** | Not code: business workstream (plan doc §7). Step 3.11 stores the baseline and country table it needs |
| Netting with ET local balances (our differentiator) | 3.7 |

---

## Phase 1 — Make it safe (≈ 1–2 weeks, do now)

### 1.1 Verify every provider callback (C1)
**Files:** `services/payment-service/internal/handler/http/payment.go` (`HandleTelebirrCallback`, `HandleCbebirrCallback`, `HandleMpesaCallback`), `services/payment-service/internal/service/orchestrator.go` (`ResolvePaymentStatus`).
- Verify the signature on each callback with the code that already exists (`TelebirrAdapter.VerifySignature`, `VerifyCbeSignature`). For M-Pesa, which doesn't sign callbacks, accept the callback only as a trigger and confirm with the status query (1.6).
- Change `ResolvePaymentStatus` to take `amount` and `currency` from the callback and **reject on mismatch** with the stored payment.
- Before crediting the ledger, confirm the result with the provider's status query (1.6).
- Make it idempotent on `providerTransactionID`, so the same callback twice doesn't apply twice.
- **Tests:** forged signature → 401 and no state change; wrong amount → rejected; replay → no double credit.

### 1.2 Remove `/callbacks/simulate` from production (C2)
**File:** `services/payment-service/internal/infrastructure/router/router.go:64`.
- Register the route only when `ENVIRONMENT != production`, and the handler accepts only payments whose `Environment == TEST`.
- **Test:** route returns 404 when `ENVIRONMENT=production`.

### 1.3 Card adapter must not fake success (C3)
**File:** `services/provider-service/internal/integration/card_acquiring.go`.
- In LIVE return `FAILED` with `ErrProviderNotIntegrated`. Keep the mock behaviour only for TEST (already handled by `MockProviderAdapter`).
- Disable the `card`/`stripe`/`cybersource`/`ethswitch` codes in LIVE until a real acquirer exists.

### 1.4 Refunds must never report fake success (C4)
**Files:** `cbebirr.go:141-143`, `awashpay.go:41`, `telebirr.go:456,515`, `mpesa.go:338-345,385`.
- Missing credentials → error (and startup failure in LIVE, see 2.1).
- Token or HTTP failure → `UNKNOWN`. The existing refund recovery path in `orchestrator.go` (`handleRefundUnknown`) then resolves it.
- Request accepted → `PENDING`. Final state comes from the callback or status query.
- CBE Birr: implement the refund call or return `ErrNotSupported`, and mark `SupportsRefund=false` in provider capabilities.
- AwashPay: in LIVE return `ErrProviderNotIntegrated` for both payment and refund (it is a stub).

### 1.5 Payer phone is a required field, not a context value or default (H1)
**Files:** `packages/protobuf/src/provider.proto` (`InitiatePaymentRequest`), `services/payment-service/internal/service/orchestrator.go`, `services/provider-service/internal/integration/mpesa.go:205`.
- **Bug found:** the checkout collects `phoneNumber` (`payment.go:379`), but `InitiatePaymentRequest` has no phone field. M-Pesa therefore **always** falls back to `MPESA_TEST_PHONE` or `251700000000`.
- Add `payer_msisdn` and `payer_country` to the proto and pass them through. Remove `extractPhoneNumber`'s fallbacks: if the phone is missing, return `FAILED`.
- Store `payer_msisdn` (masked in logs) on the payment.

### 1.6 Add status query to the adapter interface
**File:** `services/provider-service/internal/domain/provider.go`.
- Add `QueryStatus(ctx, ref) (Status, error)` to `ProviderAdapter`. Implement it for telebirr, M-Pesa and CBE Birr; return `ErrNotSupported` for stubs.
- Use it in the existing `ledger_recovery` / pending-payment worker to resolve `PENDING` and `UNKNOWN` payments instead of waiting forever.

### 1.7 No silent fee fallback (H2)
**File:** `orchestrator.go:244` and `:315`.
- If pricing fails, the payment stays `UNKNOWN` (ledger not posted) and the recovery worker retries. Delete the hard-coded `2.9% + 30`.
- Store the fee calculated at payment creation on the payment (`fee_amount`). Async resolution uses the stored fee and does not recalculate.

### 1.8 Compliance worker uses its own identity (H3)
**File:** `services/compliance-worker/src/app.ts:24`.
- Issue a `compliance-worker` cert in `infra/certs` and add it to the gRPC policy (`packages/go-grpc-auth/policy.go` / `ts-grpc-auth`), allowing only `ListMerchants` and `SuspendMerchant`.
- Remove the insecure-credentials fallback: no certs → exit.
- Change the cron from every minute to nightly (configurable).

### 1.9 Gateway routing for callbacks (M1)
**Files:** `infra/nginx/nginx.conf`, `nginx.monolith.conf`.
- Add an explicit `location /api/v1/payments/callbacks/` in both configs (optionally restricted to provider IP ranges from config).
- Monolith: block `/api/v1/payments/callbacks/simulate` at nginx too (defence in depth).

**Phase 1 done when:** all tests pass, `scripts/test-happy-path.sh` passes, a forged callback can't credit a merchant, and no adapter returns `SUCCESS` without a confirmed provider result.

---

## Phase 2 — Clean up hard-coded values (≈ 1 week)

### 2.1 Provider config from env/vault, per environment and per country
**File:** `services/provider-service/internal/service/provider.go`.
- Delete the placeholders (`https://api.telebirr.example`, `"app-id"`, `"client-id"`, `"secret"`, …) and the duplicated `switch` in `InitiatePayment`/`InitiateRefund`.
- Build adapters **once at startup** into a registry `map[providerCode]ProviderAdapter`, from config such as `PROVIDER_<CODE>_<COUNTRY>_BASE_URL`, `…_KEY` and so on, with secrets via `vault-service`.
- LIVE: a provider that is enabled but missing config → **startup fails** with a clear message.
- Remove the hard-coded fallback list of known codes and deterministic UUIDs in `GetProvider` (`knownCodes`). Providers come from the `providers` table only (seeded by migration).
- Each provider row gets `country` (ISO-3166 alpha-2) and capabilities (`COLLECT`, `PAYOUT`, `REFUND`) with currencies. This is the "ET partner per country" list for the corridor work.

### 2.2 Phone numbers per country
**File:** `mpesa.go` (`NormalizeEthiopianPhone`).
- Replace it with `NormalizeMSISDN(phone, country)`, a small table of country calling codes and number lengths for ET's pilot countries in a shared package. No external library needed.

### 2.3 Currency table with minor units
**New:** shared `packages/go-money` (single file): `ISO code → minor-unit exponent` (ETB 2, KES 2, USD 2, XOF 0, UGX 0, RWF 0, GHS 2, NGN 2, …).
- **Bug found:** `cbebirr.go` formats amounts with `/100.0` as a float. Wrong for 0-decimal currencies and risky with floats. Use integer formatting from the exponent in every adapter.

### 2.4 FX rates out of code
**File:** `services/fx-service/internal/engine/fx_engine.go`.
- Remove `seedBaseRates()`. Rates live in a Postgres table `fx_rates(pair, rate, source, updated_at)`, set by an admin endpoint (manual entry is enough for the pilot) or a configured feed.
- Spread comes from config or corridor pricing (3.8), not the hard-coded `0.018`.
- A stale rate (older than `FX_MAX_RATE_AGE`) → quote refused.

### 2.5 Small cleanups
- `services/risk-ml-worker` is empty: remove it from compose/README, or mark it "planned".
- `payment-service` `resolvePublicQREnvironment` and similar: read `ENVIRONMENT` once in config, not in scattered `os.Getenv` calls.
- `.env.example`: list every new variable from 2.1–2.4.

---

## Phase 3 — Add what EAG-03 needs (≈ 4–6 weeks, mostly before/within immersion)

Kept to the minimum: extend the existing payment, ledger, FX, settlement, routing, reconciliation, pricing and dashboard services. **No new microservice.**

### 3.1 Adapter interface v2 (collect + payout)
**Files:** `provider-service/internal/domain/provider.go`, `packages/protobuf/src/provider.proto`.
```go
type ProviderAdapter interface {
    Collect(ctx, CollectRequest) (Result, error)     // payer_msisdn, country, amount, currency, ref
    Payout(ctx, PayoutRequest) (Result, error)       // payee_msisdn or bank account, country, amount, currency, ref
    Refund(ctx, RefundRequest) (Result, error)
    QueryStatus(ctx, ref string) (Result, error)
    VerifyCallback(headers, body []byte) (CallbackEvent, error)
}
```
- `Result` carries `Status`, `ExternalRef` and `Fee` (provider cost, used by the cost KPI).
- Rename the existing adapters' methods (`InitiatePayment` → `Collect`, and so on). Add `Payout` for M-Pesa (B2C) and telebirr where the API supports it.
- New gRPC RPCs: `Payout` and `QueryStatus`.

### 3.2 Adapters for ET's partners in the 2 pilot countries
- Which partners is decided in immersion week 1. Each new adapter implements the same 5 methods and is added to the registry by config only.
- Until then, a **sandbox adapter** for a foreign mobile-money scheme (configurable behaviour, clearly named `sandbox_*`) lets the full flow be demonstrated and tested.

### 3.3 FX wired into payments, safely
**Files:** `fx-service` (engine + handler), `payment-service`.
- Persist locks in `fx_locks(lock_id, pair, rate, amount, converted, expires_at, used_at)`, which replaces the in-memory map (H4).
- Use integer math: store the rate as a scaled integer (`rate_e8`) or use `math/big.Rat`. Round once, per the target currency's exponent (2.3).
- Mark a lock as used atomically (`used_at`), so one quote can't fund two payments.
- payment-service calls `LockExchangeRate` when a cross-border payment is created and stores `fx_lock_id`.

### 3.4 Cross-border fields on the existing payment + one `payment_legs` table
**Files:** `services/payment-service/internal/domain/payment.go` and its migration.
- Add to `Payment` (nullable, so domestic payments are unchanged): `payer_country`, `payer_msisdn`, `settlement_currency`, `settlement_amount`, `fx_lock_id`, `fee_amount`, `is_cross_border`.
- New table `payment_legs`: `payment_id`, `leg` (`COLLECTION` | `FX` | `SETTLEMENT` | `PAYOUT`), `status`, `provider_code`, `external_ref`, `amount`, `currency`, `cost_amount`, `cost_currency`, `started_at`, `completed_at`.
  - Gives **settlement time** (payout `completed_at` − collection `started_at`) and **total cost** (sum of `cost_amount`) for every payment.
- Orchestrator flow for a cross-border payment:
  `COLLECTION (existing flow)` → `FX (consume lock)` → `SETTLEMENT (net or PAPSS, 3.7)` → `PAYOUT (3.6)`.
  Payment `SUCCEEDED` still means collected. A new `settlement_status` (`PENDING` | `SETTLED` | `PAID_OUT` | `FAILED`) tracks the rest.
- New API: `POST /api/v1/payments` accepts `payerCountry`, `payerPhone` and `settlementCurrency`, plus `GET /api/v1/fx/quote` for the upfront price.

### 3.5 Corridors (routing + merchant enablement)
**Files:** `routing-service`, `merchant-service` (Prisma).
- Table `corridors(src_country, dst_country, src_currency, dst_currency, collect_provider, payout_provider, enabled, min_amount, max_amount, daily_limit)`. Config, not code.
- Routing picks the provider by corridor instead of BIN or phone prefix. Remove the Ethiopia-only prefix rules from `router.go` (keep card BIN logic for cards).
- `merchant-service`: `MerchantCorridor(merchant_id, corridor_id, enabled)` and payout destinations per country (`mobile money` | `bank`, with account details tokenised in the vault).
- Corridors are only for non-airline merchants: ticketing stays out of scope.

### 3.6 Payouts that actually pay
**Files:** `services/settlement-service/internal/infrastructure/provider/bank_transfer.go`, `services/settlement-service/internal/service/settlement.go`.
- Replace the stub with a `PayoutProvider` that calls provider-service `Payout` (mobile money) for the destination country, chosen by the merchant's payout destination.
- Bank payouts go through the PAPSS/bank channel (3.7).
- Payout result is written to the `PAYOUT` leg. `UNKNOWN` → resolved by `QueryStatus` (the existing `StateUnknown` path).

### 3.7 Settlement: netting first, PAPSS for the rest
**File:** `settlement-service`. A daily job (and a manual admin trigger), not a new service.
1. For each currency pair in each corridor, sum what was collected in A for merchants in B and the reverse.
2. **Netting pool:** a ledger account per country/currency holding local liquidity (ET's balance, if agreed with ET treasury, or a pre-funded partner float). Payouts are funded from the pool, and only the **net residual** moves between countries.
3. **PAPSS leg via the partner bank:** generate an ISO 20022 **pacs.008** instruction for the residual. Ingest **pacs.002** (status) and **camt.053** (statement). For the pilot this is file exchange with the bank (SFTP or upload); the bank's API can come later.
4. Every instruction writes the `SETTLEMENT` leg (time and cost) and ledger entries (3.9).
- Netting is optional per corridor (`corridors.netting_enabled`). Without it, every payment settles through PAPSS.

### 3.8 Pricing per corridor + cost capture
**File:** `pricing-service`.
- Corridor fee config: percentage, fixed fee and FX spread. Quote = fee + spread, shown before payment (3.4 quote endpoint).
- Cost capture: provider `Result.Fee`, the PAPSS/bank fee from config or statement, and the FX cost from the lock. All written to `payment_legs.cost_*`.

### 3.9 Ledger entries for cross-border
**File:** `ledger-service` (no schema change: accounts are already keyed by group and currency).
- New account groups: `COLLECTION_FLOAT`, `FX_POSITION`, `SETTLEMENT_CLEARING` (in transit), `NETTING_POOL`, `PROVIDER_COST`, `PAYOUT_PAYABLE`.
- New RPC `RecordCrossBorderEntry`: posts **two balanced single-currency entries in one DB transaction** (source-currency side and target-currency side, through `FX_POSITION`), linked by `payment_id`. Same idempotency (unique reference) as today.
- Ledger rule kept: each entry balances in its own currency.

### 3.10 Compliance minimum for a licensed partner
**Files:** `compliance-worker`, `risk-service`.
- **Sanctions:** import UN, OFAC and EU lists (CSV/XML, nightly, from URLs in config) into a table. Screen merchants at onboarding and nightly, and payer names when the scheme returns them. Use normalised name matching (lowercase, strip punctuation, token match) and send hits to a review queue, not auto-suspend. Delete the keyword list.
- **Limits:** per corridor (3.5) and per payer MSISDN per day, configured per country.
- **Monitoring:** reuse `risk-service` rules (velocity, amount spikes per corridor).
- **Export:** daily CSV/JSON of corridor transactions in the format the licensed partner needs for its regulatory reporting.

### 3.11 KPI dashboard and baseline
**Files:** `dashboard-service`, `reporting-service`.
- Table `kpi_baselines(corridor_id, amount_band, route_name, settlement_time_minutes, total_cost_pct, source, measured_at)`, filled with the "current route" measured in immersion week 2.
- Endpoints and pages: per corridor, median and p90 **settlement time** and **all-in cost %** from `payment_legs`, side by side with the baseline. Count of **non-airline payments settled end to end**.
- Export as CSV for the weekly pilot reports.

### 3.12 Reconciliation per leg
**File:** `reconciliation-service`.
- Add parsers for the pilot partners' statements and for **camt.053** (the existing MT940 sample shows the pattern).
- Match each external record to a `payment_legs.external_ref`. A cross-border payment is reconciled only when all its legs match. Breaks show in the existing exceptions list.

### 3.13 SDK and docs
**Files:** `sdks/node`, `docs/openapi.yaml`.
- `payments.create({ payerCountry, payerPhone, settlementCurrency, … })`, `fx.quote()`, `payouts.list()`, plus the new webhook events (`payment.settled`, `payment.paid_out`).
- OpenAPI updated. One "cross-border quickstart" doc.

---

## Phase 4 — Prove it (≈ 1 week)

### 4.1 Tests
- Unit: FX math per currency exponent, netting calculation, ledger two-entry posting, callback verification, MSISDN normalisation.
- Integration: full cross-border flow with sandbox adapters: collect → FX → net or PAPSS file → payout → reconcile.
- Extend `scripts/test-happy-path.sh` and `docs/failure-matrix.md` with the cross-border failure cases: payout fails, FX lock expired, PAPSS rejected (pacs.002), duplicate callback.

### 4.2 Demo for the KAMA application (before 7 Jan 2027)
A screen recording of one ETB → KES (or other pilot pair) payment going through every leg on sandbox adapters. The dashboard shows settlement time and cost against a sample baseline. Label the sandbox adapters as sandbox.

---

## Order and effort (one to two developers)

| # | Phase | Effort | Must be done by |
|---|---|---|---|
| 1 | Phase 1: safety (1.1–1.9) | 1–2 weeks | Before the demo, and before any real money |
| 2 | Phase 2: cleanup (2.1–2.5) | ~1 week | Before the demo |
| 3 | Phase 3a: 3.1, 3.3, 3.4, 3.9, 3.13 (core flow) | 2 weeks | Demo (≈ 4 Jan 2027) |
| 4 | Phase 3b: 3.5, 3.6, 3.7, 3.8, 3.11 | 2–3 weeks | End of immersion (Jan 2027) |
| 5 | Phase 3c: 3.2 (real partner adapters), 3.10, 3.12 | During pilot readiness | Pilot go-live (Mar 2027) |
| 6 | Phase 4: tests + demo | Ongoing; demo by 4 Jan | |

**If time before 7 Jan is short:** Phase 1 + 2.1 + 2.4 + 3.3 + 3.4 + 3.9 with sandbox adapters is enough for a credible demo. Everything else is legitimately work for the immersion and the pilot.

## What code cannot cover (business workstream, in parallel)
- Licensed partner per pilot country and the **costed licensing path** for all 18 countries.
- A PAPSS member bank willing to take the file instructions.
- ET treasury agreement on netting with local balances.
- Baseline measurement of the current route (immersion week 2).
- The first non-airline merchants (ET Cargo and Holidays partners, etc.).

These are in [EAG-03-payment-network-plan.md](EAG-03-payment-network-plan.md) §6–7 and §12.

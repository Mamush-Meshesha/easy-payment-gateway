# EAG-03 · Plan: A Cross-Border Payment Platform for All of Africa

> Input: [EAG-03-code-audit.md](EAG-03-code-audit.md) (11 Dec 2026, platform at ≈ 55% for the pilot).
> Goal: take the software to **≥ 95% cross-border readiness** across Africa, measured with the scorecard in §2.
> Owner of the plan: the engineering team. Business dependencies are listed separately in §15. Code cannot remove them.

---

## Progress checklist (step by step)

Work goes strictly in this order. A step is ticked only when its code is in place **and** its acceptance test passes. Details of each step are in the section named in brackets.

**Phase A: Harden (§5)**
- [x] A1 `GET /payments/:id` needs the API key and only returns the key's own payments
- [x] A2 Secrets out of git: Terraform reads JWT from Secrets Manager (done). **Owner still to do:** untrack `.env.docker`, rotate its secrets, purge history
- [x] A3 gRPC refuses to run without TLS unless explicitly allowed in development
- [x] A4 Settlement endpoints need a service identity; public `/api/v1/settlements` removed
- [x] A5 A risk rule that errors fails closed (BLOCK, because payment-service lets REVIEW through), recorded with the error. **Open:** REVIEW has no hold queue; payment-service treats it as ALLOW
- [x] A6 Webhook signature covers the timestamp (`X-Webhook-Signature: t=…,v1=…`); SDK and docs verify with a 5-minute tolerance
- [x] A7 Payout reserve with no definite ledger answer → `RESERVE_UNKNOWN`; worker retries the idempotent reserve (continue or FAILED with nothing held)
- [x] A8 Pricing: integer basis points + fixed fee per currency, merchant/method/volume-tier price list, real rolling volume, no default (no price → refused, payment waits). **Owner:** set real prices per currency
- [x] A9 Settlement calculation and statements read the ledger (new `GetMerchantStatement`: opening → closing to the minor unit); VAT from `tax_rates` by merchant country. **Owner:** confirm VAT rates and whether fees are VAT-inclusive
- [x] A10 CI runs every test suite and blocks merges; deploys fx/routing — `.github/workflows/ci.yml` (Go vet/test per module with Postgres, Node build+jest per service, SDK, frontend lint/build), called first by `ecs-deploy.yml`; pricing/fx/routing added to ECS, ECR, SGs and the deploy lists; per-service mTLS certs provisioned in Secrets Manager (A3 needed them). Owner: require the CI checks in branch protection; move Terraform state to the S3 backend (it now holds private keys); set `PAYOUT_ENVIRONMENT` for staging settlement. (A11 made these green.)
- [x] A11 `go-apierrors` builds alone; dashboard tests fixed; working tree committed (commit = owner) — go-apierrors go.sum added; all 6 Node services green (admin 26, auth 28, dashboard 24, merchant 63, notification 4, reporting 3) and type-clean. Tests get a `tests/setup-env.ts` (plaintext gRPC in tests only); stale tests rewritten to the current APIs (dashboard BFF → mocked downstream + token-tenant checks, reporting path `/api/v1/reporting`, notification `createNotification`). Owner: commit the working tree.
- [x] A12 Admin price list: admin console screen + API to manage prices (currency, merchant, method, volume tier), audited; no SQL needed — `/admin/pricing` screen; `/api/v1/admin/prices` (SUPER_ADMIN); pricing-service admin gRPC limited to admin-service; every change made there is written with its admin, reason, before and after to `price_changes` in the same transaction (rows loaded by seed SQL are not recorded). Method matching ignores case.

**Phase B: Africa foundation (§6)**
- [x] B1 `countries` registry (54 rows) with admin API and audit log — routing-service table seeded from `services/routing-service/internal/engine/countries.json`; `/admin/countries` screen and API; every change kept in `country_changes`. Status is checked when a corridor is enabled and on every cross-border payment: LIVE needs both countries LIVE, TEST needs neither DISABLED. Start: 8 TEST_ONLY, 46 DISABLED. Legal and PAPSS facts start UNKNOWN; FX regime, licence route, licensee and data residency must be reviewed before LIVE (owner). Columns left to the step that uses them: `kyc_tiers` (H), `papss_member_banks` (F2), `business_days` and `holidays` (F4).
- [x] B2 8 missing currencies in go-money + registry consistency test — CVE, MRU, STN, SZL, LSL, MUR, SCR, ZWG; tests fail if a seeded country uses an unknown currency or the frontend table (`format.ts`) differs from go-money
- [x] B3 Phone rules for 54 countries from data — `packages/go-msisdn`: `rules.json` (calling code, trunk prefix, mobile pattern, operator prefix → wallet scheme) built from libphonenumber by `update_rules.py`; golden samples for every country; provider-service uses it for collections and payouts. The rules are a reviewed file and not a `countries` column: no extra call per payment, and no runtime edit can misdirect a payout. `Wallet()` gives the wallet to preselect; the checkout uses it in J1. Owner: review the operator → wallet list before a country goes LIVE.
- [x] B4 Scheme catalog (`schemes`, rails, capabilities, certification) — routing-service table seeded from `services/routing-service/internal/engine/schemes.json`: 156 schemes (102 wallets and a bank transfer per country), 165 rows because a scheme used in two currencies has one row for each. Rails are an ordered list on the scheme, each with its own capabilities (telebirr and CBE Birr cannot pay out yet). Admin API `GET/PUT /admin/schemes` with versions and `scheme_changes` audit log; screen in J4. A LIVE cross-border payment needs a certified rail at both ends; certificates cannot be set by an admin, only by the conformance kit (C2). Per-payment limits, cut-off and TEST rails are stored now; C3 and C4 start using them. Owner: review the wallet list.
- [x] B5 Merchant KYB per country, KYC tier gate on corridors, bank payout destinations — KYB rules for 54 countries in `services/merchant-service/src/config/kyc-requirements.json` (own rules for ET, KE, RW; defaults elsewhere); legal form is `businessType`; approval sets the merchant's country. Tiers 1 to 3 are set by the admin at approval and can be changed later; a corridor has `min_kyc_tier`, checked on every LIVE payment and not at enablement, so a lowered tier takes effect at once and unverified merchants can still test. Bank destinations (account or IBAN with check digits, bank code, holder) are stored encrypted; settlement still refuses them until a bank rail exists (C3), and name verification comes with `NameCheck` (C1). Owner: review the documents and tax ID formats per country.

**Phase C: Rails (§7)**
- [x] C1 Adapter contract v2.1 (`VerifyCallback`, `NameCheck`, `Capabilities`, `Balance`) — every callback enters at `/payments/callbacks/:provider` and is verified and read by the provider's own adapter in provider-service; payment-service keeps the amount and currency check and now also refuses a callback from a provider that did not take the payment. `Capabilities` is enforced (a currency the rail does not serve is refused before anything is sent) and shown on the Providers page. Payouts carry the account holder's name; a rail that can check it refuses a mismatch before sending. `NameCheck` and `Balance` are optional interfaces, so far only the sandbox rails have them (no real partner offers them yet); the liquidity service reads `Balance` in F1. A provider must stay in `PROVIDERS_ENABLED` while its payments are pending.
- [x] C2 Conformance kit, certification stored per scheme — the kit (`services/provider-service/internal/conformance`, README there) runs the production adapters against partner answers kept as one data file per scheme, in CI and from `POST /admin/schemes/:code/:currency/certify`, which stores the result on the scheme with an audit entry. **Nothing is certified yet, on purpose:** today's cases for telebirr, CBE Birr and M-Pesa are written from documentation, and only answers captured from the partner's sandbox certify a rail for LIVE. Owner: get sandbox access from the three partners, capture the cases and fill the missing ones (duplicates, insufficient funds, refunds after the window, telebirr refunds). Also fixed here: server errors reported as FAILED (telebirr, CBE Birr), a refused telebirr pre-order left pending, unknown callback statuses failing a payment.
- [x] C3a Sandbox rails for every catalog scheme, bank payouts in TEST — the built-in `sandbox_hub` provider plays all catalog schemes through one integration, as an aggregator would; the last digit of the phone or account number chooses the outcome (list in `.env.example`). Outcomes are stored in the database. The catalog's data moved to `packages/go-schemes` (shared by routing and provider). Payment and payout requests carry a `scheme`; without a provider, TEST goes to the hub and LIVE is refused. Bank destinations are paid in TEST only until a bank rail exists (F2, F3); before that, encrypt the account number on the payout row (H8), it is in clear there like phone numbers.
- [ ] C3b First aggregator adapter — waits for the owner to choose the aggregator and provide sandbox access. It needs: an adapter that maps `scheme` to the aggregator's operator codes, and a conformance case file per scheme.
- [x] C4 Rail selection with failover — routing-service `ResolveRails` returns a scheme's rails in the order to try them: switched on, able to do the operation, within the scheme's limits, and certified for LIVE; in TEST a scheme without a rail goes to the sandbox hub. Each call's result and time is reported back (`RecordRailResult`), and a rail that is failing or slow is **tried last, never dropped** (`RAIL_HEALTH_*` settings). payment-service and settlement-service move to the next rail only after a definite refusal in the first answer; no answer, PENDING and UNKNOWN are never retried, and neither is a payout refused because the account belongs to someone else. The rail is stored before it is called, so callbacks and status queries go to the right provider. LIVE bank payouts now work as soon as a bank rail is certified. **Two limits:** a LIVE domestic payment or mobile money payout whose method has no certified rail still goes to the provider it names, as before (`PROVIDERS_ENABLED` decides), because nothing is certified yet; and health counts first answers only, not payments that fail later. Also fixed here: checkout sent the payment to the provider it was created with even when the payer chose another method, and a payout interrupted after its funds were reserved was never picked up again

**Phase D: Lifecycle (§8)**
- [x] D1 Quote API bound to FX lock, fee and limits — `POST /api/v1/quotes` runs the payment's own checks (method, corridor, limits, rails, price, rate) on a draft and returns the fee, the rate and exactly what the merchant is credited. `POST /payments` with `quoteId` must have the same terms, one quote funds one payment, and a retry returns the original payment. A quote holds as long as its rate (`FX_LOCK_TTL`), a domestic one `QUOTE_TTL`. It does **not** hold a part of the corridor's daily limit (anybody could use the limit up with quotes), so the payment checks that again. **Every payment now has its fee fixed before the payer is charged**, with or without a quote: no price, or pricing down, refuses the payment (this closes the COMPLETION_PENDING problem found in C3), and a later price change no longer alters a payment on its way. The fee rounding is one shared function (`go-money AfterFee`) for quote and ledger. SDK `quotes.create`, API docs, quickstart and demo use it
- [x] D2 Four legs written by their owners; payouts created from settled legs
- [x] D3 Failure handling: payout retry, return to payer
- [x] D4 Cross-border refunds and disputes
- [x] D5 New leg webhook events

**Phase E: FX (§9)** · [x] E1 rate ingestor · [x] E2 corridor spreads · [x] E3 pivot cross rates · [x] E4 position limits · [x] E5 controlled-FX gating

**Phase F: Settlement (§10)** · [x] F1 liquidity-service + netting · [x] F2 PAPSS ISO 20022 channel · [x] F3 bank fallback · [ ] F4 cut-offs/calendars · [ ] F5 1,000-payment sandbox corridor run

**Phase G: Pricing and cost (§11)** · [ ] corridor prices · [ ] cost model · [ ] actual cost per leg · [ ] revenue share · [ ] tax

**Phase H: Compliance (§12)** · [ ] H1 lists · [ ] H2 screening · [ ] H3 travel rule · [ ] H4 monitoring · [ ] H5 cases · [ ] H6 reports · [ ] H7 KYC tiers · [ ] H8 data protection

**Phase I: Reconciliation (§13)** · [ ] I1 multi-leg · [ ] I2 parsers · [ ] I3 breaks · [ ] I4 daily close · [ ] I5 KPI proof

**Phases J–L (§14)** · [ ] J1–J6 experience · [ ] K1–K6 operations · [ ] L quality gates

---

## 1. What "all of Africa, cross-border" means

A payer in **any African country** pays with a local method: mobile money, bank transfer or card. The merchant, in **any African country**, receives **its own currency** in mobile money or a bank account. The price (fee + FX) is shown and locked **before** the payer pays. Every movement is recorded in the ledger, reconciled against each partner, screened for compliance, and visible to the merchant.

This breaks down into five properties that every corridor must have:

| # | Property | Means |
|---|---|---|
| 1 | **Reach** | Any of the 54 countries can be switched on by **data**, not code: country, currency, phone rules, schemes, limits, KYC tiers, calendar |
| 2 | **Rails** | Collection and payout through direct schemes (telebirr, M-Pesa…) **or** aggregators that cover many countries, behind one adapter contract |
| 3 | **Settlement** | Value moves between countries by **netting first**, then **PAPSS**, then a correspondent bank as last resort |
| 4 | **Control** | Price and FX quoted and locked; sanctions, PEP, monitoring and travel-rule data on every payment; limits per country and tier |
| 5 | **Proof** | Four legs per payment with timestamps and costs; reconciliation to zero breaks; KPIs against a baseline |

**Out of scope:** airline ticket sales (excluded by the brief), card acquiring (separate certification; kept as "not integrated").

---

## 2. Target: the scorecard to 95%

Same capabilities and weights as the audit (§6), with the target for each and the phase that gets it there.

| Capability | Weight | Today | Target | Phases |
|---|---|---|---|---|
| Money core: ledger, orchestration, idempotency, recovery | 15 | 90% | 100% | A, D |
| Collection rails (Africa-wide) | 15 | 30% | 90% | B, C |
| FX | 8 | 65% | 100% | E |
| Cross-border model and corridors | 10 | 70% | 100% | D |
| Settlement, payout, netting, PAPSS | 15 | 20% | 95% | F |
| Pricing and cost | 7 | 35% | 100% | G |
| Compliance / AML | 8 | 5% | 95% | H |
| Reconciliation | 5 | 50% | 100% | I |
| Security | 8 | 60% | 100% | A, L |
| KPI and observability | 4 | 60% | 100% | D, K |
| Merchant API, SDK, dashboard, webhooks | 3 | 85% | 100% | J |
| Tests and CI | 2 | 45% | 100% | L |
| **Weighted total** | **100** | **≈ 55%** | **≈ 97%** | |

**Why rails stop at 90% and PAPSS at 95%:** the software can be complete, tested against sandboxes and certified, but a rail is only *live* once a partner signs and issues production credentials (§15). The scorecard counts a rail as done when its adapter passes the conformance kit (§6.2) against the partner's sandbox.

**Definition of done for 95%** (all must be true):
1. Any country goes live by inserting rows (country, currency, schemes, corridor). No code change, no deploy.
2. A cross-border payment runs all four legs automatically: collect → FX → settle → payout. Every leg is recorded, timed, costed and reconciled.
3. Netting and PAPSS settlement run end to end against the partner bank's sandbox. Settlement messages are ISO 20022 (pacs.008/pacs.002/camt.053/camt.054).
4. Every payment is screened (payer and payee), monitored, and carries travel-rule data. The licensee can export reports.
5. All audit findings S1–S7, P1–P5, X1–X7, C1–C4 and E1–E5 are closed.
6. CI blocks a merge on failing tests. The end-to-end corridor suite passes on every push.

---

## 3. Principles (apply to every step)

1. **Fail closed with money.** Unknown, timeout or missing config means UNKNOWN or FAILED, never SUCCESS. A UNKNOWN is resolved by a status query or reconciliation, never by a guess.
2. **Integer money.** Minor units and `math/big` only. No `float64` anywhere money is calculated (the pricing and settlement code needs fixing).
3. **Data, not code.** Countries, currencies, schemes, limits, fees, calendars and corridors live in tables with an audit trail. No country or currency is ever named in an `if`.
4. **One payment, four legs.** COLLECTION, FX, SETTLEMENT and PAYOUT. Each has a state, external reference, cost, and timestamps. One leg failing never silently completes or abandons another.
5. **Every state change writes a ledger entry and an outbox event in the same transaction.**
6. **Partner-agnostic.** Every rail, FX source, screening list and settlement channel sits behind an interface with a sandbox implementation and a conformance test.
7. **Nothing reaches LIVE without passing the same tests in TEST.**

---

## 4. Target architecture

### 4.1 Services (existing ones extended, three new)

| Service | Role in the target | Change |
|---|---|---|
| `payment-service` | Owns the cross-border payment and its 4 legs; quote API; lifecycle state machine | Extend |
| `provider-service` | All collection/payout rails (direct + aggregators) behind adapter v2 | Extend |
| `routing-service` | Country registry, scheme catalog, corridors, rail selection and failover | Extend |
| `fx-service` | Rate feeds, quotes, locks, spreads per corridor, FX position | Extend |
| `pricing-service` | Corridor pricing, quote-time fee lock, cost model per partner | Rewrite engine |
| `settlement-service` | Payouts per leg, settlement batches, cut-offs, bank channel | Extend |
| **`liquidity-service`** (new, Go) | Pools per country/currency, prefunding, netting cycles, PAPSS/bank instructions | New |
| **`compliance-service`** (new, Go) | Screening (sanctions/PEP), monitoring rules, cases, travel-rule data, licensee reports. Replaces `compliance-worker` | New |
| **`rates-ingestor`** (new, Go, small) | Pulls rates from configured sources into fx-service | New |
| `ledger-service` | Chart of accounts per country/currency; pools; clearing; cost accounts | Extend |
| `reconciliation-service` | Multi-leg matching; parsers for MNO/aggregator/bank/PAPSS statements; break workflow | Extend |
| `merchant-service` | Country KYB rules, KYC tiers, corridor enablement, payout destinations (mobile + bank) | Extend |
| `risk-service` | Corridor/country velocity and limits; fail-closed rules | Extend |
| `webhook-service`, `notification-service` | New leg events; replay-safe signatures | Extend |
| `dashboard-service`, `reporting-service`, `admin-service` | Multi-currency balances, corridor KPIs, ops consoles | Extend |
| `risk-ml-worker` | Remove from compose and docs until there is a model | Remove |

### 4.2 Lifecycle of one cross-border payment

```
QUOTED ──(payer confirms)──▶ COLLECTION_PENDING ──▶ COLLECTED ──▶ FX_BOOKED
   │                               │ fail/expire                      │
   ▼                               ▼                                  ▼
 EXPIRED                        FAILED                    SETTLEMENT_PENDING
                                                       (route: NETTED | PAPSS | BANK)
                                                                      │
                                                                      ▼
                                                                  SETTLED
                                                                      │
                                                                      ▼
                                       PAYOUT_PENDING ──▶ PAID_OUT ──▶ RECONCILED
                                            │ payout failed (final)
                                            ▼
                                   PAYOUT_RETRY ──(n attempts / new destination)──▶ PAID_OUT
                                            │ exhausted
                                            ▼
                               RETURN_PENDING ──▶ RETURNED (refunded to payer, FX unwound per policy)
```

Rules:
- A transition happens only from the state the code expects (optimistic lock on `version`). Each transition writes a `payment_state_history` row, a leg update, a ledger entry and an outbox event, in one DB transaction.
- `COLLECTED` is final for the payer's money: from here the platform owes either the merchant (payout) or the payer (return). Both are tracked as ledger liabilities, never just a status.
- Timeouts per state come from the corridor (`collect_timeout`, `payout_timeout`, `return_after`), not constants.

### 4.3 Ledger chart of accounts (per country × currency × environment)

| Account group | Type | Purpose |
|---|---|---|
| `COLLECTION_FLOAT` | Asset | Money held at the collecting partner in country A |
| `PAYOUT_FLOAT` | Asset | Prefunded balance at the payout partner in country B |
| `MERCHANT_PAYABLE` | Liability | What the platform owes the merchant (existing merchant balance) |
| `PAYER_RETURN_PAYABLE` | Liability | Owed back to payers after a failed payout |
| `FX_POSITION` | Asset/Liability | One per currency; pairs of entries linked by `fx_trade_id` (exists since 3.9) |
| `SETTLEMENT_IN_TRANSIT` | Asset | Value sent over PAPSS/bank, not yet confirmed |
| `NETTING_POOL` | Asset | Local-currency liquidity (e.g. ET balances) used to pay out without moving money across borders |
| `PARTNER_PAYABLE` | Liability | Fees owed to collection/payout partners, PAPSS, banks |
| `REVENUE_FEE`, `REVENUE_FX` | Income | Platform fee and FX margin, separated |
| `COST_SCHEME`, `COST_PARTNER`, `COST_SETTLEMENT` | Expense | Actual costs per leg (feeds the cost KPI) |
| `REVENUE_SHARE_PAYABLE` | Liability | ET / licensee share |

Every cross-currency movement = **two balanced single-currency entries** linked by `fx_trade_id`. A nightly job proves that each `FX_POSITION` pair nets to the booked margin.

---

## 5. Phase A: Harden (prerequisite; 1–1.5 weeks)

Closes every open audit item before any new feature work. Each item ships with a test that fails before the fix.

| Step | Audit | Work | Acceptance |
|---|---|---|---|
| A1 | S1 | `GET /payments/:id` requires the API key; payment must belong to the key's merchant and environment; checkout keeps its own public, minimal endpoint | Test: other merchant's key → 404; no key → 401; monolith nginx unchanged and safe |
| A2 | S2 | Rotate JWT and DB secrets; move to Secrets Manager (`secrets` in ECS task defs); remove `.env.docker` from git; purge history (`git filter-repo`) on owner's approval | `git grep` finds no secrets; ECS reads from Secrets Manager |
| A3 | S3 | `LoadTLSCredentials` returns an error when certs are missing unless `ALLOW_INSECURE_GRPC=true` **and** `ENVIRONMENT=development`; same in the 11 TS/Go call sites | Service refuses to start in staging/prod without certs |
| A4 | S4 | Settlement HTTP endpoints require a service identity (mTLS client cert or signed internal token); `/api/v1/settlements/*` removed from the public router | Call without identity → 401 |
| A5 | S5 | Rule evaluation error → decision `REVIEW` (or `BLOCK` per rule's `on_error`), recorded with the error | Malformed BLOCK rule → payment not allowed |
| A6 | S6 | Signature = HMAC(secret, `timestamp + "." + payload`); header `X-Webhook-Signature: t=…,v1=…` (existing header name kept); docs and SDK verify with a 5-minute tolerance | Replayed webhook older than tolerance fails SDK verification |
| A7 | S7 | Ledger RPC error during reserve → payout `RESERVE_UNKNOWN`; worker queries the ledger by reference and either continues or releases | Simulated timeout after reserve → funds released or payout continues, never stuck |
| A8 | P1, P2 | Pricing in integer basis points + fixed fee **per currency**; volume tier evaluated on real rolling volume; no default price (missing profile → corridor default from table; none → refuse) | Test matrix per currency; volume below tier → no discount |
| A9 | P3, P4 | Settlement calculation and statements read the ledger (fees, refunds, holds, reserve) for the period; VAT from a per-country tax table | Statement totals equal ledger totals to the minor unit |
| A10 | E1, E2 | CI: `go test ./...` for every Go module, `npm test` in each Node service container, frontend `tsc`/lint/Playwright; required for merge. Add fx/routing/new services to deploy | A failing test blocks the PR |
| A11 | E3, E4, E5 | Commit the working tree in reviewed chunks; fix `go-apierrors` go.sum; fix the two dashboard tests | Clean `git status`; all suites green |
| A12 | P1 | Admin price list: pricing-service admin gRPC (list / create / change / delete a price row; policy: admin-service only), admin-service endpoints, and an admin console screen per currency with merchant, method and volume-tier rows; each change records who made it | Admin adds a price for a new currency → payments in it complete without SQL; a merchant cannot call it |

---

## 6. Phase B: Africa foundation (reach by data; 2 weeks)

### B1. Country registry (routing-service)

Table `countries`, one row per African country (54), seeded from a reviewed data file in the repo. Changes go through admin-service with an audit log.

| Column | Example (Kenya) | Used by |
|---|---|---|
| `iso2`, `iso3`, `name` | KE, KEN, Kenya | everywhere |
| `currencies` (primary + accepted) | KES | payments, FX |
| `phone_country_code` (the number rules are in `packages/go-msisdn`, not a column) | 254 | B3 |
| `papss_status` (`LIVE`/`ONBOARDING`/`NONE`), `papss_member_banks` | — | F |
| `fx_regime` (`FREE`/`MANAGED`/`CONTROLLED`), `fx_notes`, `repatriation_rules` | — | E, F |
| `regulator`, `licence_route` (`PARTNER`/`OWN`/`SPONSOR_BANK`), `licensee_id` | CBK, PARTNER | H, §15 |
| `kyc_tiers` (limits per tier) | tier 1: ≤ X/day | H |
| `data_residency` (`NONE`/`IN_COUNTRY`/`REGION`) | — | K |
| `languages` | en, sw | J |
| `timezone`, `business_days`, `holidays` (calendar table) | Africa/Nairobi | F cut-offs |
| `status` (`DISABLED`/`TEST_ONLY`/`LIVE`) | TEST_ONLY | gates everything |

**Acceptance:** enabling a new country in TEST is a data change only. A country in `DISABLED` can't appear in any quote, corridor or payout.

### B2. Currencies (packages/go-money)

Add the 8 missing African currencies, so every ISO 4217 currency used in Africa is present: **CVE, SZL, LSL, MRU, MUR, STN, SCR, ZWG**. Keep the table-driven exponent and numeric code. Add a test that walks every `countries.currencies` value and fails if go-money doesn't know it.

### B3. Phone numbers for 54 countries

Replace the 8-country switch in provider-service with rules from [go-msisdn](../../../packages/go-msisdn/rules.json), plus operator prefix → scheme mapping (used to preselect the wallet). Golden tests: valid and invalid samples for every country.

### B4. Scheme catalog

Use the scheme codes already in `packages/go-msisdn/rules.json`.

Table `schemes`: `code` (e.g. `mtn_momo_gh`), country, type (`MOBILE_MONEY`/`BANK`/`CARD`), currency, capabilities (`COLLECT`, `PAYOUT`, `REFUND`, `QUERY`, `NAME_CHECK`), limits, cut-off, and the `rail` (adapter) that serves it. One scheme can be served by several rails (direct and via aggregator) with a priority.

### B5. Merchant onboarding per country (merchant-service)

- Merchant has `country`, `legal_form`, and KYB documents required per country (reviewed file `kyc-requirements.json`).
- Corridor enablement per merchant (exists: `merchant_corridors`) stays an admin switch; each LIVE payment also needs the merchant's KYC tier to meet the corridor's minimum.
- Payout destinations: mobile money (exists) **and bank** (account number, bank code, IBAN where used, account name), one per currency, with name verification where the rail supports `NAME_CHECK`.

---

## 7. Phase C: Rails (collection and payout everywhere; 3–4 weeks + per partner)

### C1. Adapter contract v2.1 (provider-service)

Extend the existing v2 interface (`Collect`, `Payout`, `Refund`, `QueryStatus`) with:
- `VerifyCallback(raw, headers) → (event, error)`: each adapter owns its callback verification (moves the logic out of payment-service handlers).
- `NameCheck(destination) → (name, match)`: optional; used before payouts.
- `Capabilities()`: which schemes/countries/currencies, async vs sync, refund window.
- `Balance(ctx)`: prefunded float at the partner, for the liquidity service.

### C2. Conformance kit

A Go test suite every adapter must pass against its sandbox (or recorded fixtures):
- success, decline, insufficient funds, timeout, duplicate request (idempotency), late callback after timeout, callback with wrong amount, unknown reference;
- payout to invalid number, payout name mismatch, partner down;
- refund full/partial, refund after window.

An adapter is **certified** for a scheme only when the kit passes; certification is stored on `schemes.rail_certified_at`.

### C3. Rails to build

| Kind | Coverage | Notes |
|---|---|---|
| **Pan-African aggregators** (2, chosen in immersion; e.g. the hubs ET already uses) | Most mobile-money schemes in most countries through one integration each | Fastest path to "all of Africa"; one adapter = many schemes |
| **ET's existing partners** in the 18 countries | Whatever ET already collects through | Mapped in immersion week 1 |
| **Direct schemes** where volume justifies it | telebirr, CBE Birr, M-Pesa ET (exist); M-Pesa KE, MTN MoMo, Airtel Money, Orange Money, Wave as needed | Same adapter contract |
| **Bank payouts** | Via the payout partner or the PAPSS member bank | Needed where merchants want bank settlement |
| **Sandbox rails** | Every scheme in the catalog | Exist (`SANDBOX_PROVIDERS`); extend to simulate each scheme's quirks (async, delays, partial failures) |

### C4. Rail selection and failover (routing-service)

`ResolveRail(country, scheme, direction, amount, currency)` chooses the highest-priority **certified, healthy, within-limits** rail; on a final failure before money moved, retry on the next rail; never retry a collection that may have debited the payer (UNKNOWN → query, not retry). Health comes from recent success rate and latency per rail (exists partly as provider health).

---

## 8. Phase D: Cross-border lifecycle (3 weeks)

### D1. Quote API

`POST /api/v1/quotes` → `{ quoteId, payerAmount, payerCurrency, merchantAmount, merchantCurrency, fee, fxRate, fxMargin, expiresAt, corridorId }`.
- Binds an FX lock (exists), the fee (pricing at quote time), and corridor limits.
- `POST /api/v1/payments` with `quoteId` must match the quote exactly or is rejected. Without a quote, the API creates one internally (same rules).

### D2. Four legs, written by the services that own them

| Leg | Created by | Completed when | Cost recorded |
|---|---|---|---|
| COLLECTION | payment-service at start | Provider callback / status query SUCCESS | Scheme + partner fee from adapter result |
| FX | payment-service on COLLECTED | Lock consumed and FX entries posted | FX margin (revenue) and any FX provider cost |
| SETTLEMENT | liquidity-service | Netted (instant) or PAPSS/bank confirmed (pacs.002 ACCP/ACSC, camt.054) | PAPSS/bank fees |
| PAYOUT | settlement-service | Payout rail SUCCESS (or name-checked bank credit confirmed) | Payout partner fee |

Closes audit X2 and X6. Payouts are created **from** settled legs, never by hand. The manual trigger remains only for domestic merchant withdrawals, behind A4.

**Done (2026-12-12).** `payment_settlement.PaymentSettlementService` (payment-service, callable only by settlement-service): `ListPayoutsDue`, `GetUnpaidAmount`, `RecordPayout`. settlement-service makes one payout per settled payment each minute and reports the PAYOUT leg until payment-service has it. Manual withdrawals are refused (409) when they would take money owed to a cross-border payment.

- The SETTLEMENT leg starts when the ledger entry is posted, for the amount credited to the merchant. Since F1, liquidity-service completes it, in TEST too.
- Payments made before D2 have no SETTLEMENT leg; their balance is paid by manual withdrawal as before.

### D3. Failure handling

| Case | Behaviour |
|---|---|
| Collection UNKNOWN | Status-query worker (exists) until final; reconciliation as last resort |
| Collected, FX lock expired | Lock binds at payment start (exists), so the rate holds |
| Settlement rejected by PAPSS (pacs.002 RJCT) | Retry via next route (bank) if allowed; else `RETURN_PENDING` |
| Payout final failure | Retry up to corridor limit; ask merchant to fix destination (webhook + dashboard); after `return_after`, return to payer |
| Return to payer | Refund through the collection rail; FX unwound at a fresh rate with the loss/gain booked to `FX_POSITION` per policy |

**Done (2026-12-12).** Limits are per corridor (admin → Network → corridor): how long to wait for a collection and a payout, payout retries, and the time until the return. They are copied to each payment when it is made.

- **Payout failure:** retries are spread evenly over the time until the return. A changed payout destination is tried at once, also after the retries are used up. The merchant gets `payment.payout_failed` and a notice on the payment page.
- **No double payment:** settlement-service announces a payout to payment-service before any money moves, and a payment being returned refuses it. A refund without an answer is only asked about, never sent again.
- **Return:** the payer gets the **full amount**, so the platform gives up its fee. The ledger mirrors the payment (`RETURN`, `RETURN_FX`), owes the payer in `PAYER_RETURN_PAYABLE`, and clears it when the provider paid (`RETURN_PAID`). The merchant gets `payment.returned`.
- **FX:** the books return both amounts unchanged, so `FX_POSITION` is back to zero for the payment. What changing the money back at today's rate would gain or lose is stored on the payment (`return_fx_result`) for treasury (E4).
- If every refund is refused the payment is `RETURN_FAILED`, logged as CRITICAL, and needs a person. There is no admin screen for it yet (J4).
- Payouts that were paid or refused while the ledger was down are now booked later by the status worker.
- **Left:** settlement rejected by PAPSS waits for F2.

### D4. Refunds and disputes cross-border

Refund in the payer's currency, from the merchant's balance in the settlement currency, at a fresh quote. Dispute holds per scheme rules (`dispute-service` gets scheme windows from the catalog).

**Done (2026-12-12).**

- **Refunds** of cross-border payments work from the API and the dashboard once the payment is paid out to the merchant. The payer gets their own currency. The cost is taken from the merchant's settlement currency balance at the rate of the moment, rounded up; the dashboard shows it before the merchant confirms, and `maxMerchantAmount` caps it. Order: hold the merchant's money, then refund, then clear the debt; a refusal gives the money back.
- Money owed to cross-border payouts cannot be spent on refunds or disputes. **So a merchant whose only income is cross-border, all paid out, has no balance to refund from until it has other sales.** Taking refunds out of later payouts: left as it is for now (owner, 2026-12-12).
- All refunds, domestic too, are now followed by a worker until the provider answers, and a repeated request returns the same refund.
- **Disputes:** the payment decides who is disputed and how much is held (in the settlement currency for cross-border). The time to answer is per scheme (`dispute_response_days`, default 7, editable through the scheme admin API). The hold waits until the merchant's balance covers it, and holds, releases and reversals are repeated until booked.
- The simulated decisions (even amount wins, odd loses) are gone: decisions come only through the system API. A real feed from the schemes is still missing.
- dispute-service is no longer reachable from the internet in `nginx.monolith.conf` and Terraform.

### D5. Events

New webhook events: `payment.collected`, `payment.fx_booked`, `payment.settled`, `payment.paid_out`, `payment.payout_failed`, `payment.returned`, `quote.expired`. Signed per A6.

**Done (2026-12-12).** Each event is written in the same transaction as the step it reports, so none is lost and none is sent for a step that did not happen. They carry `settlementStatus` and `merchantAmount`; `status` changes only on `payment.status.changed`. Cross-border payments only; domestic ones keep the status event.

- `payment.settled` is sent when liquidity-service completes the SETTLEMENT leg (F1).
- `quote.expired` is sent once for a quote that ended unused, within about a minute.
- Deliveries can arrive out of order (documented for merchants).
- reporting-service and notification-service ignore these events, so a late payout event cannot overwrite a refund's status.
- webhook-service now retries when it cannot store an event; before, that webhook was lost.

---

## 9. Phase E: FX and treasury (1.5 weeks)

| Step | Work | Acceptance |
|---|---|---|
| E1 | `rates-ingestor`: pulls from ≥ 2 configured sources per pair (central-bank reference, bank dealing rate, aggregator rate), takes the median of fresh sources, rejects outliers beyond a configured band | Stale or single-source pair → quote refused (fail closed) |
| E2 | Rate per corridor = mid ± spread from `corridor_fx_spreads` (bps), with min/max | No spread in code |
| E3 | Cross rates via a pivot (USD or a configured one) only when no direct rate exists, flagged on the quote | Quote shows the pivot |
| E4 | FX position per currency with limits; over-limit → new quotes for that currency paused | Alert and pause when a limit is breached |
| E5 | Controlled-currency countries (`fx_regime = CONTROLLED`): corridor requires an approved route, and quotes carry the official rate where the law requires it | Corridor can't be enabled without the flag |

**E1 done (2026-12-12).** fx-service keeps each source's rate and quotes the median of the fresh sources that agree (`FX_MIN_SOURCES`, default 2; `FX_OUTLIER_BAND_BPS`, default 200; `FX_MAX_RATE_AGE`). Fewer means no quote. A stored single rate became one source, so **every pair needs a second source before it is quoted again**.

- The ingestor is part of fx-service, not a service of its own: one less to certify, deploy and watch. It is a separate package (`internal/ingest`) and can be split off.
- Sources are JSON APIs described in `FX_SOURCES_FILE` (example: `services/fx-service/rate-sources.example.json`). Only https; keys come from the environment; a source must give the time of its rates or admit it has none. XML or CSV feeds (e.g. ECB) need a small reader when one is chosen.
- Admin entries are sources too, shown and removable on Corridors & FX. Nothing stops one admin from entering two sources: a second approver belongs to the admin screens (J4).
- **Owner:** rate source agreements and the real source file.

**E2 done (2026-12-12).** The spread is data in `corridor_fx_spreads` (fx-service): basis points, with an optional least and most margin per payment in the merchant's currency, set with the corridor on Corridors & FX. `FX_SPREAD_BPS` is gone. **A corridor without a spread is refused, so every live corridor needs one entered once.**

- A lock belongs to its corridor: it cannot be used for a payment on another.
- Refunds and dispute holds convert back with the same basis points, without the least and most margin.
- `GET /fx/quote` now needs `payerCountry`, because the spread depends on the corridor. `POST /quotes` is unchanged.
- fx-service has defaults for all its settings, so it starts on AWS without extra configuration.

**E3 done (2026-12-12).** A pair that no source gives is priced through `FX_PIVOT` (default USD, `none` to switch it off) from two rates that each pass the E1 rules. A pair whose own sources are too few, old or far apart stays refused: the pivot never replaces them. The quote says so (`fxPivot`, and `pivot` on `GET /fx/quote`), and the corridor shows "via USD".

- **First real source:** fastFOREX (`services/fx-service/rate-sources.json`), every 30 minutes, USD against all 42 other currencies of the country registry. Its key is `FASTFOREX_API_KEY`; without it the source is off and fx-service still starts. It still has to be added to Secrets Manager and the ECS task for AWS.
- **Second source:** exchangeratesapi, every 8 hours (its free plan has 100 calls a month), key `EXCHANGE_RATE_API_KEY`. The two agree within 2% of their median on 41 of 42 currencies; it does not have ZWG, which stays refused.
- **Decided (owner, 2026-12-12):** rates count for 72h (`FX_MAX_RATE_AGE`, the default), so quotes go on over a weekend without markets, at Friday's rate.
- Both directions of a pair are now one rate, also when the sources differ.

**E4 done (2026-12-12).** Corridors & FX shows the platform's open position per currency, from `FX_POSITION` in the ledger, and its limit (TEST and LIVE apart). A conversion that would take a currency further past its limit is refused; one that brings it back always passes, so a paused currency still serves the other direction. At 80% the admin overview warns, and a refusal logs `[FX] ALERT`.

- **LIVE currencies need a limit** before anything is quoted in them; TEST needs none.
- Treasury's bank trades are booked on the same page (`RecordFxTrade`, account `TREASURY_FLOAT`) and bring the positions back. Without that a paused currency could never open again.
- Not counted: quotes locked but not paid yet (at most 15 minutes of them).
- Left: e-mail or pager alerts (K1), a second approver for trades and limits (J4), and partner balances (F1).

**E5 done (2026-12-12).**

- **Approved route:** a corridor with a country whose FX regime is `CONTROLLED` can only be enabled with the approval of its currency route (reference, and a last day if it has one). LIVE payments also stop when the approval ends or a country becomes controlled later; TEST money is not affected.
- **Official rate:** a country can name the rate source of its central bank (`officialRateSource`). Quotes on its corridors then carry that rate as `officialRates`, for the country's own currency, and are refused while there is no fresh one. It is shown only; the price does not change.
- **Owner / legal:** every country is still `UNKNOWN`. Which ones are controlled, and which want their official rate shown, has to be entered on Countries before LIVE, and each named central bank needs a rate (by hand or from its API).

---

## 10. Phase F: Settlement, netting and PAPSS (4–5 weeks)

### F1. liquidity-service

- **Pools:** per (country, currency, partner): balance from the ledger and from the partner's `Balance()`, with min/target/max thresholds.
- **Prefunding:** alert and instruction (to treasury) when a payout float falls below its minimum.
- **Netting cycle** (configurable: every N minutes or at cut-off):
  1. Gather settled-pending legs per currency pair.
  2. Bilateral net per pair (A→B minus B→A); multilateral net across pools where allowed.
  3. Cover payouts from local pools (including the ET `NETTING_POOL` where agreed).
  4. Produce **one settlement instruction per net residual**.
- **Instruction routing:** PAPSS if both countries are `LIVE` on PAPSS and a member bank is configured; else bank (correspondent); else hold and alert.

**Done (2026-12-12).** `liquidity-service` (Go, gRPC 50069) and the admin page Liquidity.

- **Pools** per environment, country, currency and partner. The balance comes from the partner (`GetBalance`, provider-service) or is entered from its statement. Available = balance less what is promised to payments that are not in it yet. A balance older than `LIQUIDITY_MAX_BALANCE_AGE` (24h) pays nothing.
- **Settlement:** a collected payment waits until a pool in the merchant's country has its money; then the SETTLEMENT leg completes, `payment.settled` goes out and the payout starts. This is what LIVE payouts were waiting for. LIVE without a pool waits; TEST without a pool counts as covered. The corridor's payout partner is asked first; a payment too big for the pool does not hold up smaller ones.
- **Netting:** every `LIQUIDITY_NET_EVERY` (1h) each payment goes into one cycle. On corridors with "settle by netting first" both directions are set off; what is left is one instruction. Payments returned to the payer are left out, or taken back in the next cycle.
- **Instructions** go by PAPSS (both countries live on it and `SETTLEMENT_PAPSS_DIR` set), else the bank (`SETTLEMENT_BANK_DIR`), else HOLD. Those on HOLD are executed by treasury, who records the outcome: confirmed books the exchange (E4), rejected puts the payments into the next cycle.
- **Alerts:** the admin overview shows pools below their minimum or without a recent balance, waiting payments and open instructions.
- **Left:** netting across more than two countries; booking partner floats as their own ledger accounts (`COLLECTION_FLOAT`, `PAYOUT_FLOAT`, I4); choosing the payout rail by the pool that covered it (routing still picks it); what a payment waiting too long should do (F4, K1); `Dockerfile.monolith` does not run the service.
- **Owner:** the pools for each LIVE country with minimum and target, and the two banks.

### F2. PAPSS channel (through the partner bank)

- Outbound **pacs.008** (customer credit transfer) or **pacs.009** (FI transfer), as the bank specifies, per net residual.
- Inbound **pacs.002** status (ACCP/ACSC/RJCT) → leg update.
- **camt.054** (debit/credit notification) and **camt.053** (statement) → reconciliation.
- Transport: the bank's API or SFTP file exchange, behind an interface. Message builder and parser tested against the ISO 20022 schemas (XSD validation in CI).

**Done (2026-12-12).** `packages/go-iso20022` (messages) and the bank channel in liquidity-service.

- **Out:** one `pacs.009` (default) or `pacs.008` per instruction (`SETTLEMENT_PAPSS_MESSAGE`), for the amount that has to arrive, between the platform's own accounts (entered on Liquidity, per country and currency). The message is stored before it is sent and keeps its name, so a lost connection never sends a second payment.
- **In:** `pacs.002` moves the instruction on; `camt.054` and `camt.053` give what was really taken and received. Settled and the cost known: the instruction is confirmed by itself and the exchange booked (E4). Refused: it goes to the correspondent bank if one is set up (F3), else to treasury, never to the same bank again. Late answers of a former route are ignored.
- **Transport:** a folder with `outbox`, `inbox` and `processed` (`SETTLEMENT_PAPSS_DIR`), onto which the bank's SFTP is mounted or synchronised. An SFTP or API client is written against the bank's own document.
- **TEST** money always goes to a simulated bank that speaks the same messages (amounts ending in 13 are refused), so it can never reach a real one.
- No end within `SETTLEMENT_ANSWER_WITHIN` (24h): alert. What the bank has cannot be rejected by hand, only confirmed.
- **Schemas:** the official files are in `packages/go-iso20022/xsd`; every message the tests build and the sample answers follow them, and CI requires the check. Bookings that match no instruction are kept for reconciliation (I1, I2).
- **Owner:** the PAPSS member bank, its test environment, and its message and file rules.

### F3. Bank channel (fallback)

The same interface for the correspondent route: MT103/pacs.008 via the partner bank file or API.

**Done (2026-12-12).** The correspondent bank is a second bank behind the same interface, with the same messages, folder exchange, confirmation and alerts as F2.

- **Settings:** `SETTLEMENT_BANK_DIR` (its folder; empty = not used) and `SETTLEMENT_BANK_MESSAGE` (`pacs.008` by default, or `pacs.009`). The messages name no clearing system: the transfer settles over the banks' own accounts. Two banks on one folder are refused at start.
- **Route:** PAPSS when both countries are live on it, else the correspondent bank. What PAPSS refuses goes to the correspondent bank, what that refuses goes to treasury. Why the first bank refused stays visible.
- **Set up later:** instructions that waited for treasury because there was no bank are sent once one is set up. What a bank refused stays with treasury.
- **Cannot be sent** (e.g. no bank account entered): the reason is on the instruction on the Liquidity page, and is an alert in the log once.
- **TEST:** a second simulated bank. Amounts ending in 13 are refused by PAPSS, those ending in 113 by both.
- **MT103 is not built.** SWIFT ended MT103 for cross-border payments between banks in November 2025; `pacs.008` replaced it. If the chosen bank still wants MT103 files, the builder and its answers (MT199, MT900/910, MT940) are to be added against its document. The same goes for an API or SFTP client.
- **Owner:** the correspondent bank, its message and file rules, and the LIVE bank accounts.

### F4. Cut-offs and calendars

Instructions respect `countries.business_days`, holidays and each bank's cut-off. A payment that misses the cut-off shows the next settlement time on its leg.

### F5. Acceptance

A sandbox corridor (e.g. KE→ET) runs 1,000 payments in both directions; the netting cycle settles only the residual; the PAPSS mock returns ACSC; all legs complete; reconciliation shows zero breaks.

---

## 11. Phase G: Pricing and cost (1 week)

- **Corridor price** table: fee bps + fixed per currency, min/max, volume tiers, and per-merchant overrides. All integer.
- **Cost model** per rail/partner/settlement route (bps + fixed + per-message fee), used to:
  - show expected margin per quote (admin only);
  - refuse a quote that would be below cost unless an override is set.
- **Actual cost** recorded per leg from partner results and statements (C1/I), so the KPI uses real, not modelled, cost.
- **Revenue share**: configurable splits (platform / ET / licensee) posted to `REVENUE_SHARE_PAYABLE` at settlement.
- **Tax**: VAT/levies per country from a table; invoices per merchant per month.

---

## 12. Phase H: Compliance (3 weeks)

`compliance-service` replaces `compliance-worker` (C1–C4).

| Step | Work | Acceptance |
|---|---|---|
| H1 | **Lists:** UN, OFAC SDN, EU, UK, plus national lists per country; daily refresh with versioning; ingestion fails loudly | A list older than its max age blocks new LIVE payments for that country (fail closed) |
| H2 | **Screening:** payer (name, MSISDN, country) and merchant, at onboarding and on every payment; fuzzy name matching with a threshold per list; PEP list from a provider | A match → payment held in `REVIEW`, case created |
| H3 | **Travel rule (FATF R16):** originator and beneficiary data captured on every cross-border payment above the country threshold, stored encrypted, passed to the licensee | Payment can't settle without required fields |
| H4 | **Monitoring rules:** velocity, structuring (many just-below-limit payments), unusual corridor for the merchant, rapid in/out, round amounts; rules as data (like risk-service) with scores | Each rule has a test; alerts create cases |
| H5 | **Case management:** queue, assignment, notes, decision (release / reject / report), audit log, 4-eyes for release over a threshold | Admin console screens (J4) |
| H6 | **Reports:** STR/SAR and CTR exports in each licensee's format; monthly volumes per country for regulators | Export validated against each format |
| H7 | **KYC tiers:** limits per country tier enforced at quote time; step-up KYC prompt for merchants | Over-tier payment refused with a clear reason |
| H8 | **Data protection:** personal data encrypted at rest (payer MSISDN, names), residency per `countries.data_residency`, retention and deletion jobs | Residency test: a country flagged IN_COUNTRY stores PII only in its region (K4) |

---

## 13. Phase I: Reconciliation (2 weeks)

| Step | Work |
|---|---|
| I1 | **Multi-leg matching:** one cross-border payment is matched against the collection partner record, the settlement record (PAPSS/bank), and the payout partner record; the payment is `RECONCILED` only when all match in amount, currency and reference |
| I2 | **Parsers** behind one interface: MNO/aggregator CSV and API pulls, camt.053/camt.054, MT940 (exists), per-partner column maps as data |
| I3 | **Breaks workflow:** types (missing at partner, missing in ledger, amount mismatch, duplicate, late), owner, ageing, resolution entries posted to the ledger with approval |
| I4 | **Daily close:** per pool and partner, ledger balance vs partner balance; a difference opens a break automatically |
| I5 | **Proof for the KPI:** "settled end to end with zero breaks" report per corridor and day |

---

## 14. Phases J–L: Merchant experience, operations, quality

### J. Merchant and payer experience (2 weeks)

| Step | Work |
|---|---|
| J1 | Checkout: country picker, local phone format and validation (B3), scheme list per country, amount in payer's currency **and** what the merchant receives, quote countdown |
| J2 | Languages: English, French, Arabic, Portuguese, Swahili, Amharic (from `countries.languages`); RTL layout for Arabic |
| J3 | Dashboard: balances per currency, corridors enabled, quotes, payment detail with the 4 legs and their times/costs, payout destinations (mobile + bank), returns |
| J4 | Admin consoles: countries, schemes and rails (certification status), corridors, rates and spreads, liquidity pools, netting cycles, compliance cases, reconciliation breaks |
| J5 | SDK and docs: quotes, cross-border payments, leg events, webhook verification with timestamp, sandbox scheme behaviours per country |
| J6 | Public site copy: "payments for Africa"; Ethiopia named as first live market |

### K. Operations and reliability (2 weeks, in parallel)

| Step | Work |
|---|---|
| K1 | SLOs per leg (e.g. collection p95, payout p95, netting cycle on time) with alerts; dashboards per corridor and rail |
| K2 | Runbooks: rail down, PAPSS delay, rate source stale, pool below minimum, list refresh failed, reconciliation break spike |
| K3 | Backups with tested restore (monthly drill), point-in-time recovery for Postgres, Kafka retention for replay |
| K4 | Data residency: region-scoped storage for PII where `IN_COUNTRY` is required |
| K5 | Load test: target throughput per corridor (set with ET's volume data) at 3× expected peak; chaos tests: kill a rail, delay callbacks, drop PAPSS replies |
| K6 | Security: external penetration test before LIVE; dependency and container scanning in CI; secrets only in Secrets Manager |

### L. Quality gates (continuous)

| Gate | Requirement |
|---|---|
| Unit | Every service ≥ the current coverage, money paths 100% of branches |
| Contract | Conformance kit per rail; ISO 20022 XSD validation |
| End to end | Corridor suite: for 3 representative corridors (East: KE→ET, West: SN→GH via XOF→GHS, controlled-FX: NG→KE), success, payout failure → return, PAPSS reject → bank route, compliance hold → release |
| CI | All of the above required for merge; nightly full run against all sandbox schemes |

---

## 15. What code cannot deliver (business workstream, in parallel)

| Need | Blocks | Owner |
|---|---|---|
| Licensed partner per country (or a regional licensee) | LIVE in that country | Business / legal |
| PAPSS member bank agreement and test environment | F2 live | Business + ET |
| ET's partner list, contracts allowing third-party merchants, local balances for netting | C3, F1 netting pool | ET payments counterpart |
| Aggregator contracts and production credentials | C3 live | Business |
| Rate source agreements | E1 live | Treasury |
| Screening list / PEP data licence | H1, H2 live | Compliance |
| Regulator approvals for controlled-FX corridors | E5 | Legal |

The software can reach 95% without these: everything runs against sandboxes and is certified. A country turns LIVE when its row in §15 is done.

---

## 16. Order, effort and timeline

Team assumption: **2 backend engineers + 1 full-stack**, plus a compliance lead for H. Estimates are working weeks.

| Phase | Weeks | Can run in parallel with | Score after |
|---|---|---|---|
| A Harden | 1–1.5 | — (first) | ≈ 60% |
| B Africa foundation | 2 | C1–C2 | ≈ 65% |
| C Rails (contract, kit, sandbox rails, 1 aggregator) | 3–4 | B, E | ≈ 72% |
| D Lifecycle (quotes, 4 legs, failures, events) | 3 | E | ≈ 80% |
| E FX and treasury | 1.5 | C, D | ≈ 83% |
| F Settlement, netting, PAPSS | 4–5 | G, I | ≈ 90% |
| G Pricing and cost | 1 | F | ≈ 92% |
| H Compliance | 3 | F, I (compliance lead) | ≈ 94% |
| I Reconciliation | 2 | F, H | ≈ 95% |
| J Merchant and payer experience | 2 | F–I (full-stack) | ≈ 96% |
| K Operations | 2 | J | — |
| L Quality gates | continuous | all | — |

**Critical path:** A → D → F → I. **Elapsed time:** about **16–18 weeks** with the team above, or 24–28 weeks with one developer.

### Before the KAMA deadline (7 Jan 2027)

Do **A** fully, plus the smallest slice of D and F that makes a convincing demo:
- quote → collection (sandbox KE) → FX → netted settlement (mock) → payout (sandbox ET) → reconciled;
- shown in the dashboard with leg times and costs.

Label mocks as mocks in the demo video.

### During immersion and the pilot

- **Immersion (4 weeks):** B and C with ET's real partner list.
- **Pilot weeks 1–6:** D–G against the pilot corridor's sandboxes.
- **Pilot weeks 7–12:** H and I, then LIVE on one corridor with caps.

---

## 17. Risks specific to the plan

| Risk | Mitigation |
|---|---|
| Aggregator APIs differ more than the contract allows | Conformance kit first; adapter-specific fields kept in `metadata`, never in the core |
| PAPSS bank interface arrives late | F2 is behind an interface; bank channel (F3) and netting-only still prove the KPI |
| Controlled currencies (ETB, NGN…) block corridors | `fx_regime` gating; start with free/managed pairs; ETB corridors once the route is approved |
| Compliance scope grows | H1–H3 are the LIVE minimum; H4–H6 can follow within the pilot under caps |
| Too many services for the team | New logic goes in 3 new services only; `risk-ml-worker` removed; shared libraries for money, callbacks, ISO 20022 |
| Data in §15 never comes | The scorecard is software readiness; report LIVE readiness per country separately |

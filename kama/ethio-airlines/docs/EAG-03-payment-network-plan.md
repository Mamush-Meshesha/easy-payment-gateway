# EAG-03 · A Payment Network for All of Africa — Problem, Solution & Plan

> KAMA Open Innovation Challenge · Cohort 1 · Ethiopian Airlines Group · Challenge 03 · Track 1A
> Applications close **7 January 2027** · Immersion 4 weeks (Addis Ababa) · Pilot 12 weeks · No fee, no equity
> Working name for our venture: **[TBD]** (pick a name that does not collide with an existing payments brand)

---

## 1. One-paragraph summary

Ethiopian Airlines (ET) already collects mobile-money payments in 18 African countries for its own tickets. That collection footprint (local merchant accounts, PSP/aggregator contracts, mobile-money scheme integrations, local-currency balances) is an under-used asset. We propose to turn it into a **cross-border collections service for African businesses**: a customer in country A pays on their own mobile money; the business in country B is paid out in its own currency, with **PAPSS** carrying the bank-to-bank leg and a **licensed partner** holding the regulated activity in each country. Our payment-gateway platform (ledger, routing, provider adapters, FX, settlement, reconciliation, compliance, webhooks, SDK) is the orchestration layer. The pilot proves one corridor between two countries end to end, measures time and cost against today's route, and produces a costed country-by-country licensing path.

---

## 2. The problem

### 2.1 The challenge question
> *How can any African business get paid across borders on the network Ethiopian Airlines already runs?*

### 2.2 What is broken today
| Symptom | Evidence (from brief) | Why it happens |
|---|---|---|
| Cross-border payments are **expensive** | 25.7% cost to send $200 Senegal → Mali (World Bank, 2025) | Senegal and Mali **share a currency (XOF)** — so the cost is *not* FX; it is fragmented rails, multiple intermediaries, closed mobile-money schemes, and correspondent-bank fees |
| Cross-border payments are **slow** | "slow and costly" | Settlement usually routes through correspondent banks outside Africa (often via USD/EUR), with batch cut-offs and manual reconciliation |
| Mobile money is huge but **national** | $1.4tn through sub-Saharan mobile money in 2025 (GSMA, 2026) | Each scheme (M-Pesa, MTN MoMo, Airtel Money, telebirr, Orange Money, Wave…) is licensed and operated per country; interoperability across borders is limited |
| SMEs can't sell across borders | — | No simple way for a merchant in Kenya to accept a customer's MoMo payment in Ghana and get KES in their account |

### 2.3 Why Ethiopian Airlines is a credible host
- **Footprint:** 18 countries, 9 mobile-money schemes already live for ET's own ticket sales.
- **Partners:** existing contracts with PSPs/aggregators and mobile-money operators (M-Pesa is named as an existing partner).
- **Local-currency balances:** ET collects local currency in many markets and must repatriate it. African airlines have long faced "blocked/trapped funds". Using those balances to fund local payouts (**netting**) reduces cross-border flows — this is a direct benefit to ET, not only to outside merchants. *(Validate the size and location of these balances during immersion.)*
- **Brand & loyalty:** trust from a pan-African brand + ShebaMiles as an acquisition/reward lever.

### 2.4 Constraints set by the brief
- Ticket sales **out of scope**.
- **No licence promised** → a **licensed partner** is the expected route.
- Pilot must show **non-airline** payments, **settled end to end**, in **two countries**.

---

## 3. What a solution must deliver (requirements)

### 3.1 Pilot KPIs (from the brief) and how we will prove each
| KPI | Our definition | How we measure |
|---|---|---|
| First non-airline payments settled end to end in two countries | Payer debited in country A → merchant credited in country B, reconciled to zero breaks | Ledger + reconciliation reports; count, value, success rate |
| Settlement time vs current route | Time from payer debit to merchant funds available | Timestamps on every state transition (OpenTelemetry traces + ledger events); compare to a measured baseline of the current route (bank wire / remittance operator) for the same corridor |
| Total cost per payment vs current route | All-in cost: scheme fees + PSP fees + PAPSS fees + FX spread + partner margin + our fee | Cost ledger per transaction; baseline from World Bank Remittance Prices + quotes we collect for the same corridor/amounts ($50 / $200 / $1,000) |
| Costed licensing path, country by country | For each of the 18 countries: route (partner vs own licence), licence type, regulator, capital, timeline, cost | Licensing matrix (Section 7) validated with ET's payments counterpart + legal input |

### 3.2 Business requirements
- Merchant onboarding with KYB/KYC appropriate to each country.
- Payer pays with **their own local mobile money** (USSD/STK push/app).
- Merchant receives **its own currency** in mobile money or bank account.
- Transparent pricing quoted upfront (fee + FX rate).
- Refunds, disputes and chargeback-like flows.
- Merchant dashboard, API + SDK, webhooks.

### 3.3 Regulatory requirements
- Licensed entity for collection and payout in each country (partner's licence).
- Central-bank FX rules and reporting per country.
- AML/CFT: transaction monitoring, sanctions screening, STR filing through the licensee.
- Data protection / data residency where required.
- PAPSS participation through a participating commercial bank.

### 3.4 Technical requirements
- Adapters to the mobile-money schemes / aggregators ET already uses.
- PAPSS connectivity via a participating bank (ISO 20022 messaging).
- Multi-currency, double-entry ledger with per-country/per-currency accounts and **netting**.
- FX quoting and locking.
- Idempotency, retries, recovery, end-to-end reconciliation.
- Audit trail and observability good enough to prove the KPIs.

---

## 4. Our solution

### 4.1 Concept
A **merchant-facing cross-border collections layer** that sits on top of ET's existing collection network and PAPSS:

```
 Payer (country A)              Our platform                       Merchant (country B)
 ───────────────────            ─────────────────────────────      ────────────────────
 Mobile money wallet ──(1)──▶  Collection via ET's PSP/MNO       
                               partner in A (local currency)
                                        │
                               (2) Ledger: credit A-currency pool
                               (3) FX quote/lock A→B
                                        │
                     ┌──────────────────┴──────────────────┐
                     │ Netting: is there B-currency         │
                     │ liquidity (e.g. ET balance in B)?    │
                     └──────┬───────────────────────┬──────┘
                       yes  │                       │ no / net residual
                            ▼                       ▼
                    Pay out from local     (4) PAPSS: bank in A → bank in B
                    liquidity in B              (local-currency to local-currency)
                            │                       │
                            └──────────┬────────────┘
                                       ▼
                               (5) Payout to merchant ─────────▶  Mobile money / bank (country B)
                               (6) Reconcile + webhook
```

### 4.2 Roles
| Party | Role |
|---|---|
| **Ethiopian Airlines** | Network owner: brings PSP/MNO relationships, country presence, local-currency balances, brand & loyalty, payments counterpart |
| **Licensed partner(s)** | Holds the regulated activity (e-money / PSP / money-transfer licence) in each country; merchant of record for collection and payout; files AML reports |
| **PAPSS member bank(s)** | Moves net residual value between countries in local currencies |
| **Us** | Technology + operations: orchestration, ledger, FX, routing, risk/compliance tooling, merchant API/dashboard, reconciliation, reporting |
| **Merchants** | African businesses selling across borders (first targets below) |

### 4.3 Why netting matters (our key differentiator)
Most cross-border flows in a corridor go both ways. If ET holds KES in Kenya and needs ETB/USD at home, while merchants need KES paid out in Kenya, we can pay merchants from local liquidity and settle only the **net** amount over PAPSS. This:
- cuts cost (fewer FX conversions, fewer bank transfers),
- cuts time (payout from pre-funded local pool can be near-instant),
- helps ET repatriate/utilise local balances.
Requires agreement with ET treasury and regulator acceptance of the structure — a core question for immersion.

### 4.4 First merchant segments (for the pilot)
1. **Ethiopian Airlines' own ecosystem (non-ticket):** ET Cargo customers, ET Holidays partners, hotels, travel agents, ground-handling suppliers — fast to sign, already trust ET.
2. **Cross-border e-commerce SMEs** in the pilot corridor.
3. **Education / services:** universities and training institutes collecting fees from students in other countries (e.g. Ethiopian Aviation Academy).
4. **Freight & logistics** companies paid across borders.

### 4.5 Pricing hypothesis (to validate)
- Merchant fee: flat % of collected value (target well below current corridor cost; validate against baseline).
- FX spread: small, disclosed upfront.
- Revenue share with ET and the licensed partner.
- ShebaMiles rewards for payers/merchants as an acquisition lever (cost borne by marketing budget).

---

## 5. Architecture — mapped to our existing platform

Our `payment-gateway` monorepo already contains most of the orchestration layer.

| Capability needed | Existing service | Status | Work for EAG-03 |
|---|---|---|---|
| Merchant onboarding & config | `merchant-service` | ✅ exists | Add KYB per country, corridor enablement |
| API keys / auth | `auth-service`, `packages/go-grpc-auth`, `shared-auth` | ✅ exists | — |
| Payment orchestration | `payment-service` (orchestrator, recovery workers) | ✅ exists | Add cross-border "collect A → pay out B" flow |
| Provider adapters | `provider-service` (telebirr, M-Pesa references already present) | 🟡 partial | Adapters for ET's aggregator(s) and pilot-country MNOs |
| Smart routing | `routing-service` | ✅ exists | Route to netting pool vs PAPSS |
| Ledger | `ledger-service` (double-entry) | ✅ exists | Per-country/per-currency pools, netting accounts, cost ledger |
| FX | `fx-service` (`fx_engine.go`) | 🟡 partial | Rate sources per corridor, quote/lock with TTL |
| Settlement | `settlement-service` | ✅ exists | PAPSS settlement adapter via partner bank (ISO 20022) |
| Reconciliation | `reconciliation-service` (CSV parser, engine) | ✅ exists | Parsers for MNO, aggregator and PAPSS/bank statements |
| Risk & fraud | `risk-service`, `risk-ml-worker` | ✅ exists | Corridor-specific rules |
| Compliance | `compliance-worker` | 🟡 partial | Sanctions screening, per-country limits, reporting exports for the licensee |
| Payouts / wallet | `sdks/node/src/resources/wallet.ts` (new) | 🟡 in progress | Merchant payout to mobile money / bank in B |
| Webhooks / notifications | `webhook-service`, `notification-service` | ✅ exists | New event types |
| Dashboard & reports | `dashboard-service`, `reporting-service` | ✅ exists | KPI dashboard: settlement time, cost per payment |
| Disputes / refunds | `dispute-service` | ✅ exists | Cross-border refund flow |
| Observability | `go-observability`, `shared-observability`, Jaeger, Prometheus | ✅ exists | KPI timestamps per leg |
| SDK | `sdks/node` | ✅ exists | Cross-border collection examples |

### 5.1 New components to build
1. **ET-network adapter** — integrate with whatever PSP/aggregator ET uses per country (to be mapped in immersion week 1).
2. **PAPSS settlement adapter** — via the partner bank's API or file interface (ISO 20022 pacs/camt messages).
3. **Liquidity & netting engine** — tracks pools per currency/country, decides local payout vs PAPSS, runs net settlement cycles.
4. **Cost ledger** — records every fee component per transaction (needed for the cost KPI).
5. **KPI dashboard** — live settlement-time and cost-per-payment vs baseline.
6. **Licensing/compliance pack** — per-country limits, KYC tiers, reporting exports for the licensee.

### 5.2 Transaction state machine (cross-border)
`CREATED → COLLECTION_PENDING → COLLECTED → FX_LOCKED → SETTLEMENT_PENDING (netted | PAPSS) → SETTLED → PAYOUT_PENDING → PAID_OUT → RECONCILED`
with `FAILED / REFUND_PENDING / REFUNDED` branches. Every transition is a ledger event with a timestamp (this produces the settlement-time KPI automatically).

---

## 6. Pilot plan

### 6.1 Choosing the pilot corridor (two countries)
Score candidates from ET's 18 countries on:
| Criterion | Why |
|---|---|
| ET mobile-money collection already live in both | Reuse existing integration |
| Both central banks connected to PAPSS with an active member bank | Needed for the bank-to-bank leg |
| A willing licensed partner in both | Regulatory route |
| Real trade/payment flow between them | Merchants with genuine demand |
| FX convertibility / fewer controls | Faster to settle; consider whether to include Ethiopia (ETB) in the first corridor or keep it for phase 2 |
| ET local-currency balances present | Enables netting demo |

Candidate corridors to evaluate (verify all facts in immersion): Ethiopia ↔ Kenya, Kenya ↔ another East African market, a West African pair such as Ghana ↔ Nigeria or a WAEMU pair (mirrors the Senegal–Mali stat in the brief).

### 6.2 First four weeks — immersion in Addis Ababa (P1–P4)
| Week | Goal | Outputs |
|---|---|---|
| **P1 · Map** | Understand ET's 18-country payment stack | Map of PSPs/aggregators/MNOs per country, contracts, settlement flows, local-currency balances; meet ET payments counterpart and treasury |
| **P2 · Baseline** | Measure today's route | Time and cost of moving $50/$200/$1,000 on the 2–3 candidate corridors (bank wire, remittance operator, mobile-money cross-border); documented baseline |
| **P3 · Decide** | Pick corridor, partner, structure | Corridor chosen; licensed partner shortlisted and engaged; PAPSS member bank identified; netting structure agreed in principle with ET treasury; first draft licensing matrix |
| **P4 · Ready** | Pilot-ready design | Sandbox integration with ET's aggregator in both countries; pilot plan; 3–5 signed merchant LOIs; risk/compliance sign-off plan; pilot readiness review |

### 6.3 Twelve-week pilot
| Weeks | Milestone |
|---|---|
| 1–2 | Partner and bank agreements signed (or sandbox MoUs); adapters to ET's aggregator, MNOs and partner bank in sandbox; merchant onboarding flow live |
| 3–4 | End-to-end sandbox transactions; reconciliation clean; compliance controls tested; go-live approval |
| 5–6 | **First live non-airline payment settled end to end** (closed group: ET-ecosystem merchants, small amounts, caps) |
| 7–9 | Scale to all pilot merchants; enable netting cycles; weekly KPI reports vs baseline |
| 10–11 | Stress cases: refunds, failed payouts, FX moves, reconciliation breaks; finalise licensing matrix with costs |
| 12 | Final report: KPIs vs baseline, unit economics, licensing path for all 18 countries, rollout plan and investment ask |

### 6.4 Pilot success targets (proposed — confirm with ET)
- ≥ 1 corridor live, both directions if possible.
- ≥ 5 non-airline merchants transacting; ≥ [N] payments settled end to end with zero unreconciled breaks.
- Median settlement time materially below baseline (target: same day; minutes when netted).
- All-in cost per $200 payment materially below baseline (target: single-digit %).
- Licensing matrix covering all 18 countries, with cost and timeline per country.

---

## 7. Licensing path (template — to be completed country by country)

| Country | ET MoMo live? | PAPSS connected? | Route (partner / own licence / sponsor bank) | Licence type needed | Regulator | Candidate partner | Est. cost | Est. time | Notes |
|---|---|---|---|---|---|---|---|---|---|
| Ethiopia | ✓ | verify | Partner (bank or licensed PSP) | Payment instrument issuer / operator | National Bank of Ethiopia | verify | | | FX controls; NBE directives |
| Kenya | ✓ | verify | Partner | PSP / money remittance | Central Bank of Kenya | verify | | | M-Pesa already an ET partner |
| … 16 more | | | | | | | | | |

Default strategy: **partner first** in every country (fastest, lowest cost), and consider own licences only in the 2–3 highest-volume markets once the volume justifies it.

---

## 8. Business model & scale-up

- **Phase 1 (pilot):** 1 corridor, ET-ecosystem merchants.
- **Phase 2 (6–12 months):** 4–6 corridors among ET's 18 countries; open to SMEs via API/SDK and plug-ins.
- **Phase 3:** All 18 countries; extend beyond ET's footprint via PAPSS reach.
- **Revenue:** merchant fees + FX spread, shared with ET and licensed partners.
- **Value to ET:** new non-ticket revenue, use of trapped/local balances, stronger loyalty programme, platform for ET Cargo/Holidays payments.

---

## 9. Competition & differentiation

| Player type | Examples | Our angle |
|---|---|---|
| Mobile-money hubs | Onafriq (ex-MFS Africa), Cellulant, Thunes | We ride ET's existing acceptance + netting of ET balances; ET brand & loyalty |
| Cross-border PSPs | Flutterwave, Paystack, Chipper Cash, Eversend | Lower cost through PAPSS local-currency settlement + netting; Ethiopian-market depth |
| MNO cross-border services | M-Pesa Global, MTN MoMo, Airtel Money, Wave | Scheme-neutral: any wallet to any wallet/bank, not just one network |
| Stablecoin rails | Yellow Card and others | Fully regulated, fiat, central-bank-backed (PAPSS) |
| PAPSS itself | — | We are the merchant-facing layer on top of PAPSS, not a competitor |
| Other KAMA applicants | Ethiopian PSPs/aggregators and fintech teams | We already have a working multi-service gateway (ledger, FX, settlement, reconciliation, risk) — evidence, not slides |

---

## 10. Risks & mitigations

| Risk | Mitigation |
|---|---|
| No licensed partner willing in pilot country | Engage 2–3 candidates during P3; pick corridor where ET already has a strong PSP |
| PAPSS integration slow (bank onboarding) | Start bank conversations in week 1; fall back to netting-only + standard bank transfer for the residual during the pilot, and measure both |
| ET treasury won't commit balances to netting | Pilot works without netting (PAPSS-only); netting is an upside |
| FX controls / convertibility (esp. ETB) | Choose first corridor outside the hardest controls; keep Ethiopia for phase 2 if needed |
| Low merchant demand in corridor | Start with ET ecosystem merchants (Cargo, Holidays, travel agents) |
| Fraud / AML exposure | Transaction caps, tiered KYC, existing risk-service rules, licensee's AML programme |
| Reconciliation breaks across 4+ parties | Reconciliation-service with parsers for every statement; daily break reports |
| Scope creep into ticketing | Explicitly excluded; non-airline merchants only |

---

## 11. Application plan (KAMA Track 1A)

### 11.1 Key facts
- **Close date:** 7 January 2027. A submitted application **cannot be withdrawn** — review carefully before you submit.
- **Scoring:** 75% double-blind committee review + 25% psychometric test (numerical, logical, situational judgement, general knowledge; single sitting; every team member within **48 hours** of submission).
- **Team:** 1–3 people. One application per cohort, one challenge per application.
- **Eligibility:** Ethiopian founders/startups; no registered company required (registered startups: Startup Proclamation No. 1396/2025 criteria).
- **Attachments:** pitch deck (PDF, ≤ 12 slides) or concept brief (PDF, ≤ 2 pages).
- **Language:** English.

### 11.2 Our timeline to submission
| Date | Task |
|---|---|
| 9–14 Dec 2026 | Finalise team (ideal: payments engineer, compliance/regulatory person, business/partnerships lead); confirm eligibility |
| 15–21 Dec | Open the apply form; copy the real S1–S7 / P1–P4 questions; draft answers from this document |
| 22–28 Dec | Build evidence: short demo video of the gateway (collect → ledger → settle → reconcile), architecture diagram, any partner/merchant support letters |
| 29 Dec – 3 Jan | Pitch deck (≤ 12 slides) or 2-page brief; peer review; practise psychometric tests |
| 4–5 Jan 2027 | Final review → **submit** (buffer before the 7 Jan deadline) |
| Within 48 h | Every team member completes the psychometric assessment |

### 11.3 How this document maps to the Venture Blueprint (S1–S7)
The exact questions are only in the apply form; the Participate page says the blueprint covers the problem, solution, target customers, market opportunity and team capability. Likely mapping:
| Blueprint topic | Use sections |
|---|---|
| Problem | §2 |
| Solution | §4, §5 |
| Target customers | §4.4 |
| Market opportunity | §2.2, §8 |
| Business model | §4.5, §8 |
| Competition | §9 |
| Team & capability | Team bios + §5 (existing platform as evidence) |
| First-four-weeks plan (P1–P4) | §6.2 |

### 11.4 Suggested 12-slide deck
1. Title + one-line pitch · 2. Problem (25.7%, slow, fragmented) · 3. Why ET's network · 4. Solution · 5. Money flow + netting · 6. Partners & licensing model · 7. Platform (what's already built) · 8. Pilot corridor & KPIs · 9. 4-week + 12-week plan · 10. Business model · 11. Competition · 12. Team & ask

---

## 12. Open questions for Ethiopian Airlines (to answer in immersion)
1. Which PSPs/aggregators and MNOs does ET use in each of the 18 countries, and do those contracts allow third-party merchants?
2. Where does ET hold local-currency balances, how much, and how are they repatriated today?
3. Is ET's bank in Ethiopia (and in pilot countries) a PAPSS participant?
4. Who is the "payments counterpart", and what decisions can they take?
5. Which ET units (Cargo, Holidays, MRO, Aviation Academy, catering) have non-ticket cross-border receivables we could pilot with?
6. What ShebaMiles mechanics are available to partners?
7. What IP and data-sharing terms apply under the programme agreement?

---

## 13. Sources
- KAMA Challenge brief EAG-03 (PDF), Ethiopian Airlines Group, Cohort 1.
- apply.kama.et/enterprises/ethiopian-airlines-group; apply.kama.et/faq; kama.et (Participate, How It Works).
- Figures quoted in the brief: GSMA 2026 ($1.4tn mobile money, sub-Saharan Africa 2025); World Bank 2025 (25.7% Senegal→Mali $200); Ethio Telecom 2026 (telebirr 60.6M); Safaricom 2026 (M-Pesa 43.7M).
- Note: KAMA pages give inconsistent ET fleet/passenger figures — verify any number before using it in the application.

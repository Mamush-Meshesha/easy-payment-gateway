# Remaining work before live cross-border payments

State on 2026-12-13. This file lists only **what the system still needs**: code, tests and infrastructure.
Contracts and licences are at the end, because some of the code waits for them.

**Where we are:** the whole flow works against simulated partners (collect, convert, settle, pay out, return,
reconcile). No real partner is certified, so no country can take a live cross-border payment.

| Priority | Meaning |
|---|---|
| **P0** | Must be done before the first real payment |
| **P1** | Must be done before a second corridor, or before higher volumes |
| **P2** | Can follow later |

Size: **S** up to 2 days, **M** up to 2 weeks, **L** more than 2 weeks. These are estimates for one developer.

---

## 1. Remaining code

### 1.1 Partner connections (the largest gap)

What the adapters in `services/provider-service/internal/integration` can do today:

| Adapter | Collect | Pay out | Refund | Ask for status | Countries |
|---|---|---|---|---|---|
| M-Pesa | yes | yes, when its initiator is set | yes, when its initiator is set | collections only | Ethiopia only |
| telebirr | yes | **no** | yes | **no** | Ethiopia |
| CBE Birr | yes | **no** | **no** | **no** | Ethiopia |
| Awash Pay, cards | **no** | **no** | **no** | **no** | none |
| Any wallet or bank outside Ethiopia | **no** | **no** | **no** | **no** | none |

| ID | Priority | Work | Done when | Size | Waits for |
|---|---|---|---|---|---|
| C1 | P0 | A collection adapter for the first foreign country. For Kenya: M-Pesa Kenya, or an aggregator | The conformance kit passes with the partner's recorded answers | M | Partner sandbox |
| C2 | P0 | Certify the Ethiopian payout rail: M-Pesa payout, or add payout to telebirr or CBE Birr | A payout and a refused payout both end correctly in the partner's sandbox | M | Partner sandbox |
| C3 | P0 | Status query for telebirr and CBE Birr. Without it, a payment whose callback is lost waits for a person | A lost callback resolves by itself | S each | Partner API documents |
| C4 | P0 | Confirm the CBE Birr callback signature; the code marks it as not confirmed (`cbebirr.go`) | A real callback is verified | S | CBE Birr |
| C5 | P1 | First aggregator adapter (plan step C3b): maps our schemes to the aggregator's operator codes | One certified scheme in each opened country | L | Owner chooses the aggregator |
| C6 | P2 | Card acquiring with real 3-D Secure | A card payment completes in the acquirer's sandbox | L | Acquirer |

### 1.2 Security

| ID | Priority | Work | Done when | Size |
|---|---|---|---|---|
| S1 | P0 | Encrypt merchants' webhook secrets. They are stored as plain text in `webhookConfig.secretHash` (`merchant-service`) | No readable secret in the database; existing ones are converted | S |
| S2 | P0 | Remove the fallback `dummy-secret-not-stored-raw` in `merchant.server.ts`. Webhooks must never be signed with a known secret | A missing secret stops the delivery and raises an alert | S |
| S3 | P0 | Remove the simulated 3-D Secure page from LIVE. `proceed` in `orchestrator.go` sends the payer to `/mock-issuer/…` without looking at the environment | A LIVE payment that needs this check is refused or held for review | S |
| S4 | P0 | Run the new CI scans for the first time (Go, secrets, images) and fix what they find | `security.yml` is green | S to M |
| S5 | P1 | Move to Prisma 7; two known holes in its command line are accepted only until 2027-03-31 | `npm-audit-exceptions.json` is empty | M |

### 1.3 Settlement and money

| ID | Priority | Work | Done when | Size | Waits for |
|---|---|---|---|---|---|
| M1 | P0 | Connect the settlement bank. The channel exchanges files through a folder; the real SFTP or API connection is missing | A test transfer and its confirmation go through the bank's test system | M | PAPSS member bank or correspondent bank |
| M2 | P0 | Column maps for real partner and bank statements | One real statement of each partner is read without breaks | S each | Sample statements |
| M3 | P1 | Payer and merchant in the same currency but different countries (for example Senegal to Côte d'Ivoire, XOF) | That corridor passes the corridor suite | M | |
| M4 | P1 | Match a return that was paid by hand with the bank statement | It is reconciled without a manual explanation | S | |
| M5 | P2 | Take refunds out of a merchant's later payouts | Decided by the owner, then built | M | Owner's decision |
| M6 | P2 | Netting between more than two countries | Three-country test | L | |

### 1.4 Product

| ID | Priority | Work | Done when | Size |
|---|---|---|---|---|
| U1 | P0 | Correct the payer translations (French, Arabic, Portuguese, Swahili, Amharic) after a native reader's review, for each language that opens | Reviewed texts are in | S |
| U2 | P1 | Translate the QR pages; they are English only | Same languages as the checkout | S |
| U3 | P2 | Payment links: the API exists, the dashboard has no page for it | A merchant can create and share a link | M |

---

## 2. Remaining infrastructure

| ID | Priority | Work | Done when | Size |
|---|---|---|---|---|
| I1 | P0 | Production environment in Terraform. Only `staging` exists | `environments/production` is applied from CI | M |
| I2 | P0 | Versioned database migrations. Go services change tables at start, and five compose jobs run `prisma db push --accept-data-loss` | Every change is a reviewed migration; nothing can drop data by itself | M |
| I3 | P0 | A larger database. Staging uses `db.t4g.micro`, about 85 connections; one copy of every service needs about 130 | `db.t4g.medium` or larger, on two zones (staging: one) | S |
| I4 | P0 | Backups kept for 30 days in LIVE (staging: 1 day) | Set, and checked by a restore (T5) | S |
| I5 | P0 | At least two copies of each service in LIVE (staging: 1), with every scheduled job checked for running twice | Killing one copy stops nothing | M |
| I6 | P0 | Real alert receiver, and monitoring in the cloud | A test alert reaches a person's phone | S |
| I7 | P0 | Terraform state in S3; secrets only in Secrets Manager | No state file or secret left in git | S |
| I8 | P1 | Rebuild and deploy the images of admin-service and notification-service with the latest changes | Both run the current code | S |

---

## 3. Remaining tests

### 3.1 Results today

| Test | Result |
|---|---|
| Go and Node service tests | Passed |
| Payment and settlement tests with the race detector | Passed |
| Load: 20 payments a second | Passed, 95% answered within 0.26 seconds |
| Chaos: partner outage and two services killed | Passed, nobody charged twice and the books balance |
| Corridors KE→ET, SN→GH, NG→KE (paid, declined, returned) | Passed: all 9 cases, and the books balance |
| Browser and accessibility | **13 of 15 passed.** Both *merchant dashboard* tests (light and dark) ran out of time |

### 3.2 Still to do

| ID | Priority | Test | Done when | Size |
|---|---|---|---|---|
| T1 | P0 | Fix the two *merchant dashboard* browser tests. They visit every merchant page within 20 seconds; find out whether only the limit is too short or a page is slow | 15 of 15 pass | S |
| T2 | P0 | Full coverage of the code that moves money. Today whole services are between 45% and 87% | Every branch tested in the files listed in 3.3 | L |
| T3 | P0 | Conformance with each real partner | Scheme is certified in the admin console | M each |
| T4 | P0 | External penetration test | No open high or critical finding | Owner |
| T5 | P0 | Restore a real cloud backup with `restore-drill.sh rds`; it has never run | Books balance after the restore, time is recorded | S |
| T6 | P0 | Load and chaos test on machines of production size, at three times the expected peak | Goals in `docs/operations/slo.md` are met | M |
| T7 | P0 | Pilot with real money, low limits and a few known payers | Every payment reconciled, no break left open | M |
| T8 | P1 | Run the corridor suite in CI, every night | It fails the night a corridor breaks | M |
| T9 | P1 | A bank that rejects, then the next route, on the running stack. Today it is tested only inside liquidity-service | It is part of the corridor suite | S |
| T10 | P1 | Load for an hour or longer, and two copies of each service at once | No growth in memory or connections, no payment handled twice | M |

### 3.3 Money code with no unit test

These functions are used by the end-to-end scripts, but no unit or service test of their own module calls them:

- **ledger-service:** the gRPC handlers `ReserveFunds`, `ReleaseReservedFunds`, `CompleteSettlement`, `PayPayable`, `GetMerchantStatement`; freezing and unfreezing accounts.
- **settlement-service:** the internal HTTP endpoints, and the clients to ledger, merchant and payment.
- **payment-service:** the settlement and liquidity gRPC handlers (`CompleteSettlement`, `ExpectSettlement`, `GetPayoutOutcomes`), the dispute terms, the reconciliation movements, and the public payment endpoints.
- **billing-service:** the consumer that turns payment events into billing.

---

## 4. Order of work

1. **Now, needs nobody else:** S1, S2, S3, T1, S4, I2, T2.
2. **Cloud:** I1, I3 to I8, then T5 and T6.
3. **When the first partners give sandbox access:** C1 to C4, M1, M2, T3.
4. **Before opening:** T4, U1, then the pilot T7 on one corridor.
5. **After the pilot:** the P1 items, then one country at a time.

## 5. What code cannot deliver

The steps above wait for these; they are the owner's:

- a licensed partner in each country, and approval for currencies under control (Ethiopia, Nigeria);
- a PAPSS member bank or a correspondent bank;
- an aggregator contract;
- a provider of lists of politically exposed persons, and the report format of each regulator;
- real prices, limits, tax rates and a second LIVE administrator;
- new values for every secret that was ever in git, and a clean history.

## 6. Ready for the first corridor when

- [ ] every P0 item above is done
- [ ] collection, payout and settlement bank are certified
- [ ] both countries are set to LIVE after their legal review
- [ ] the pilot ran for two weeks with every payment reconciled

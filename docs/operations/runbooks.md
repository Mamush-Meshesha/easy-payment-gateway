# Runbooks

One section per alert group. Each says what is wrong, what is safe, and what to do. Screens are
in the admin dashboard.

Two rules hold everywhere:

- **Never pay, refund or collect again because an answer is missing.** An `UNKNOWN` operation may
  have gone through. The gateway keeps asking with the same reference.
- **Never change money rows in the database.** Every correction has a screen, and the changes to LIVE
  money there need two administrators (Approvals).

## Rail down

`RailDown`, `RailFailing`, `CollectionSlow`, `PayoutSlow`

A partner (wallet, aggregator or bank connection) answers with errors or too slowly.

Already happening: routing moves new payments to the scheme's next rail after repeated failures
and tries the failed one again by itself. Payments under way stay with their rail.

1. *Schemes & rails*: is there a second rail for the scheme? If so, watch that the traffic moves.
2. Read the partner's status page, then call them. Give times and our references.
3. Still failing and no second rail: switch the corridor off in *Corridors & FX*. Payers then see that
   the country is not available, instead of a payment that fails.
4. After it is back: switch on, pay a small LIVE amount, and look at *Payments* for what is
   still `UNKNOWN`. Most end by themselves within minutes: the gateway asks the partner, and a payment
   the partner never received fails with nobody charged. What is left after the corridor's collect time is not asked
   about any more: look up our reference at the partner, see [Payment stuck](#payment-stuck).

Only slow, with few errors: the payer is slow to approve, or the partner's callbacks are late. Compare with
another corridor before calling.

## Payment stuck

`LegStuck`

One step of one payment is open for more than two hours.

1. *Payments*, filter *Cross-border*, oldest first. The payment page shows which of its steps is open.
2. Collection: ask the partner about the reference on the page. Do not ask the payer to pay again.
3. Settlement: see [Netting or PAPSS late](#netting-or-papss-late).
4. Payout: the merchant's destination may be wrong (the payout then fails and is tried again), or the
   partner has not answered.
5. Return: see [Return refused](#return-refused).

## Return refused

`ReturnRefused`

The merchant could not be paid, and the provider refuses to give the payer the money back (usually because
its refund period is over).

1. *Returns → Needs a person*. Ask the partner why.
2. If the partner can do it now, press *Try again*.
3. Otherwise send the payer the money by bank transfer, then enter the bank's reference. A second
   administrator approves it. Enter it only after the money has left.

## Netting or PAPSS late

`NettingLate`, `InstructionUnanswered`, `InstructionRejected`

Netting runs every hour. It leaves out payments while a bank is closed or no rate is available.

1. *Liquidity → Settlement instructions*: is there an instruction, and what did the bank say?
2. **No instruction:** look at the liquidity-service log for the reason. Usually it is no rate
   ([Rate old](#rate-old)) or a switched-off pool.
3. **OPEN:** it could not be sent. The reason is on the instruction. Check the connection to the bank
   (`SETTLEMENT_PAPSS_DIR`, `SETTLEMENT_BANK_DIR`).
4. **SENT without an answer:** call the bank with the message ID. PAPSS can take until the end of its
   window. *Do not send it another way*: the first may still settle.
5. **REJECTED:** the reason is on the instruction. The payments go into the next cycle, by the next route
   (PAPSS, then the correspondent bank). Repeated rejection with one reason (account, name, limit) needs the bank
   details corrected under *Liquidity → Bank accounts*.

Merchants are paid from the pools meanwhile, so watch [Pool low](#pool-low) during a long delay.

## Pool low

`PoolLow`, `PoolBalanceUnknown`

Payouts come from prefunded money in each country. Below its minimum a pool still pays. Empty, it stops
and payouts wait; none fail for this reason.

1. *Liquidity → Pools*: how far below, and how much is waiting?
2. Ask treasury to top it up at the partner. *Corridors & FX → Currency positions* records the purchase.
3. It falls again and again: payments run one way on this corridor. Raise the target, or switch
   netting on for the corridor.
4. **Balance unknown:** the partner does not answer balance requests. Read the balance in its portal and enter
   it on the pool. At 24 hours without a balance the pool pays nothing.

## Rate old

`RateOld`, `RateAboutToStop`

Rates come from several sources, and a pair needs enough of them in agreement. At 72 hours without a new
reading its payments are refused; nothing is converted at an old rate.

1. *Corridors & FX → Exchange rates*: one pair or all?
2. All: the sources do not answer. Check their keys and plan limits (`FASTFOREX_API_KEY`,
   `EXCHANGE_RATE_API_KEY`) and the fx-service log.
3. One: the sources disagree by more than the band (a devaluation), or one stopped giving the pair. Check the central
   bank's rate.
4. To go on meanwhile, enter a rate by hand. A second administrator must approve it within an hour.
   After a devaluation, check the corridor's spread first.

## List old

`ListOld`, `ListExpired`

A sanction list has not been read. Past its permitted age all payments that need it are refused. This is on
purpose: do not raise the permitted age to get payments going.

1. *Compliance → Screening lists*: the last error is on the list.
2. The address changed: correct it and press *Read now*.
3. The site is down: download the file from another official address, or import it by hand.
4. An unusually small list is refused as broken. Compare it with the publisher's count.

## Case waiting

`CaseWaiting`

A payment is held before collection and the payer is waiting. Open *Compliance*, oldest first. A LIVE decision
needs two people. If it cannot be decided today, refuse it: the payer can pay again later, and nothing was taken.

## Breaks

`StatementLate`, `BreakSpike`, `BreakOld`

1. *Reconciliation*: group by partner and kind.
2. **No statement:** ask the partner; it can be uploaded by hand under *Accounts and statements*.
3. **Many at once** nearly always have one cause: a statement in a changed format, a day imported twice, a new fee.
   Find that first, and do not resolve them one by one.
4. `MISSING_AT_PARTNER` on payments the partner told us had succeeded: stop the corridor and call them.
5. `AMOUNT_MISMATCH` by the same share each time is a fee: correct the partner's cost in *Pricing*.
6. A correction in the books needs a second administrator.

## Events not published

`EventsNotPublished`

Payments go on, but webhooks, liquidity and reconciliation do not hear of them, so merchants are not paid.
Nothing is lost: events wait in the database and are published in order.

1. Is Kafka up, and does its disk have room?
2. Restart payment-service if Kafka is healthy and the queue does not shrink.
3. Consumers skip an event they already have, so publishing twice is harmless.

## Webhooks given up

`WebhooksGivenUp`

Merchants' servers refused webhooks for about a day. One merchant: tell them; they can send deliveries again from *Developers →
Webhooks*. All of them: check our outgoing connection, then send again.

## Not measuring

`NotMeasuring`

The exporter cannot read the database, or is gone. Until it is back nobody is warned of anything else, so
look at *System health* and *Liquidity* by hand.

1. Is the database up? If not, see [Restore](../database/backup-and-recovery.md).
2. `docker compose -f docker-compose.monitoring.yml logs postgres-exporter`: a password or grant error
   after a migration means running `infra/monitoring/role.sql` again.

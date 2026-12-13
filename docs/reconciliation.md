# Reconciliation

`reconciliation-service` compares what our services say has moved with what the partners say has moved, every day and for every account we have at a mobile money operator, acquirer or bank.

## How it works

1. **Movements.** payment-, settlement- and liquidity-service list what ended: collections, refunds, returns, payouts and transfers between our banks. They are read every minute (`RECONCILIATION_EVERY`).
2. **Statements.** A partner with a statement API is asked once a day. For others an administrator uploads the file: CSV, MT940, camt.053 or camt.054. A partner's own CSV columns are a setting of the account, not code.
3. **Matching.** A line is compared with the movement that has one of its references. Statements may not overlap. A movement is late after `RECONCILIATION_LATE_AFTER` (24 hours), or the account's own time.
4. **Books.** Each line is booked on our account at the partner in the ledger, so that the ledger's balance is the statement's balance. Fees become partner costs, and lines nobody knows wait in suspense.
5. **Reconciled payments.** A payment is reconciled when every leg is on a statement: the collection, and for a cross-border payment also the payout and the settlement, or the return.

Made-up sample files for nine kinds of partner, with the format of each, are in [testdata/samples](../services/reconciliation-service/internal/statement/testdata/samples/README.md). Ask each partner for a real statement before its account goes LIVE.

The first statement of an account starts its reconciliation. What moved before is not compared.

## Breaks

| Kind | Meaning |
| --- | --- |
| `MISSING_AT_PARTNER` | We have it, and it is on no statement by now. |
| `UNKNOWN_HERE` | It is on the statement, and we know nothing of it. |
| `AMOUNT_MISMATCH` | Both have it, with different amounts. |
| `STATUS_MISMATCH` | The partner booked it; here it failed. |
| `DUPLICATE` | The partner booked it more than once, or took it back. |
| `BALANCE` | The closing balance is not the last one plus what is listed. |

A break closes by itself when the missing side arrives. Otherwise an administrator decides, with a reason:

- `ACCEPT`: it is explained, or the partner puts it right. Nothing is booked.
- `COST`: the difference is our loss or gain. It is booked, so two administrators are needed.
- `FLOAT`: we moved our own money. It is booked, and needs two as well.

## Proof

The page "Proof" counts the payments of each day and corridor: how many are reconciled, how many of them without any break, and how many have an open one.

## Settings

| Variable | Default | |
| --- | --- | --- |
| `RECONCILIATION_EVERY` | `1m` | how often movements are read and unfinished work is tried again |
| `RECONCILIATION_LATE_AFTER` | `24h` | when a movement is missing; accounts can have their own |

Check it on a running stack with `node scripts/tests/17-reconciliation.mjs`.

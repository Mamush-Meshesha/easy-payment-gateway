# Backup and Recovery Strategy

Financial system databases must survive complete availability zone failures, bad migrations, and accidental data corruption.

## 1. Automated Backups (RPO and RTO)
- **RPO (Recovery Point Objective)**: 5 Minutes (Max data loss window).
- **RTO (Recovery Time Objective)**: 1 Hour (Max time to restore service).
- **Mechanism**: PostgreSQL Point-In-Time-Recovery (PITR) via Write-Ahead-Logs (WAL) shipped continuously to S3.
- **Full Snapshots**: Taken daily at 00:00 UTC.

## 2. Cross-Region Replication
- For critical databases (`ledger_db`, `payment_db`), read replicas will be provisioned in a secondary availability zone or region. 
- In the event of a catastrophic primary region failure, the replica will be promoted to primary.

## 3. Recovery Scenarios

### Scenario A: Accidental Data Deletion (Bad Migration)
- Identify the exact timestamp before the bad migration.
- Spin up a new RDS/PostgreSQL instance and perform PITR to that exact timestamp.
- Extract the deleted/corrupted records.
- Manually apply a compensating patch to the production database. (DO NOT simply overwrite production if new transactions have occurred since).

### Scenario B: Database Instance Crash
- RDS Multi-AZ automatically fails over to the standby instance within 60-120 seconds.
- Application layer handles this via retry logic for idempotent operations and connection pool reconnections.

### Scenario C: Uncommitted Transactions during Crash
- Any transaction not committed when the database crashes is rolled back. 
- The client receives an error/timeout.
- Client retries safely using the database-backed `idempotency_keys` table.

## 4. Restore drill (every month)

A backup nobody has restored is a hope. `scripts/ops/restore-drill.sh` restores one next to the real
database, checks it with [restore-checks.sql](../../scripts/ops/restore-checks.sql), reports the time it took and
the age of the newest payment, and removes it. It only reads the real database.

```sh
# RDS: point-in-time recovery, the way a real recovery would go
PGUSER=... PGPASSWORD=... PGDATABASE=payment_gateway scripts/ops/restore-drill.sh rds payment-gateway-production-postgres
# to a moment in the past, as after a bad migration
scripts/ops/restore-drill.sh rds payment-gateway-production-postgres 2026-12-13T09:30:00Z
# any PostgreSQL: from a dump
DATABASE_URL=postgresql://... scripts/ops/restore-drill.sh dump
```

The checks: every ledger entry balances and has its lines and accounts, every paid payment is in the ledger, every
leg has its payment, all indexes are valid. One `WRONG` fails the drill.

Run it from a scheduled job inside the VPC in the first week of each month, and record it here. Longer than 1 hour or data
older than 5 minutes misses the targets of section 1.

| Date | Mode | Time | Age of the data | Result |
|---|---|---|---|---|
| 2026-12-13 | dump, development (76 MB) | 13 s | at the moment of the dump | passed |

The RDS mode has not been run yet: it needs the production account. Point-in-time recovery also
needs `rds_backup_retention_period` of at least 7 days (30 for LIVE); staging keeps fewer.

## 5. After a restore

1. Stop the workers (payment-service, settlement-service, liquidity-service) before the restored database takes over.
2. Payments of the lost minutes exist at the partners but not here. Read the partners' statements of that day in
   *Reconciliation*: they appear as `UNKNOWN_HERE`. Do not start payouts before they are settled.
3. Publish the events again (next section), then start the workers.

## 6. Publishing events again

Every payment event stays in `payment_outbox_events` after it was published, so consumers can be fed again from
the database at any time. Kafka keeps its own copy for 14 days for a consumer that has fallen behind.

```sql
-- As an administrator, for a time range. payment-service publishes them in order within seconds.
UPDATE payment_outbox_events SET status = 'PENDING' WHERE created_at BETWEEN '2026-12-13 09:00+00' AND '2026-12-13 10:00+00';
```

Consumers know events by their ID and ignore those they have, so an overlap is harmless.

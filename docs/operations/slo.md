# Service targets

What we promise for every corridor, and what wakes somebody when we miss it. The numbers are
proposals until the airline and each partner have agreed to them. They live in
[alerts.yml](../../infra/prometheus/alerts.yml); change them there and here together.

| What | Target (LIVE) | Alert |
|---|---|---|
| Collection: the payer's approval is known | 95% within 5 minutes | `CollectionSlow` |
| Netting: a payment is in a netting cycle | within 2 hours of being covered (the cycle runs every hour) | `NettingLate` |
| Settlement instruction: the bank has answered | within 4 hours of the bank being open | `InstructionUnanswered` |
| Payout: the merchant is paid | 95% within 15 minutes of settlement | `PayoutSlow` |
| No leg is forgotten | none open for more than 2 hours | `LegStuck` |
| Rail | fewer than 10% of its calls fail | `RailFailing`, `RailDown` |
| Returns | no payer waits for a refund a provider refuses | `ReturnRefused` |
| Pools | never below their minimum | `PoolLow` |
| Rates | a new reading every 24 hours; payments stop at 72 | `RateOld`, `RateAboutToStop` |
| Sanction lists | read again at half their permitted age | `ListOld`, `ListExpired` |
| Held payments | a decision within 4 hours | `CaseWaiting` |
| Reconciliation | statements on time; differences closed within 3 days | `StatementLate`, `BreakSpike`, `BreakOld` |
| Events | published within 5 minutes | `EventsNotPublished` |

Time a bank or scheme is closed does not count: those legs have an expected time.

A **page** means money or payers are waiting now. It is sent at once and repeated every hour. A
**ticket** can wait for working hours. Every alert names its [runbook](runbooks.md).

## How it is measured

`postgres-exporter` runs the queries of [queries.yml](../../infra/monitoring/queries.yml) once a
minute as the database user `monitoring`. That user reads only the columns named in
[role.sql](../../infra/monitoring/role.sql): no names, phone numbers or references. Prometheus
keeps 90 days and checks the alerts. Grafana shows each corridor and rail.

## Set it up

```sh
openssl rand -hex 24 > monitoring-password
psql "$ADMIN_DATABASE_URL" -v password="$(cat monitoring-password)" -f infra/monitoring/role.sql

export MONITORING_PASSWORD_FILE=... ALERT_WEBHOOK_FILE=... GRAFANA_PASSWORD_FILE=...   # files with one line each
make monitoring      # Grafana on 127.0.0.1:3030, Prometheus on :9090, Alertmanager on :9093
make test-alerts     # after changing a rule
```

`ALERT_WEBHOOK_FILE` holds the address of whatever reaches the person on call. For another
kind of receiver (email, PagerDuty), change `receivers` in
[alertmanager.yml](../../infra/monitoring/alertmanager.yml). `MONITORING_DATABASE` points the exporter
at another database, e.g. `host:5432/payment_gateway?sslmode=require`; use a read replica in LIVE.

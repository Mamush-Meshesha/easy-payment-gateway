# Capacity: how much the system takes, and what limits it

Numbers here were measured, with the script named beside them. They were taken on one developer machine where
every service, PostgreSQL and Kafka share the same processors, with SANDBOX partners. They are **not** a promise about
the production size: repeat them on staging before the first LIVE corridor.

## Measured (2026-12-13, `scripts/tests/18-load-chaos.mjs`)

| Run | Answered within (half / 95%) | Result |
|---|---|---|
| 20 payments a second, 30 s, before the limits below | 2,560 / 7,713 ms | 251 server errors; 191 payments never started |
| 20 payments a second, 30 s, after | 97 / 255 ms | every payment came to its right end; books balance |
| 20 payments a second, 90 s, while the partners hang for 20 s, payment-service is killed and liquidity-service is killed | 211 / 5,086 ms | 1,194 paid, 606 failed (307 of them never reached the partner); nobody charged twice or for nothing; books balance; all ended within 6 minutes |

Payouts go out about 1,100 a minute from one copy of settlement-service, four at a time, so a partner that hangs does not
hold up the other countries. At 20 payments a second it just keeps up with what is collected: add a copy, or raise the number
together with `DB_MAX_CONNS`, before a corridor gets busier than that.

20 a second is about 1.7 million payments a day. The expected peak per corridor has to come from the pilot partner's
volumes; the target is three times that peak (`LOAD_PER_SECOND`, `LOAD_SECONDS`).

## Database connections

All services share one PostgreSQL. The rule: **for every service, copies × its limit, added up, stays below 80% of
`max_connections`**. The rest is for migrations, backups, monitoring and a person in an emergency.

| Service | Limit for each copy | Where |
|---|---|---|
| Go services | 5 | `packages/go-observability/dbpool.go`, or `DB_MAX_CONNS` |
| payment-service | 15 | `DB_MAX_CONNS` |
| Node services (Prisma) | 2 × processors + 1 | `connection_limit` in `DATABASE_URL` |

- One copy of each needs about 130. `docker-compose.yml` sets `max_connections=200`.
- On RDS the number follows the memory of the instance. The staging size `db.t4g.micro` (1 GB) allows about 85: **too few**
  for all services. Use `db.t4g.medium` or larger, or put RDS Proxy in between.
- Use is shown at `/metrics` as `go_sql_in_use_connections` and `go_sql_wait_count_total`. A wait count that keeps rising means the limit is
  the bottleneck: raise it together with `max_connections`.

## When a partner does not answer

| What happened | What the gateway does |
|---|---|
| The answer is lost | `UNKNOWN`; after `STATUS_QUERY_AFTER` it asks the partner, by the partner's reference or by ours |
| The partner says it never got the request | Failed after 5 minutes, when no request can be on its way any more. Nobody was charged |
| The service stopped before it asked a partner | Failed after 5 minutes |
| The partner cannot look up our reference | Stays `UNKNOWN` until the corridor's collect time ends, then a person decides ([runbooks](runbooks.md)) |

The last row is true for M-Pesa payment prompts: Safaricom finds them only by its own number. A partner that cannot look up
our reference should not be certified for a busy corridor without callbacks that work.

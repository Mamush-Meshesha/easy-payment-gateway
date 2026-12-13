# Conformance kit

A rail takes LIVE money only after it passes this kit. The kit runs the
production adapter against the partner's answers, replayed from `cases/` by a
local server. It calls no partner and reads no environment variables.

- `go test ./internal/conformance` runs every case in CI. Any failing check fails the build.
- `POST /api/v1/admin/schemes/<scheme>/<currency>/certify` with `{"rail", "reason"}` (super admin)
  runs it on the deployed build and stores the outcome on the scheme.

A rail is certified when every check of every capability it has in the scheme
catalog passes on a **recorded** case. A case written from documentation
(`"recordedAt": ""`) is a regression test only. Our own sandboxes are never certified.

## Recording a case

Capture the exchange from the partner's sandbox, then edit `cases/<scheme>.json`:

| Field | Meaning |
|---|---|
| `recordedAt` | date of the capture; this is what makes the case count |
| `ref` | our payment, payout or refund ID used in the capture (default: the kit's own) |
| `amount` | minor units |
| `msisdn`, `name` | payer or payee |
| `http[]` | each request `path` and the partner's `status` and `body`; `money: true` marks the request that moves the money; `expect` lists text the request must contain. A path listed twice answers in that order |
| `callback` | the notification: `headers`, `body`, and `paidAmount` as written in the body. Leave `sign` out for a capture: it carries the partner's signature |
| `result` | the posted outcome of a payout or refund |

`{{ref}}` and `{{refCompact}}` (no dashes) stand for our reference. In `config`,
`{{base}}` is the local server, `{{publicKey}}` and `{{privateKey}}` a test key pair.

Write a `body` as a JSON string when its signature covers the exact bytes.

Put only **sandbox** keys in `config`, never live ones, and remove personal data
(real names, real phone numbers) from captures.

Timeouts, server errors, an unreachable partner, late callbacks, forged callbacks
and wrong amounts need no case of their own: the kit derives them from the
success case.

A new check belongs in `checks.go`; a new scheme needs only a case file.

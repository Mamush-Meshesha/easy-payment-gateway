# Cross-border payments: quickstart

Collect a payment in your customer's currency, through their local provider, and
be settled in yours. For example: a customer in Kenya pays 1,000.00 KES by M-Pesa,
and you are credited in ETB at a rate locked before the customer pays.

All amounts are integers in **minor units** (1,000.00 KES = `100000`).
All requests use your API key in the `X-API-Key` header. A `sk_test_` key works in
TEST mode, where no real money moves. A `sk_live_` key moves real money.

## Before you start

1. **Enable the corridor.** Each country-to-country route (e.g. KE → ET) is enabled
   per merchant by the gateway's operations team. Until it is, payments on that route
   fail with `reason: "no corridor available for this payment: ..."`.
2. **Set a payout destination** for each settlement currency you hold. Signed in to
   the dashboard API as the account owner (bearer token, not the API key), call:

   ```http
   PUT /api/v1/merchants/{merchantId}/payout-destinations/ETB
   Authorization: Bearer <dashboard token>
   Content-Type: application/json

   { "country": "ET", "method": "MOBILE_MONEY", "providerCode": "telebirr",
     "accountRef": "251911223344", "accountName": "Example Trading PLC" }
   ```

   Only mobile-money destinations are supported today. Without a destination for a
   currency, payouts in that currency are not made.
3. **Configure a webhook endpoint.** A cross-border payment usually finishes after the
   customer approves it on their phone, so you learn the final result by webhook.

## The quick way: send the customer to the hosted checkout

Say what you want to be paid, in your currency. The customer picks their country and
wallet on our page, sees the price in their currency, and pays on their phone. The page
asks for the payer details a country's law wants, so you do not have to.

```http
POST /api/v1/checkout/sessions
X-API-Key: sk_test_...
Idempotency-Key: ticket-302
Content-Type: application/json

{ "amount": 1250000, "currency": "ETB", "merchantReference": "TICKET-302",
  "returnUrl": "https://shop.example.com/thanks", "cancelUrl": "https://shop.example.com/cart" }
```

```json
{ "id": "01a2…", "url": "https://pay.example.com/checkout/s/01a2…", "expiresAt": "2026-12-13T10:30:00Z" }
```

Redirect the customer to `url`, then wait for the webhook (step 3 below). A declined
payment can be tried again on the same page until `expiresAt`; a checkout is paid once.

The rest of this page builds your own payment page instead.

## 1. Quote the payment (optional)

```http
POST /api/v1/quotes
X-API-Key: sk_test_...
Content-Type: application/json

{ "amount": 100000, "currency": "KES", "payerCountry": "KE", "settlementCurrency": "ETB" }
```

```json
{
  "quoteId": "0193b2c4-5d6e-7f80-9a1b-2c3d4e5f6071",
  "payerAmount": 100000,
  "payerCurrency": "KES",
  "merchantAmount": 92625,
  "merchantCurrency": "ETB",
  "fee": 2500,
  "fxRate": "0.95",
  "fxMargin": 500,
  "corridorId": "6f1c2a1e-8d4b-5f7a-9c1e-2b5d7a9e0f13",
  "expiresAt": "2026-12-09T10:15:00Z"
}
```

`merchantAmount` is what you are credited, after the `fee` (in the payer's currency)
and at `fxRate`. `fxMargin` is already part of the rate. `fxPivot` is there when no
direct rate exists and names the currency the pair was priced through. Some countries
want their official rate shown to the payer: `officialRates` then holds it. Show it next
to `fxRate`; it does not change the price. These terms hold until
`expiresAt`, for one payment. If you skip the quote, the payment is priced the same
way when it is created.

A quote is refused with `422` and an `error` code: `corridor_unavailable`,
`method_not_available`, `price_unavailable`, `amount_too_small`,
`fx_quote_unavailable` or `cross_border_unavailable`.

## 2. Create the payment

```http
POST /api/v1/payments
X-API-Key: sk_test_...
Idempotency-Key: order-12346
Content-Type: application/json

{
  "merchantReference": "order-12346",
  "amount": 100000,
  "currency": "KES",
  "payerCountry": "KE",
  "payerPhone": "254712345678",
  "settlementCurrency": "ETB",
  "quoteId": "0193b2c4-5d6e-7f80-9a1b-2c3d4e5f6071"
}
```

- `settlementCurrency` makes the payment cross-border. Do not send `paymentMethod`
  or `providerId`: the gateway picks the provider for the corridor.
- `payerCountry` (ISO 3166-1 alpha-2) is required.
- `quoteId` is optional. With it, the amount, currencies and country must be exactly
  the quote's.
- `payerPhone` is required for push-to-phone methods such as M-Pesa.
- **Reuse the same `Idempotency-Key` when you retry.** A retry with the same key and
  body returns the original payment and never charges twice.

| HTTP | Body `status` | Meaning |
|---|---|---|
| `202` | `PENDING`, `PROCESSING` or `UNKNOWN` | The customer is approving on their phone. Wait for the webhook. |
| `202` | `IN_REVIEW` | Held for a compliance check. Nothing is collected yet. Wait for the webhook. |
| `200` | `SUCCEEDED` | Collected. You are credited `settlementAmount` of `settlementCurrency`. |
| `422` | `FAILED` | Declined or not allowed. `reason` says why. |
| `422` | (none; has `error: quote_invalid` or `quote_mismatch`) | The quote expired, was used, or differs from the payment. Quote again. Nothing was created. |
| `422` | `FAILED`, with `code: payer_details_required` | The law asks who pays. Ask the customer for the fields in `missing` (e.g. `payer.name`) and pay again with a new `Idempotency-Key` and `"payer": { "name": "...", "birthDate": "1990-04-21" }`. Nothing was charged. |
| `422` | `FAILED`, with `code: limit_exceeded` | More than the country's rules allow. Nothing was charged. |
| `422` | (none; has `error: cross_border_unavailable`) | Cross-border is not available right now. Nothing was created. |
| `400` | (none; has `error: validation_failed`) | Fix the request, e.g. a missing `payerCountry`. |

```json
{
  "id": "550e8400-e29b-41d4-a716-446655440000",
  "status": "PENDING",
  "settlementCurrency": "ETB",
  "settlementAmount": 95000,
  "fxRate": "0.95"
}
```

`settlementAmount` is what you are credited, before the gateway's fee.

An `UNKNOWN` status means the provider has not confirmed the outcome yet. Do not
ship the order or ask the customer to pay again. The gateway keeps checking with the
provider and sends a webhook when the status is final.

## 3. Handle the webhook

Every status change is POSTed to your endpoint for the payment's environment:

```json
{
  "eventId": "8f14e45f-ceea-467f-a8f5-0c5d2f6a0f2c",
  "eventType": "payment.status.changed",
  "eventVersion": 1,
  "paymentId": "550e8400-e29b-41d4-a716-446655440000",
  "merchantReference": "order-12346",
  "status": "SUCCEEDED",
  "amount": 100000,
  "currency": "KES",
  "occurredAt": "2026-12-09T10:02:11Z",
  "settlementCurrency": "ETB",
  "settlementAmount": 95000,
  "fxRate": "0.95"
}
```

1. Verify `X-Webhook-Signature` against the **raw** request body before parsing it.
   The header is `t=<unix seconds>,v1=<hex HMAC-SHA256 of "<t>.<body>", keyed with your webhook secret>`.
   While you rotate your secret it holds two `v1=` entries, and either may match.
   Reject a `t` more than 5 minutes from now: that stops replays. The SDK does both checks.
2. Process each `eventId` once. Retries repeat it, and it is also sent as `X-Webhook-Id`.
3. Reply with a `2xx` quickly. Anything else is retried.

Fulfil the order only on `eventType: "payment.status.changed"` with `status: "SUCCEEDED"`.

The other events follow the money on its way to you. Their `status` is always
`SUCCEEDED`, so look at `eventType` first. They also carry `settlementStatus` and
`merchantAmount` (what you get, after the fee).

| `eventType` | `settlementStatus` | Meaning |
|---|---|---|
| `payment.collected` | `PENDING` | The payer's money is in |
| `payment.fx_booked` | `PENDING` | It was converted at the agreed rate |
| `payment.settled` | `SETTLED` | It is in your country |
| `payment.paid_out` | `PAID_OUT` | It was paid to your payout destination |
| `payment.payout_failed` | `FAILED` | A payout failed. Check your payout destination; it is tried again when you change it, and at intervals set for the corridor |
| `payment.returned` | `RETURNED` | You could not be paid in time and the payer got the full amount back. Do not deliver the order |

`quote.expired` says that a quote ended without a payment. It has a `quoteId` and no
`paymentId` or `status`.

If a webhook is late, ask: `GET /api/v1/payments/{id}` with your API key returns the payment
with its `status` and `settlementStatus`.

Events can arrive out of order: `occurredAt` says when each one happened. Ignore event
types you do not know; more may be added.

## 4. Get paid out

Each cross-border payment is paid out on its own, without a request from you, to
your payout destination for the settlement currency. `paymentId` on the payout says
which payment it is. If you have no destination for that currency, the money waits
in your balance until you add one.

To list your payouts:

```http
GET /api/v1/payouts?limit=20&offset=0
X-API-Key: sk_live_...
```

```json
{
  "object": "list",
  "data": [
    {
      "id": "6f1c...",
      "status": "COMPLETED",
      "amount": 950000,
      "currency": "ETB",
      "destination": { "method": "MOBILE_MONEY", "country": "ET", "provider": "telebirr", "account": "********3344" },
      "providerReference": "PO12345",
      "createdAt": "2026-12-09T00:00:05Z",
      "updatedAt": "2026-12-09T00:01:40Z"
    }
  ],
  "total": 1,
  "limit": 20,
  "offset": 0
}
```

`COMPLETED` means the provider confirmed the transfer. `RELEASED` means it failed
and the money is back in your balance. `PROCESSING` and `UNKNOWN` resolve on their own.

## With the Node.js SDK

```typescript
import { PaymentGateway, PaymentFailedError } from 'easypay-node-sdk-uni';

const gateway = new PaymentGateway(process.env.GATEWAY_API_KEY!, { baseUrl: 'https://pay.example.com/api/v1' });

const quote = await gateway.quotes.create({ amount: 100000, currency: 'KES', payerCountry: 'KE', settlementCurrency: 'ETB' });

try {
  const payment = await gateway.payments.create({
    merchantReference: 'order-12346',
    amount: 100000,
    currency: 'KES',
    payerCountry: 'KE',
    payerPhone: '254712345678',
    settlementCurrency: 'ETB',
    quoteId: quote.quoteId,
  }, 'order-12346');
  console.log(payment.status, payment.settlementAmount);
} catch (err) {
  if (err instanceof PaymentFailedError) {
    console.log('Declined:', err.payment.id, err.payment.reason);
  } else {
    throw err; // e.g. network error: retry with the same idempotency key
  }
}

// In your webhook handler (raw body):
gateway.webhooks.verifySignature(rawBody, req.headers['x-webhook-signature'], process.env.WEBHOOK_SECRET!);

const payouts = await gateway.payouts.list({ limit: 20 });
```

Full reference: `GET /api-docs` on the API, or [openapi.yaml](openapi.yaml).

## Refunds

`POST /api/v1/payments/{id}/refund` works for cross-border payments that are paid out
to you. `amount` is in the currency the payer paid in, and the payer gets exactly that.
It is paid for from your balance in the settlement currency, at the rate of the moment:
the response says how much (`merchantAmount`, `merchantCurrency`, `fxRate`). Send
`maxMerchantAmount` to refuse a refund that costs more than you expect. A refund your
balance does not cover is refused (`422`), and so is one before the payout.

## Test every country

With an `sk_test_` key every wallet in the country list is simulated. The last digit of
`payerPhone` picks the outcome of a cross-border payment (a payment inside your own country always succeeds):

| Last digit | What happens |
|---|---|
| `0` | Declined |
| `7` | Declined: not enough money |
| `9` | Never answers; the payment ends as failed when its time is up |
| `6` | Pays after a minute |
| `5` | The answer is lost (`UNKNOWN`), but the payment goes through |
| `4` | Pays, but refuses a later refund |
| any other | Pays |

The number must be valid in the payer's country. The result is not in the first answer: it
comes by webhook, within a few minutes, as it does in LIVE.

## Not available yet

- Payouts to bank accounts. Only mobile money is supported today.

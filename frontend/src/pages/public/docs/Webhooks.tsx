import { C, Code, DocSection, DocsPage } from '@/components/public/DocsPage';

const PAYLOAD = `{
  "eventId": "6f1c…",
  "eventType": "payment.status.changed",
  "eventVersion": 1,
  "paymentId": "01a2…",
  "merchantReference": "order-1001",
  "status": "SUCCEEDED",
  "amount": 5000,
  "currency": "ETB",
  "occurredAt": "2026-12-11T09:30:00Z"
}`;

const SETTLEMENT_EVENTS = [
  ['payment.collected', 'the payer’s money is in.'],
  ['payment.fx_booked', 'it was converted at the agreed rate.'],
  ['payment.settled', 'it is in your country.'],
  ['payment.paid_out', 'it was paid to your payout destination.'],
  ['payment.payout_failed', 'a payout failed, so check your payout destination.'],
  ['payment.returned', 'the payer got the money back in full, so do not deliver the order.'],
  ['quote.expired', 'a quote ended without a payment. It has a quoteId instead of a paymentId.'],
];

const VERIFY = `import crypto from 'node:crypto';

const TOLERANCE_SECONDS = 300; // reject older deliveries: replays

// rawBody: the request body exactly as received (a Buffer), before JSON parsing.
function verify(rawBody, header, secret) {
  const parts = header.split(',').map((part) => part.trim());
  const t = parts.find((part) => part.startsWith('t='))?.slice(2);
  if (!/^\\d+$/.test(t ?? '')) return false;
  if (Math.abs(Date.now() / 1000 - Number(t)) > TOLERANCE_SECONDS) return false;

  const expected = crypto.createHmac('sha256', secret)
    .update(t + '.').update(rawBody).digest('hex');
  return parts
    .filter((part) => part.startsWith('v1='))
    .map((part) => part.slice(3))
    .some((sig) => sig.length === expected.length &&
      crypto.timingSafeEqual(Buffer.from(sig), Buffer.from(expected)));
}`;

export default function Webhooks() {
  return (
    <DocsPage title="Webhooks" lead="Signed events tell your server when a payment changes.">
      <DocSection title="Events">
        <p>
          Add an endpoint under <strong>Developers → Webhooks</strong>, separately for test and live. Each change of a payment’s status is sent as a{' '}
          <C>payment.status.changed</C> event:
        </p>
        <Code label="Body">{PAYLOAD}</Code>
        <p>
          Cross-border payments also carry <C>settlementCurrency</C>, <C>settlementAmount</C> and <C>fxRate</C>.
        </p>
        <p>
          More events follow a cross-border payment’s way to you. Their <C>status</C> is always <C>SUCCEEDED</C>, so look at <C>eventType</C> first. They may
          arrive out of order; <C>occurredAt</C> says when each one happened.
        </p>
        <ul className="list-disc space-y-1 pl-5">
          {SETTLEMENT_EVENTS.map(([type, meaning]) => (
            <li key={type}>
              <C>{type}</C>: {meaning}
            </li>
          ))}
        </ul>
      </DocSection>
      <DocSection title="Headers">
        <ul className="list-disc space-y-1 pl-5">
          <li>
            <C>X-Webhook-Id</C>: the delivery id. Use it to ignore a delivery you have already processed.
          </li>
          <li>
            <C>X-Webhook-Timestamp</C>: when it was sent, in Unix seconds.
          </li>
          <li>
            <C>X-Webhook-Signature</C>: <C>t=</C> (the same Unix seconds) and <C>v1=</C>, the hex HMAC-SHA256 of <C>{'<t>.<raw body>'}</C> with your
            signing secret. While you rotate the secret it holds two <C>v1</C> entries; accept either. Reject a timestamp more than 5 minutes from now, so an
            old delivery cannot be replayed.
          </li>
        </ul>
        <Code label="Verify (Node.js)">{VERIFY}</Code>
      </DocSection>
      <DocSection title="Retries">
        <p>
          Answer with any 2xx status. Otherwise the delivery is retried up to 10 times, waiting 10 seconds and doubling each time (at most an hour between tries).
          After that it is marked failed; you can see every delivery in the dashboard.
        </p>
      </DocSection>
    </DocsPage>
  );
}

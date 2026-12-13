import { C, DocSection, DocsPage } from '@/components/public/DocsPage';
import { cn } from '@/lib/utils';

const ENDPOINTS = [
  { method: 'POST', path: '/checkout/sessions', what: 'Make a hosted checkout and get its url. Needs Idempotency-Key.' },
  { method: 'POST', path: '/payments', what: 'Create a payment. Needs Idempotency-Key.' },
  { method: 'GET', path: '/payments/{id}', what: 'Get a payment, e.g. when a webhook is late.' },
  { method: 'POST', path: '/payments/{id}/refund', what: 'Refund all or part of a SUCCEEDED payment. Needs Idempotency-Key.' },
  { method: 'POST', path: '/quotes', what: 'Price a payment: fee, exchange rate and what you are credited, fixed until it expires.' },
  { method: 'GET', path: '/fx/quote', what: 'Quote and lock an exchange rate for a cross-border payment.' },
  { method: 'GET', path: '/payouts', what: 'List what was paid out to you.' },
  { method: 'GET', path: '/balance', what: 'Your balance in each currency.' },
];

const STATUSES = [
  ['PENDING, PROCESSING', 'the payer is approving on their phone.'],
  ['UNKNOWN', 'the wallet has not confirmed the outcome. We keep asking; do not charge again.'],
  ['IN_REVIEW', 'held for a compliance check. Nothing is collected yet.'],
  ['SUCCEEDED', 'paid. Fulfil the order.'],
  ['FAILED, CANCELLED, EXPIRED', 'not paid.'],
];

const REFUSALS = [
  ['payer_details_required', 'the law of a country asks who pays. Ask for the fields in missing and pay again with them as payer.'],
  ['limit_exceeded', 'more than the rules of a country allow.'],
  ['corridor_unavailable', 'your account cannot take payments from that country.'],
  ['method_not_enabled', 'the wallet is switched off for your account.'],
  ['price_unavailable', 'no price is agreed for this payment.'],
  ['quote_invalid, quote_mismatch', 'the quote has ended or is for another payment. Quote again.'],
];

const FIELDS = [
  { name: 'merchantReference', type: 'string', req: true, what: 'Your order or invoice id.' },
  { name: 'amount', type: 'integer', req: true, what: 'Minor units of currency, e.g. 5000 = ETB 50.00.' },
  { name: 'currency', type: 'string', req: true, what: 'ISO 4217 code in capitals, e.g. ETB.' },
  { name: 'paymentMethod', type: 'string', req: false, what: 'TELEBIRR, MPESA or CBE_BIRR (domestic payments).' },
  { name: 'payerPhone', type: 'string', req: false, what: 'The payer’s wallet number with country code.' },
  { name: 'payerCountry', type: 'string', req: false, what: 'ISO 3166 code; required for cross-border payments.' },
  { name: 'payer', type: 'object', req: false, what: 'Who pays: name, birthDate, address, idNumber. Send what payer_details_required asks for.' },
  { name: 'settlementCurrency', type: 'string', req: false, what: 'The currency you are settled in (cross-border).' },
  { name: 'quoteId', type: 'string', req: false, what: 'A quote from /quotes; the payment must have exactly its terms.' },
  { name: 'fxLockId', type: 'string', req: false, what: 'A rate from /fx/quote; without it the current rate is locked.' },
];

function Meanings({ of }: { of: string[][] }) {
  return (
    <ul className="list-disc space-y-1 pl-5">
      {of.map(([code, meaning]) => (
        <li key={code}>
          <C>{code}</C>: {meaning}
        </li>
      ))}
    </ul>
  );
}

export default function ApiReference() {
  return (
    <DocsPage title="API reference" lead="A JSON REST API. All amounts are integers in minor units.">
      <DocSection title="Requests">
        <p>
          Base URL: <C>https://&lt;your-gateway&gt;/api/v1</C>. Authenticate with your secret key in the <C>X-API-Key</C> header. Test keys (<C>sk_test_</C>) only
          see test data; live keys (<C>sk_live_</C>) only live data.
        </p>
        <p>
          Errors return a non-2xx status and <C>{'{ "error": "code", "message": "…", "reference": "…" }'}</C>. Quote the reference when you contact support.
        </p>
      </DocSection>
      <DocSection title="Endpoints">
        <div className="overflow-x-auto rounded-xl border bg-card">
          <table className="w-full min-w-[34rem] text-left text-sm">
            <thead className="bg-muted/50 text-foreground">
              <tr>
                <th className="p-3 font-medium">Method</th>
                <th className="p-3 font-medium">Path</th>
                <th className="p-3 font-medium">Purpose</th>
              </tr>
            </thead>
            <tbody className="divide-y">
              {ENDPOINTS.map((e) => (
                <tr key={e.path}>
                  <td className="p-3">
                    <span className={cn('rounded-md px-1.5 py-0.5 font-mono text-xs font-semibold', e.method === 'GET' ? 'bg-info/10 text-info' : 'bg-success/10 text-success')}>{e.method}</span>
                  </td>
                  <td className="p-3 font-mono text-xs whitespace-nowrap text-foreground">{e.path}</td>
                  <td className="p-3">{e.what}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </DocSection>
      <DocSection title="Create a payment: body">
        <div className="overflow-x-auto rounded-xl border bg-card">
          <table className="w-full min-w-[34rem] text-left text-sm">
            <thead className="bg-muted/50 text-foreground">
              <tr>
                <th className="p-3 font-medium">Field</th>
                <th className="p-3 font-medium">Type</th>
                <th className="p-3 font-medium">Description</th>
              </tr>
            </thead>
            <tbody className="divide-y">
              {FIELDS.map((f) => (
                <tr key={f.name}>
                  <td className="p-3 font-mono text-xs whitespace-nowrap text-foreground">
                    {f.name}
                    {f.req && <span className="ml-1 font-sans text-destructive">required</span>}
                  </td>
                  <td className="p-3 font-mono text-xs">{f.type}</td>
                  <td className="p-3">{f.what}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
        <p>
          The response has the payment <C>id</C> and <C>status</C> (<C>PENDING</C> until the payer approves), a <C>checkout_url</C> when the wallet needs its own
          page, and for cross-border payments <C>settlementCurrency</C>, <C>settlementAmount</C> and <C>fxRate</C>.
        </p>
      </DocSection>
      <DocSection title="Payment status">
        <Meanings of={STATUSES} />
      </DocSection>
      <DocSection title="Refusals">
        <p>These come with status 422, and nothing is charged. They are in <C>error</C>, or in <C>code</C> when a payment was made and is <C>FAILED</C>; it then also has a <C>reason</C>.</p>
        <Meanings of={REFUSALS} />
      </DocSection>
    </DocsPage>
  );
}

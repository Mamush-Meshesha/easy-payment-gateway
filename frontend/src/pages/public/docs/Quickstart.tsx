import { Link } from 'react-router-dom';
import { C, Code, DocSection, DocsPage } from '@/components/public/DocsPage';

const CREATE = `curl https://<your-gateway>/api/v1/checkout/sessions \\
  -H "X-API-Key: sk_test_..." \\
  -H "Idempotency-Key: order-1001" \\
  -H "Content-Type: application/json" \\
  -d '{
    "merchantReference": "order-1001",
    "amount": 1250000,
    "currency": "ETB",
    "returnUrl": "https://shop.example.com/thanks"
  }'`;

const RESPONSE = `{
  "id": "01a2…",
  "url": "https://<your-gateway>/checkout/s/01a2…",
  "expiresAt": "2026-12-13T10:30:00Z"
}`;

const DIRECT = `{
  "merchantReference": "order-1001",
  "amount": 100000,
  "currency": "KES",
  "payerCountry": "KE",
  "payerPhone": "254712345678",
  "settlementCurrency": "ETB"
}`;

export default function Quickstart() {
  return (
    <DocsPage title="Quickstart" lead="Take your first test payment in four steps.">
      <DocSection title="1. Create a test API key">
        <p>
          <Link to="/login?mode=signup" className="text-primary underline-offset-4 hover:underline">Create an account</Link>, switch the dashboard to test mode, and
          open <strong>Developers → API keys</strong>. Test keys start with <C>sk_test_</C>. Keep secret keys on your server: never put them in a browser or mobile
          app.
        </p>
      </DocSection>
      <DocSection title="2. Make a checkout">
        <p>
          Say what you want to be paid, in your currency. Amounts are integers in minor units (<C>1250000</C> is ETB 12,500.00). Each request needs a unique{' '}
          <C>Idempotency-Key</C>: sending the same key again returns the same checkout.
        </p>
        <Code label="Request">{CREATE}</Code>
        <Code label="Response">{RESPONSE}</Code>
        <p>
          Send the payer to <C>url</C>. They pick the country they pay from and a wallet there, see the price in their currency, and approve it on their phone.
        </p>
      </DocSection>
      <DocSection title="3. Wait for the webhook">
        <p>
          Add an endpoint under <strong>Developers → Webhooks</strong>. When the payer has paid you receive a <C>payment.status.changed</C> event; fulfil the
          order when its <C>status</C> is <C>SUCCEEDED</C>. See <Link to="/docs/webhooks" className="text-primary underline-offset-4 hover:underline">Webhooks</Link>.
        </p>
      </DocSection>
      <DocSection title="4. Go live">
        <p>
          Submit your business documents under <strong>Verification</strong>. After approval, create a live key (<C>sk_live_</C>) and a live webhook endpoint. Your
          integration does not change.
        </p>
      </DocSection>
      <DocSection title="Your own payment page">
        <p>
          To ask for the phone number yourself, post to <C>/payments</C>. For a payer abroad, name their country, their currency and the currency you are paid in:
        </p>
        <Code label="POST /payments">{DIRECT}</Code>
        <p>
          A payment in your own country names the wallet instead: <C>{'"paymentMethod": "TELEBIRR"'}</C>. The <Link to="/docs/api" className="text-primary underline-offset-4 hover:underline">API reference</Link>{' '}
          has every field.
        </p>
      </DocSection>
    </DocsPage>
  );
}

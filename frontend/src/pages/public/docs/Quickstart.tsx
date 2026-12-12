import { Link } from 'react-router-dom';
import { C, Code, DocSection, DocsPage } from '@/components/public/DocsPage';

const CREATE = `curl https://<your-gateway>/api/v1/payments \\
  -H "X-API-Key: sk_test_..." \\
  -H "Idempotency-Key: order-1001" \\
  -H "Content-Type: application/json" \\
  -d '{
    "merchantReference": "order-1001",
    "amount": 5000,
    "currency": "ETB",
    "paymentMethod": "TELEBIRR",
    "payerPhone": "251911234567"
  }'`;

const RESPONSE = `{
  "id": "01a2…",
  "status": "PENDING",
  "reason": "Pending provider callback"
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
      <DocSection title="2. Create a payment">
        <p>
          Amounts are integers in the currency’s minor units (<C>5000</C> is ETB 50.00). Each request needs a unique <C>Idempotency-Key</C>: sending the same key
          again returns the first result instead of charging twice.
        </p>
        <Code label="Request">{CREATE}</Code>
        <Code label="Response">{RESPONSE}</Code>
        <p>
          The payer gets a prompt on their phone. If the response has a <C>checkoutUrl</C>, send the payer there to finish in their wallet.
        </p>
      </DocSection>
      <DocSection title="3. Wait for the webhook">
        <p>
          Add an endpoint under <strong>Developers → Webhooks</strong>. When the payment settles you receive a <C>payment.status.changed</C> event; fulfil the
          order when its <C>status</C> is <C>SUCCEEDED</C>. See <Link to="/docs/webhooks" className="text-primary underline-offset-4 hover:underline">Webhooks</Link>.
        </p>
      </DocSection>
      <DocSection title="4. Go live">
        <p>
          Submit your business documents under <strong>Verification</strong>. After approval, create a live key (<C>sk_live_</C>) and a live webhook endpoint. Your
          integration does not change.
        </p>
      </DocSection>
    </DocsPage>
  );
}

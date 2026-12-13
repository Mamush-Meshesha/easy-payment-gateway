import { C, Code, DocSection, DocsPage } from '@/components/public/DocsPage';

const USAGE = `import { PaymentGateway } from 'easypay-node-sdk-uni';

const gateway = new PaymentGateway(process.env.EASYPAY_SECRET_KEY, {
  baseUrl: 'https://<your-gateway>/api/v1',
});

// Send the payer to our page; they pay in their own currency.
const checkout = await gateway.checkout.create({
  merchantReference: 'order-1001',
  amount: 1250000, // ETB 12,500.00: what you are paid
  currency: 'ETB',
  returnUrl: 'https://shop.example.com/thanks',
}, 'order-1001');
res.redirect(checkout.url);`;

const WEBHOOK = `app.post('/webhook', express.raw({ type: 'application/json' }), (req, res) => {
  // Throws on a wrong signature or a delivery older than 5 minutes.
  gateway.webhooks.verifySignature(req.body.toString(), req.headers['x-webhook-signature'], WEBHOOK_SECRET);
  const event = JSON.parse(req.body);
  if (event.eventType === 'payment.status.changed' && event.status === 'SUCCEEDED') fulfil(event.merchantReference);
  res.sendStatus(200);
});`;

export default function Sdks() {
  return (
    <DocsPage title="Node.js SDK" lead="A typed TypeScript client for the REST API.">
      <DocSection title="Use it">
        <p>The SDK wraps the same endpoints as the API reference and raises typed errors (for example <C>ValidationError</C>, <C>PayerDetailsRequiredError</C>).</p>
        <Code label="TypeScript">{USAGE}</Code>
        <Code label="Webhook">{WEBHOOK}</Code>
        <p>
          <C>payments</C>, <C>quotes</C>, <C>fx</C>, <C>payouts</C> and <C>balance</C> cover the rest of the API.
        </p>
      </DocSection>
      <DocSection title="Other languages">
        <p>Node.js is the only official SDK. From any other language, call the REST API directly: it is plain JSON over HTTPS.</p>
      </DocSection>
    </DocsPage>
  );
}

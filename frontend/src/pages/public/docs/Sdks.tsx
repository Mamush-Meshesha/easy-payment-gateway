import { C, Code, DocSection, DocsPage } from '@/components/public/DocsPage';

const USAGE = `import { PaymentGateway } from '@payment-gateway/node';

const gateway = new PaymentGateway(process.env.EASYPAY_SECRET_KEY);

const payment = await gateway.payments.create({
  merchantReference: 'order-1001',
  amount: 5000, // ETB 50.00
  currency: 'ETB',
  paymentMethod: 'TELEBIRR',
});`;

export default function Sdks() {
  return (
    <DocsPage title="Node.js SDK" lead="A typed TypeScript client for the REST API.">
      <DocSection title="Use it">
        <p>The SDK wraps the same endpoints as the API reference and raises typed errors (for example <C>ValidationError</C>, <C>AuthenticationError</C>).</p>
        <Code label="TypeScript">{USAGE}</Code>
      </DocSection>
      <DocSection title="Other languages">
        <p>Node.js is the only official SDK. From any other language, call the REST API directly: it is plain JSON over HTTPS.</p>
      </DocSection>
    </DocsPage>
  );
}

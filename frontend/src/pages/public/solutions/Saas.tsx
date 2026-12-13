import { Code2, FlaskConical, KeyRound, Webhook } from 'lucide-react';
import { MarketingPage } from '@/components/public/MarketingPage';

export default function Saas() {
  return (
    <MarketingPage
      eyebrow='SaaS'
      title='Collect payments from your customers by API.'
      lead='A REST API with test and live keys, idempotent requests and signed webhooks.'
      features={[
        { icon: Code2, title: 'REST API', body: 'JSON over HTTPS, documented in the API reference.' },
        { icon: KeyRound, title: 'Test and live keys', body: 'Separate keys and data for test and live.' },
        { icon: Webhook, title: 'Signed webhooks', body: 'Verify every event before you act on it.' },
        { icon: FlaskConical, title: 'Sandbox providers', body: 'Run the full payment flow without real money.' },
      ]}
    />
  );
}

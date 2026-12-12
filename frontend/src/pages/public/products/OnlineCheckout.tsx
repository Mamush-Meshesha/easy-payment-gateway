import { ArrowRightLeft, ExternalLink, FlaskConical, RotateCcw, Smartphone, Webhook } from 'lucide-react';
import { MarketingPage } from '@/components/public/MarketingPage';

export default function OnlineCheckout() {
  return (
    <MarketingPage
      eyebrow="Online payments"
      title="Take wallet payments from your website or app."
      lead="Create a payment from your server with the payer’s phone number. Their wallet asks them to approve it, and a signed webhook tells you the result."
      features={[
        { icon: Smartphone, title: 'Approve on the phone', body: 'The payer confirms the wallet prompt with their PIN. No card details to handle.' },
        { icon: ExternalLink, title: 'Redirect when needed', body: 'When a wallet needs its own page, the response includes a checkoutUrl to send the payer to.' },
        { icon: RotateCcw, title: 'Safe retries', body: 'Every request carries an Idempotency-Key, so a retry never charges twice.' },
        { icon: Webhook, title: 'Signed webhooks', body: 'A signed event tells your server when the payment succeeds or fails.' },
        { icon: ArrowRightLeft, title: 'Cross-border', body: 'Collect in the payer’s currency and settle in yours at a rate locked when the payment is created.' },
        { icon: FlaskConical, title: 'Test mode', body: 'Test keys run against sandbox providers. No real money moves.' },
      ]}
      steps={[
        { title: 'Create a payment', body: 'POST /api/v1/payments with the amount, wallet, payer phone and an Idempotency-Key.' },
        { title: 'The payer approves', body: 'On their phone, or at the checkoutUrl if the response has one.' },
        { title: 'Confirm by webhook', body: 'Fulfil the order when the payment.status.changed event says SUCCEEDED.' },
      ]}
    />
  );
}

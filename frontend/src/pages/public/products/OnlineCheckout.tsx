import { ArrowRightLeft, ExternalLink, FlaskConical, RotateCcw, Smartphone, Webhook } from 'lucide-react';
import { MarketingPage } from '@/components/public/MarketingPage';

export default function OnlineCheckout() {
  return (
    <MarketingPage
      eyebrow="Online payments"
      title="Take payments from all over Africa."
      lead="Send the payer to our checkout. They pick their country and wallet, pay in their own currency, and a signed webhook tells you the result."
      features={[
        { icon: Smartphone, title: 'Approve on the phone', body: 'The payer confirms the wallet prompt with their PIN. No card details to handle.' },
        { icon: ExternalLink, title: 'Hosted or your own', body: 'Use the checkout we host, or ask for the phone number on your page and create the payment by API.' },
        { icon: RotateCcw, title: 'Safe retries', body: 'Every request carries an Idempotency-Key, so a retry never charges twice.' },
        { icon: Webhook, title: 'Signed webhooks', body: 'A signed event tells your server when the payment succeeds or fails.' },
        { icon: ArrowRightLeft, title: 'Cross-border', body: 'The payer sees the price in their currency before they pay. You are paid in yours at that locked rate.' },
        { icon: FlaskConical, title: 'Test mode', body: 'Test keys run against sandbox providers. No real money moves.' },
      ]}
      steps={[
        { title: 'Make a checkout', body: 'POST /api/v1/checkout/sessions with the amount you want, in your currency, and send the payer to its url.' },
        { title: 'The payer pays', body: 'They choose a country and a wallet, see the price, and approve it on their phone.' },
        { title: 'Confirm by webhook', body: 'Fulfil the order when the payment.status.changed event says SUCCEEDED.' },
      ]}
    />
  );
}

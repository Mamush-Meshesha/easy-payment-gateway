import { ShoppingBag, Smartphone, Undo2, Webhook } from 'lucide-react';
import { MarketingPage } from '@/components/public/MarketingPage';

export default function Ecommerce() {
  return (
    <MarketingPage
      eyebrow='Ecommerce'
      title='Take payments in your online store.'
      lead='Create payments from your store, confirm orders by webhook, and refund from the dashboard.'
      features={[
        { icon: Smartphone, title: 'Wallet payments', body: 'The shopper approves the payment on their phone with their wallet PIN.' },
        { icon: Webhook, title: 'Order confirmation', body: 'Signed webhooks tell your store when a payment succeeds or fails.' },
        { icon: Undo2, title: 'Refunds', body: 'Refund all or part of a payment where the provider supports it.' },
        { icon: ShoppingBag, title: 'Safe retries', body: 'Retry a request with the same idempotency key and it never charges twice.' },
      ]}
    />
  );
}

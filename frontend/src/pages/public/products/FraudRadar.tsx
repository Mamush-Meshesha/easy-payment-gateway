import { Ban, Flag, ListOrdered, Shield } from 'lucide-react';
import { MarketingPage } from '@/components/public/MarketingPage';

export default function FraudRadar() {
  return (
    <MarketingPage
      eyebrow='Fraud Radar'
      title='Rules that review every payment.'
      lead='Before a payment reaches a provider it is checked against your risk rules. Each rule can allow, flag, send for review or block.'
      features={[
        { icon: ListOrdered, title: 'Ordered rules', body: 'Rules run in priority order, and a rule can stop the rest from running.' },
        { icon: Shield, title: 'Conditions you write', body: 'Combine conditions on payment fields with AND, OR and NOT.' },
        { icon: Flag, title: 'Flag or review', body: 'Let a payment through but mark it, or hold it for a person to review.' },
        { icon: Ban, title: 'Block', body: 'Stop a payment before any money moves.' },
      ]}
    />
  );
}

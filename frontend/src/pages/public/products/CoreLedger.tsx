import { Database, History, Lock, Scale } from 'lucide-react';
import { MarketingPage } from '@/components/public/MarketingPage';

export default function CoreLedger() {
  return (
    <MarketingPage
      eyebrow='Core ledger'
      title='Double-entry accounting behind every payment.'
      lead='Payments, fees, refunds and payouts are posted to a double-entry ledger, so every balance you see can be traced to the entries behind it.'
      features={[
        { icon: Scale, title: 'Always balanced', body: 'Every posting has equal debits and credits.' },
        { icon: History, title: 'Append-only', body: 'Entries are never edited. Corrections are new entries.' },
        { icon: Lock, title: 'Posted once', body: 'Each payment is posted exactly once, even if events arrive twice.' },
        { icon: Database, title: 'Per-currency balances', body: 'Balances are kept per currency, in minor units, without rounding.' },
      ]}
    />
  );
}

import { ArrowRightLeft, Clock, FileText, Wallet } from 'lucide-react';
import { MarketingPage } from '@/components/public/MarketingPage';

export default function Settlements() {
  return (
    <MarketingPage
      eyebrow='Settlements'
      title='Get your balance paid out.'
      lead='Collected payments, less fees and refunds, are settled and paid out to your mobile-money account. Each payout is tracked until the provider confirms it.'
      features={[
        { icon: Wallet, title: 'By mobile money', body: 'Payouts are sent to your mobile-money account.' },
        { icon: Clock, title: 'Tracked to the end', body: 'A payout is followed with the provider until it is confirmed or fails.' },
        { icon: ArrowRightLeft, title: 'Cross-border', body: 'Cross-border payments settle in your currency at the rate locked for each payment.' },
        { icon: FileText, title: 'Settlement history', body: 'See every settlement and its status in the dashboard.' },
      ]}
    />
  );
}

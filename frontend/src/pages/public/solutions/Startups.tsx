import { FileCheck, FlaskConical, LayoutDashboard, Rocket } from 'lucide-react';
import { MarketingPage } from '@/components/public/MarketingPage';

export default function Startups() {
  return (
    <MarketingPage
      eyebrow='Startups'
      title='Start in test mode, go live after KYC.'
      lead='Create an account, build against test keys, then submit your business documents to take live payments.'
      features={[
        { icon: FlaskConical, title: 'Test mode first', body: 'Everything works in test mode from day one.' },
        { icon: FileCheck, title: 'KYC in the dashboard', body: 'Upload your documents and follow the review.' },
        { icon: LayoutDashboard, title: 'One dashboard', body: 'Payments, refunds, settlements, API keys and webhooks in one place.' },
        { icon: Rocket, title: 'Same code for live', body: 'Switch keys to go live; the integration does not change.' },
      ]}
    />
  );
}

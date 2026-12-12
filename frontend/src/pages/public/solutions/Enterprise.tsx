import { BarChart3, ShieldCheck, Users, Webhook } from 'lucide-react';
import { MarketingPage } from '@/components/public/MarketingPage';

export default function Enterprise() {
  return (
    <MarketingPage
      eyebrow='Enterprise'
      title='Payments for teams.'
      lead='Invite your team with the right roles, follow volumes in reports, and connect your systems with webhooks.'
      features={[
        { icon: Users, title: 'Team roles', body: 'Owners, admins, developers and members each see what their role allows.' },
        { icon: BarChart3, title: 'Reports', body: 'Volumes and outcomes over time in the dashboard.' },
        { icon: Webhook, title: 'Signed webhooks', body: 'Keep your systems in step with every payment.' },
        { icon: ShieldCheck, title: 'Risk rules', body: 'Your own rules on top of the platform’s checks.' },
      ]}
    />
  );
}

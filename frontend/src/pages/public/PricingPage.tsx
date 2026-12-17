import { Link } from 'react-router-dom';
import { ArrowRight, Check, ChevronDown, CircleCheck, Minus, Plus, Wallet } from 'lucide-react';
import { Backdrop, ClosingCta, SectionHeading } from '@/components/public/MarketingParts';
import { SUPPORT_EMAIL } from '@/components/public/siteNav';
import { buttonVariants } from '@/components/ui/button';
import { cn } from '@/lib/utils';

interface Plan {
  name: string;
  price: string;
  unit: string;
  body: string;
  points: string[];
  cta: { label: string; to: string };
  featured?: boolean;
}

const PLANS: Plan[] = [
  {
    name: 'Test',
    price: 'Free',
    unit: 'for as long as you build',
    body: 'Integrate against sandbox providers with test keys. No real money moves.',
    points: ['Test API keys straight away', 'Sandbox wallets and QR', 'Webhooks and dashboard'],
    cta: { label: 'Create account', to: '/login?mode=signup' },
  },
  {
    name: 'Live',
    price: '% + fixed fee',
    unit: 'per successful payment',
    body: 'A percentage of each successful payment plus a small fixed amount. Rates are set per merchant.',
    points: ['No setup or monthly fee', 'Nothing charged for failed payments', 'Fee taken before settlement'],
    cta: { label: 'Get started', to: '/login?mode=signup' },
    featured: true,
  },
  ...(SUPPORT_EMAIL
    ? [
        {
          name: 'Custom',
          price: 'Talk to us',
          unit: 'for high volume',
          body: 'Rates for larger businesses, platforms and cross-border volume.',
          points: ['Rates for your volume', 'Help with going live', 'Cross-border settlement'],
          cta: { label: 'Contact us', to: '/contact' },
        },
      ]
    : []),
];

const INCLUDED = [
  'Online and QR payments',
  'Mobile wallets across Africa: M-Pesa, MTN MoMo, Airtel Money, Orange Money, Telebirr and more',
  'Test mode with sandbox providers',
  'Dashboard, reports and team roles',
  'Signed webhooks',
  'Refunds where the provider supports them',
  'Double-entry ledger',
  'Risk rules and limits',
  'Cross-border settlement',
];

const FAQ = [
  { q: 'When am I charged?', a: 'Only for successful payments. Failed, cancelled and expired payments cost nothing.' },
  { q: 'How are fees collected?', a: 'The fee is taken from each payment before it is settled to you, so there is no separate invoice.' },
  { q: 'Do test payments cost anything?', a: 'No. Test mode is free and no real money moves.' },
];

const FEE_ROWS = [
  { icon: Wallet, label: 'Payer pays', value: 'Payment amount', tone: 'text-foreground' },
  { icon: Minus, label: 'EasyPay fee', value: '% + fixed amount', tone: 'text-muted-foreground' },
  { icon: Plus, label: 'Settled to you', value: 'The rest', tone: 'text-success' },
];

/** How one payment splits into the fee and the amount settled to the merchant. */
function FeeFlow() {
  return (
    <ol className="space-y-3 rounded-2xl border bg-card p-6 shadow-xl shadow-primary/5">
      {FEE_ROWS.map(({ icon: Icon, label, value, tone }, i) => (
        <li key={label} className={cn('flex items-center gap-4 rounded-xl border p-4', i === FEE_ROWS.length - 1 ? 'border-success/30 bg-success/5' : 'bg-background')}>
          <span className={cn('flex size-10 shrink-0 items-center justify-center rounded-lg bg-muted', tone)}>
            <Icon className="size-5" aria-hidden />
          </span>
          <span className="font-medium whitespace-nowrap">{label}</span>
          <span className="ml-auto text-right text-sm text-muted-foreground">{value}</span>
        </li>
      ))}
    </ol>
  );
}

export default function PricingPage() {
  return (
    <>
      <section className="relative isolate overflow-hidden">
        <Backdrop />
        <div className="mx-auto flex max-w-4xl flex-col items-center px-4 pt-20 pb-14 text-center sm:px-6 lg:pt-28">
          <p className="rounded-full border bg-background/70 px-3 py-1 text-sm font-medium text-primary backdrop-blur">Pricing</p>
          <h1 className="mt-6 text-4xl font-semibold tracking-tighter text-balance sm:text-5xl lg:text-6xl">Pay only when you get paid.</h1>
          <p className="mt-6 max-w-2xl text-lg text-pretty text-muted-foreground sm:text-xl">
            No setup fee and no monthly fee. Build for free in test mode, then pay a small fee on each successful payment.
          </p>
        </div>

        <div className={cn('mx-auto grid gap-6 px-4 pt-4 pb-20 sm:px-6 lg:pb-28', PLANS.length === 3 ? 'max-w-6xl lg:grid-cols-3' : 'max-w-4xl md:grid-cols-2')}>
          {PLANS.map((p) => (
            <div
              key={p.name}
              className={cn('relative flex flex-col rounded-3xl border bg-card p-8', p.featured && 'border-primary shadow-2xl shadow-primary/15 ring-1 ring-primary')}
            >
              {p.featured && (
                <span className="absolute -top-3 left-8 rounded-full bg-primary px-3 py-1 text-xs font-semibold text-primary-foreground">Pay as you go</span>
              )}
              <h2 className="text-lg font-semibold">{p.name}</h2>
              <p className="mt-6 text-4xl font-semibold tracking-tight">{p.price}</p>
              <p className="mt-1 text-sm text-muted-foreground">{p.unit}</p>
              <p className="mt-6 text-sm text-muted-foreground">{p.body}</p>
              <ul className="mt-6 flex-1 space-y-3 text-sm">
                {p.points.map((pt) => (
                  <li key={pt} className="flex gap-2.5">
                    <CircleCheck className="mt-0.5 size-4 shrink-0 text-primary" aria-hidden />
                    {pt}
                  </li>
                ))}
              </ul>
              <Link to={p.cta.to} className={cn(buttonVariants({ variant: p.featured ? 'default' : 'outline' }), 'mt-8 h-11 w-full')}>
                {p.cta.label} <ArrowRight aria-hidden />
              </Link>
            </div>
          ))}
        </div>
      </section>

      <section className="border-y bg-muted/40">
        <div className="mx-auto grid max-w-7xl gap-12 px-4 py-20 sm:px-6 lg:grid-cols-2 lg:items-center lg:py-28">
          <SectionHeading
            eyebrow="How fees work"
            title="One fee, taken before settlement"
            lead="There is nothing to invoice and nothing to reconcile by hand. Every fee is posted to your ledger next to the payment it came from."
          />
          <FeeFlow />
        </div>
      </section>

      <section className="mx-auto w-full max-w-7xl px-4 py-20 sm:px-6 lg:py-28">
        <SectionHeading eyebrow="Every account" title="Everything is included" center />
        <ul className="mx-auto mt-12 grid max-w-5xl gap-x-8 gap-y-4 sm:grid-cols-2 lg:grid-cols-3">
          {INCLUDED.map((item) => (
            <li key={item} className="flex items-center gap-3">
              <span className="flex size-6 shrink-0 items-center justify-center rounded-full bg-primary/10 text-primary">
                <Check className="size-3.5" aria-hidden />
              </span>
              {item}
            </li>
          ))}
        </ul>
      </section>

      <section className="border-t">
        <div className="mx-auto max-w-3xl px-4 py-20 sm:px-6 lg:py-28">
          <SectionHeading eyebrow="FAQ" title="Questions" center />
          <div className="mt-12 divide-y rounded-2xl border bg-card">
            {FAQ.map(({ q, a }) => (
              <details key={q} className="group px-6">
                <summary className="flex cursor-pointer list-none items-center justify-between gap-4 py-5 font-medium [&::-webkit-details-marker]:hidden">
                  {q}
                  <ChevronDown className="size-4 shrink-0 text-muted-foreground transition-transform group-open:rotate-180" aria-hidden />
                </summary>
                <p className="pb-5 text-sm text-muted-foreground">{a}</p>
              </details>
            ))}
          </div>
          {SUPPORT_EMAIL && (
            <p className="mt-6 text-center text-sm text-muted-foreground">
              Something else?{' '}
              <Link to="/contact" className="font-medium text-primary underline-offset-4 hover:underline">
                Contact us
              </Link>
            </p>
          )}
        </div>
      </section>

      <ClosingCta />
    </>
  );
}

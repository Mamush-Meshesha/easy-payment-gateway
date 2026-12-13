import { Navigate, Link } from 'react-router-dom';
import { ArrowRight, BadgeCheck, BookOpen, Code2, Mail, Receipt, type LucideIcon } from 'lucide-react';
import { CopyButton } from '@/components/patterns/CopyButton';
import { Backdrop } from '@/components/public/MarketingParts';
import { SUPPORT_EMAIL } from '@/components/public/siteNav';
import { buttonVariants } from '@/components/ui/button';
import { cn } from '@/lib/utils';

/** Each topic opens the payer's mail app with a subject line, so the email reaches the right person. */
const TOPICS: { icon: LucideIcon; title: string; body: string; subject: string }[] = [
  { icon: Receipt, title: 'Pricing and rates', body: 'Rates for your volume, or questions about fees.', subject: 'Pricing' },
  { icon: BadgeCheck, title: 'Going live', body: 'Business verification (KYC) and switching to live keys.', subject: 'Going live' },
  { icon: Code2, title: 'Integration help', body: 'Questions about the API, webhooks or the sandbox.', subject: 'Integration' },
];

const SELF_SERVE = [
  { to: '/docs/quickstart', label: 'Quickstart', body: 'Take a test payment in a few minutes.', icon: BookOpen },
  { to: '/pricing', label: 'Pricing', body: 'How fees work.', icon: Receipt },
];

const mailto = (subject?: string) => `mailto:${SUPPORT_EMAIL}${subject ? `?subject=${encodeURIComponent(subject)}` : ''}`;

export default function Contact() {
  if (!SUPPORT_EMAIL) return <Navigate to="/" replace />;
  return (
    <>
      <section className="relative isolate overflow-hidden border-b">
        <Backdrop />
        <div className="mx-auto flex max-w-3xl flex-col items-center px-4 py-20 text-center sm:px-6 lg:py-28">
          <p className="rounded-full border bg-background/70 px-3 py-1 text-sm font-medium text-primary backdrop-blur">Contact</p>
          <h1 className="mt-6 text-4xl font-semibold tracking-tighter text-balance sm:text-5xl lg:text-6xl">Talk to us.</h1>
          <p className="mt-6 max-w-xl text-lg text-pretty text-muted-foreground sm:text-xl">
            Questions about pricing, going live or an integration? Email us.
          </p>
          <div className="mt-9 flex items-center gap-1 rounded-2xl border bg-card p-1.5 pl-2 shadow-xl shadow-primary/10">
            <a href={mailto()} className={cn(buttonVariants(), 'h-11 px-5 text-base')}>
              <Mail aria-hidden /> {SUPPORT_EMAIL}
            </a>
            <CopyButton value={SUPPORT_EMAIL} label="Copy email address" className="size-11" />
          </div>
        </div>
      </section>

      <section className="mx-auto w-full max-w-5xl px-4 py-20 sm:px-6">
        <h2 className="text-center text-2xl font-semibold tracking-tight">What can we help with?</h2>
        <div className="mt-10 grid gap-4 md:grid-cols-3">
          {TOPICS.map(({ icon: Icon, title, body, subject }) => (
            <a
              key={title}
              href={mailto(subject)}
              className="group flex flex-col rounded-2xl border bg-card p-6 transition-all hover:border-primary/40 hover:shadow-lg hover:shadow-primary/5"
            >
              <span className="flex size-10 items-center justify-center rounded-xl bg-primary/10 text-primary ring-1 ring-primary/15">
                <Icon className="size-5" aria-hidden />
              </span>
              <h3 className="mt-5 text-lg font-semibold tracking-tight">{title}</h3>
              <p className="mt-1.5 flex-1 text-sm text-muted-foreground">{body}</p>
              <span className="mt-5 inline-flex items-center gap-1 text-sm font-medium text-primary">
                Email us <ArrowRight className="size-3.5 transition-transform group-hover:translate-x-0.5" aria-hidden />
              </span>
            </a>
          ))}
        </div>

        <div className="mt-16 rounded-2xl border bg-muted/40 p-6 sm:p-8">
          <h2 className="font-semibold">Looking for a quick answer?</h2>
          <div className="mt-4 grid gap-3 sm:grid-cols-2">
            {SELF_SERVE.map(({ to, label, body, icon: Icon }) => (
              <Link key={to} to={to} className="flex items-center gap-3 rounded-xl border bg-card p-4 transition-colors hover:border-primary/40">
                <Icon className="size-5 shrink-0 text-primary" aria-hidden />
                <span className="min-w-0">
                  <span className="block font-medium">{label}</span>
                  <span className="block text-sm text-muted-foreground">{body}</span>
                </span>
                <ArrowRight className="ml-auto size-4 text-muted-foreground" aria-hidden />
              </Link>
            ))}
          </div>
        </div>
      </section>
    </>
  );
}

import type { ReactNode } from 'react';
import { Link } from 'react-router-dom';
import { ArrowRight, BookOpen, type LucideIcon } from 'lucide-react';
import { Backdrop, ClosingCta, SectionHeading, Steps } from '@/components/public/MarketingParts';
import { buttonVariants } from '@/components/ui/button';
import { cn } from '@/lib/utils';

export interface MarketingFeature {
  icon: LucideIcon;
  title: string;
  body: string;
}

export interface MarketingContent {
  eyebrow: string;
  title: string;
  lead: string;
  features: MarketingFeature[];
  /** Optional ordered steps ("How it works"). */
  steps?: { title: string; body: string }[];
  /** Optional extra block, e.g. a code sample. */
  extra?: ReactNode;
  cta?: { label: string; to: string };
}

const CTA_SIZE = 'h-12 px-6 text-base';

/** The layout every product, solution and company page shares. */
export function MarketingPage({ eyebrow, title, lead, features, steps, extra, cta = { label: 'Create account', to: '/login?mode=signup' } }: MarketingContent) {
  return (
    <>
      <section className="relative isolate overflow-hidden border-b">
        <Backdrop />
        <div className="mx-auto flex max-w-4xl flex-col items-center px-4 pt-20 pb-20 text-center sm:px-6 lg:pt-28 lg:pb-24">
          <p className="rounded-full border bg-background/70 px-3 py-1 text-sm font-medium text-primary backdrop-blur">{eyebrow}</p>
          <h1 className="mt-6 text-4xl font-semibold tracking-tighter text-balance sm:text-5xl lg:text-6xl">{title}</h1>
          <p className="mt-6 max-w-2xl text-lg text-pretty text-muted-foreground sm:text-xl">{lead}</p>
          <div className="mt-9 flex flex-wrap justify-center gap-3">
            <Link to={cta.to} className={cn(buttonVariants(), CTA_SIZE, 'shadow-lg shadow-primary/25')}>
              {cta.label} <ArrowRight aria-hidden />
            </Link>
            <Link to="/docs" className={cn(buttonVariants({ variant: 'outline' }), CTA_SIZE, 'bg-background/70 backdrop-blur')}>
              <BookOpen aria-hidden /> Read the docs
            </Link>
          </div>
        </div>
      </section>

      <section className="mx-auto w-full max-w-7xl px-4 py-20 sm:px-6 lg:py-28">
        <SectionHeading eyebrow="Features" title="What you get" center />
        <div className={cn('mt-12 grid gap-4 sm:grid-cols-2', features.length === 4 ? 'lg:grid-cols-4' : 'lg:grid-cols-3')}>
          {features.map(({ icon: Icon, title: t, body }) => (
            <div key={t} className="rounded-2xl border bg-card p-6 transition-shadow hover:shadow-lg hover:shadow-primary/5">
              <span className="flex size-10 items-center justify-center rounded-xl bg-primary/10 text-primary ring-1 ring-primary/15">
                <Icon className="size-5" aria-hidden />
              </span>
              <h3 className="mt-5 text-lg font-semibold tracking-tight">{t}</h3>
              <p className="mt-1.5 text-sm text-muted-foreground">{body}</p>
            </div>
          ))}
        </div>
      </section>

      {steps && (
        <div className="border-y bg-muted/40">
          <Steps eyebrow="How it works" title="Up and running in a few steps" steps={steps} />
        </div>
      )}

      {extra && <section className="mx-auto w-full max-w-7xl px-4 py-20 sm:px-6">{extra}</section>}

      <div className={cn(steps && !extra && 'pt-20 lg:pt-28')}>
        <ClosingCta />
      </div>
    </>
  );
}

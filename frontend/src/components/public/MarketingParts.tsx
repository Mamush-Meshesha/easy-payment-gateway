import { Link } from 'react-router-dom';
import { ArrowRight } from 'lucide-react';
import { SUPPORT_EMAIL } from '@/components/public/siteNav';
import { buttonVariants } from '@/components/ui/button';
import { cn } from '@/lib/utils';

/** A soft primary glow over a faded grid; place inside a `relative isolate overflow-hidden` section. */
export function Backdrop() {
  return (
    <div aria-hidden className="pointer-events-none absolute inset-0 -z-10 overflow-hidden">
      <div className="absolute inset-0 bg-[linear-gradient(to_right,var(--border)_1px,transparent_1px),linear-gradient(to_bottom,var(--border)_1px,transparent_1px)] bg-size-[56px_56px] mask-[radial-gradient(ellipse_70%_60%_at_50%_0%,black,transparent)]" />
      <div className="absolute -top-48 left-1/2 h-144 w-240 -translate-x-1/2 rounded-full bg-primary/15 blur-3xl" />
      <div className="absolute top-40 -right-40 size-80 rounded-full bg-chart-2/10 blur-3xl" />
    </div>
  );
}

export function SectionHeading({ eyebrow, title, lead, center }: { eyebrow: string; title: string; lead?: string; center?: boolean }) {
  return (
    <div className={cn('max-w-2xl', center && 'mx-auto text-center')}>
      <p className="text-sm font-semibold text-primary">{eyebrow}</p>
      <h2 className="mt-2 text-3xl font-semibold tracking-tight text-balance sm:text-4xl">{title}</h2>
      {lead && <p className="mt-4 text-lg text-muted-foreground">{lead}</p>}
    </div>
  );
}

/** Numbered steps joined by a line. */
export function Steps({ eyebrow, title, steps }: { eyebrow: string; title: string; steps: { title: string; body: string }[] }) {
  return (
    <section className="mx-auto w-full max-w-7xl px-4 py-20 sm:px-6 lg:py-28">
      <SectionHeading eyebrow={eyebrow} title={title} center />
      <ol className="relative mt-14 grid gap-10 md:grid-cols-3 md:gap-6">
        <span aria-hidden className="absolute top-6 right-[16%] left-[16%] hidden h-px bg-linear-to-r from-transparent via-border to-transparent md:block" />
        {steps.map((s, i) => (
          <li key={s.title} className="relative text-center">
            <span className="mx-auto flex size-12 items-center justify-center rounded-2xl border bg-card text-lg font-semibold text-primary shadow-sm">{i + 1}</span>
            <h3 className="mt-5 text-lg font-semibold">{s.title}</h3>
            <p className="mx-auto mt-2 max-w-xs text-sm text-muted-foreground">{s.body}</p>
          </li>
        ))}
      </ol>
    </section>
  );
}

/** The blue closing panel every marketing page ends with. */
export function ClosingCta({ title = 'Take your first test payment today', lead = 'Create an account and you will have test keys in a few minutes.' }: { title?: string; lead?: string }) {
  const size = 'h-12 px-6 text-base';
  return (
    <section className="mx-auto w-full max-w-7xl px-4 pb-20 sm:px-6 lg:pb-28">
      <div className="relative isolate overflow-hidden rounded-3xl bg-primary px-6 py-16 text-center text-primary-foreground sm:px-16">
        <div aria-hidden className="absolute inset-0 -z-10 bg-[radial-gradient(60%_80%_at_50%_0%,color-mix(in_oklab,var(--primary-foreground)_22%,transparent),transparent)]" />
        <h2 className="mx-auto max-w-2xl text-3xl font-semibold tracking-tight text-balance sm:text-4xl">{title}</h2>
        <p className="mx-auto mt-4 max-w-xl text-lg">{lead}</p>
        <div className="mt-8 flex flex-wrap justify-center gap-3">
          <Link to="/login?mode=signup" className={cn(buttonVariants({ variant: 'secondary' }), size)}>
            Create account <ArrowRight aria-hidden />
          </Link>
          {SUPPORT_EMAIL && (
            <Link
              to="/contact"
              className={cn(
                buttonVariants({ variant: 'outline' }),
                size,
                'border-primary-foreground/40 bg-transparent text-primary-foreground hover:bg-primary-foreground/10 hover:text-primary-foreground',
              )}
            >
              Talk to us
            </Link>
          )}
        </div>
      </div>
    </section>
  );
}

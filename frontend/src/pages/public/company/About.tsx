import { Link } from 'react-router-dom';
import { ArrowRight, FlaskConical, Lock, Scale, Smartphone } from 'lucide-react';
import { Backdrop, ClosingCta, SectionHeading } from '@/components/public/MarketingParts';
import { SITE_NAV } from '@/components/public/siteNav';

const PRINCIPLES = [
  { icon: Lock, title: 'Fail safe with money', body: 'When something is unclear, a payment stops rather than guesses. A stuck payment can be fixed; a double charge breaks trust.' },
  { icon: Scale, title: 'Every cent accounted for', body: 'A double-entry ledger sits behind every balance, so payments, fees, refunds and payouts always add up.' },
  { icon: Smartphone, title: 'Mobile first', body: 'Payers pay on their phones, so every payer page is built and tested for phones first.' },
  { icon: FlaskConical, title: 'Test before live', body: 'A full sandbox with test keys and sandbox providers, so nothing reaches real money by accident.' },
];

const PRODUCTS = SITE_NAV.find((s) => s.label === 'Products')?.links ?? [];

export default function About() {
  return (
    <>
      <section className="relative isolate overflow-hidden border-b">
        <Backdrop />
        <div className="mx-auto flex max-w-4xl flex-col items-center px-4 py-20 text-center sm:px-6 lg:py-28">
          <p className="rounded-full border bg-background/70 px-3 py-1 text-sm font-medium text-primary backdrop-blur">About EasyPay</p>
          <h1 className="mt-6 text-4xl font-semibold tracking-tighter text-balance sm:text-5xl lg:text-6xl">
            A payment gateway <span className="bg-linear-to-r from-primary to-chart-4 bg-clip-text text-transparent">built for Africa.</span>
          </h1>
          <p className="mt-6 max-w-2xl text-lg text-pretty text-muted-foreground sm:text-xl">
            EasyPay lets a business in one African country take payments from all the others, each payer in their own currency and at a locked rate. Every African
            country is open in the sandbox, and each goes live as its partners connect.
          </p>
        </div>
      </section>

      <section className="mx-auto w-full max-w-7xl px-4 py-20 sm:px-6 lg:py-28">
        <div className="grid gap-12 lg:grid-cols-[1fr_1.4fr] lg:gap-20">
          <SectionHeading eyebrow="Why we exist" title="Taking a payment should be the easy part" />
          <div className="space-y-6 text-lg leading-relaxed text-muted-foreground">
            <p>
              Africa pays with its phones. But each country has its own wallets, currency and rules, so for a business every border has meant another
              integration, contract and report, and reconciling them by hand.
            </p>
            <p>
              EasyPay puts them behind <span className="font-medium text-foreground">one API, one dashboard and one ledger</span>, so a business can take its
              first test payment in minutes and go live once it is verified.
            </p>
          </div>
        </div>
      </section>

      <section className="border-y bg-muted/40">
        <div className="mx-auto max-w-7xl px-4 py-20 sm:px-6 lg:py-28">
          <SectionHeading eyebrow="Principles" title="How we build" center />
          <div className="mt-12 grid gap-4 sm:grid-cols-2">
            {PRINCIPLES.map(({ icon: Icon, title, body }, i) => (
              <div key={title} className="relative overflow-hidden rounded-2xl border bg-card p-8">
                {/* Decorative index, drawn by CSS so it is not read out. */}
                <span
                  aria-hidden
                  data-n={`0${i + 1}`}
                  className="absolute top-4 right-6 text-6xl font-semibold tracking-tighter text-muted-foreground/15 tabular-nums before:content-[attr(data-n)]"
                />
                <span className="flex size-10 items-center justify-center rounded-xl bg-primary/10 text-primary ring-1 ring-primary/15">
                  <Icon className="size-5" aria-hidden />
                </span>
                <h3 className="mt-5 text-lg font-semibold tracking-tight">{title}</h3>
                <p className="mt-2 text-muted-foreground">{body}</p>
              </div>
            ))}
          </div>
        </div>
      </section>

      <section className="mx-auto w-full max-w-7xl px-4 py-20 sm:px-6 lg:py-28">
        <SectionHeading eyebrow="What we built" title="One platform, every part of a payment" center />
        <div className="mt-12 grid gap-4 sm:grid-cols-2 lg:grid-cols-5">
          {PRODUCTS.map(({ to, label, description, icon: Icon }) => (
            <Link key={to} to={to} className="group rounded-2xl border bg-card p-5 transition-all hover:border-primary/40 hover:shadow-lg hover:shadow-primary/5">
              <Icon className="size-5 text-primary" aria-hidden />
              <h3 className="mt-4 flex items-center gap-1 font-semibold">
                {label}
                <ArrowRight className="size-3.5 text-muted-foreground transition-transform group-hover:translate-x-0.5 group-hover:text-primary" aria-hidden />
              </h3>
              <p className="mt-1 text-sm text-muted-foreground">{description}</p>
            </Link>
          ))}
        </div>
      </section>

      <ClosingCta />
    </>
  );
}

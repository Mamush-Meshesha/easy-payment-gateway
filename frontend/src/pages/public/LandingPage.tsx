import type { ReactNode } from 'react';
import { Link } from 'react-router-dom';
import {
  ArrowRight,
  ArrowRightLeft,
  BadgeCheck,
  BookOpen,
  Check,
  CircleCheck,
  Database,
  FlaskConical,
  Lock,
  QrCode,
  Shield,
  Smartphone,
  Webhook,
  type LucideIcon,
} from 'lucide-react';
import { Backdrop, ClosingCta, SectionHeading, Steps } from '@/components/public/MarketingParts';
import { buttonVariants } from '@/components/ui/button';
import { cn } from '@/lib/utils';

// The sample checkout in the hero is an ETB payment, so it shows Ethiopian wallets.
const SAMPLE_WALLETS = ['Telebirr', 'M-Pesa', 'CBE Birr'];
// Wallets in the scheme catalog (packages/go-schemes) across the continent.
const WALLETS = ['M-Pesa', 'MTN MoMo', 'Airtel Money', 'Orange Money', 'Wave', 'Telebirr'];

const PROMISES = ['Built for every African country', 'All of them open in the sandbox', 'Test keys in minutes'];

const STEPS = [
  { title: 'Create an account', body: 'Get test API keys from the dashboard straight away.' },
  { title: 'Integrate in test mode', body: 'Create payments with the REST API and follow them live in the dashboard.' },
  { title: 'Verify and go live', body: 'Submit your business documents (KYC). After approval, switch to live keys.' },
];

const DEV_POINTS = [
  'One REST call makes a checkout; the payer pays in their own currency.',
  'Idempotency keys make retries safe, so a payer is never charged twice.',
  'Every status change arrives as a signed webhook you can verify.',
];

const LEDGER = [
  { account: 'Payer wallet', debit: '5,000.00', credit: '' },
  { account: 'Merchant balance', debit: '', credit: '4,855.00' },
  { account: 'Fees', debit: '', credit: '145.00' },
];

const SAMPLE = `curl https://<your-gateway>/api/v1/checkout/sessions \\
  -H "X-API-Key: sk_test_..." \\
  -H "Idempotency-Key: order-1001" \\
  -H "Content-Type: application/json" \\
  -d '{
    "merchantReference": "order-1001",
    "amount": 500000,
    "currency": "ETB"
  }'`;

const CTA_SIZE = 'h-12 px-6 text-base';

/* ---------- Hero illustration: the checkout, the wallet prompt and the result ---------- */

function HeroVisual() {
  return (
    <div
      role="img"
      aria-label="A checkout for 5,000 Birr paid with Telebirr, the approval prompt on the payer's phone, and the payment marked successful"
      className="relative mx-auto aspect-[6/5] w-full max-w-lg sm:aspect-5/4 lg:max-w-none"
    >
      <div className="absolute top-0 left-0 z-10 w-[82%] rounded-2xl sm:top-[6%] sm:w-[62%] border bg-card p-5 shadow-2xl shadow-primary/10">
        <div className="flex items-center justify-between">
          <span className="text-sm font-semibold">Abebe Coffee</span>
          <span className="rounded-full bg-test-mode/15 px-2 py-0.5 text-xs font-medium">Test</span>
        </div>
        <p className="mt-4 text-xs text-muted-foreground">Amount to pay</p>
        <p className="text-2xl font-semibold tracking-tight tabular-nums sm:text-3xl">ETB 5,000.00</p>
        <div className="mt-4 space-y-2">
          {SAMPLE_WALLETS.map((w, i) => (
            <div key={w} className={cn('flex items-center justify-between rounded-lg border px-3 py-2 text-sm', i === 0 && 'border-primary bg-primary/5')}>
              <span className="flex items-center gap-2">
                <Smartphone className="size-4 text-muted-foreground" />
                {w}
              </span>
              <span className={cn('size-4 rounded-full border', i === 0 && 'border-[5px] border-primary')} />
            </div>
          ))}
        </div>
        <div className="mt-4 flex h-10 items-center justify-center gap-2 rounded-lg bg-primary text-sm font-medium text-primary-foreground">
          <Lock className="size-3.5" /> Pay ETB 5,000.00
        </div>
      </div>

      <div className="absolute top-0 right-0 hidden w-[38%] motion-safe:animate-float sm:block">
        <div className="rounded-4xl border-4 border-foreground/85 bg-background p-2 shadow-2xl">
          <div className="mx-auto mb-3 h-1.5 w-12 rounded-full bg-foreground/20" />
          <div className="rounded-xl border bg-card p-3 text-center">
            <span className="mx-auto flex size-9 items-center justify-center rounded-full bg-primary/10 text-primary">
              <Smartphone className="size-4" />
            </span>
            <p className="mt-2 text-xs font-semibold">Telebirr</p>
            <p className="mt-1 text-xs leading-snug text-muted-foreground">Approve ETB 5,000 to Abebe Coffee?</p>
            <div className="mt-3 grid grid-cols-2 gap-1.5 text-xs font-medium">
              <span className="rounded-md border py-1.5">Decline</span>
              <span className="rounded-md bg-primary py-1.5 text-primary-foreground">Approve</span>
            </div>
          </div>
          <div className="mt-2 space-y-1.5 px-1 pb-2">
            <div className="h-2 w-3/4 rounded-full bg-muted" />
            <div className="h-2 w-1/2 rounded-full bg-muted" />
          </div>
        </div>
      </div>

      <div className="absolute right-0 bottom-0 z-20 w-[88%] rounded-xl sm:right-[4%] sm:bottom-[2%] sm:w-[60%] border bg-card p-3 shadow-xl motion-safe:animate-float motion-safe:[animation-delay:-3.5s]">
        <div className="flex items-center gap-3">
          <span className="flex size-9 shrink-0 items-center justify-center rounded-full bg-success/15 text-success">
            <CircleCheck className="size-5" />
          </span>
          <div className="min-w-0 flex-1">
            <p className="text-sm font-semibold">Payment successful</p>
            <p className="truncate text-xs text-muted-foreground">order-1001 · webhook sent</p>
          </div>
          <span className="text-sm font-semibold tabular-nums">+5,000</span>
        </div>
      </div>
    </div>
  );
}

/* ---------- Feature bento ---------- */

function Tile({ icon: Icon, title, body, className, children }: { icon: LucideIcon; title: string; body: string; className?: string; children?: ReactNode }) {
  return (
    <div className={cn('flex flex-col overflow-hidden rounded-2xl border bg-card p-6 transition-shadow hover:shadow-lg hover:shadow-primary/5', className)}>
      <span className="flex size-10 items-center justify-center rounded-xl bg-primary/10 text-primary ring-1 ring-primary/15">
        <Icon className="size-5" aria-hidden />
      </span>
      <h3 className="mt-5 text-lg font-semibold tracking-tight">{title}</h3>
      <p className="mt-1.5 text-sm text-muted-foreground">{body}</p>
      {children && (
        <div aria-hidden className="mt-6 flex flex-1 flex-col justify-end">
          {children}
        </div>
      )}
    </div>
  );
}

function Features() {
  return (
    <section className="mx-auto w-full max-w-7xl px-4 py-20 sm:px-6 lg:py-28">
      <SectionHeading eyebrow="Platform" title="Everything a payment stack needs, already built" lead="The parts you would otherwise spend months building, in one account." />
      <div className="mt-12 grid gap-4 md:grid-cols-2 lg:grid-cols-6">
        <Tile icon={Smartphone} title="Hosted checkout" body="Send the payer to our page. They pick their country and wallet, read it in their language, and approve on their phone." className="lg:col-span-4">
          <div className="grid gap-2 sm:grid-cols-3">
            {WALLETS.map((w) => (
              <div key={w} className="flex items-center gap-2 rounded-lg border bg-background px-3 py-2.5 text-sm font-medium">
                <span className="size-2 rounded-full bg-success" /> {w}
              </div>
            ))}
          </div>
        </Tile>
        <Tile icon={QrCode} title="QR payments" body="Print one permanent QR code. Customers scan it, type the amount and pay." className="lg:col-span-2">
          <div className="flex justify-center">
            <span className="rounded-xl border bg-background p-3">
              <QrCode className="size-20" strokeWidth={1.25} />
            </span>
          </div>
        </Tile>
        <Tile icon={Database} title="Double-entry ledger" body="Every payment, fee and refund is posted to a ledger, so balances always add up." className="lg:col-span-3">
          <div className="overflow-hidden rounded-lg border bg-background text-xs">
            <div className="grid grid-cols-[1fr_auto_auto] gap-x-4 border-b bg-muted/50 px-3 py-2 font-medium text-muted-foreground">
              <span>Account</span>
              <span className="w-16 text-right">Debit</span>
              <span className="w-16 text-right">Credit</span>
            </div>
            {LEDGER.map((r) => (
              <div key={r.account} className="grid grid-cols-[1fr_auto_auto] gap-x-4 border-b px-3 py-2 tabular-nums last:border-0">
                <span>{r.account}</span>
                <span className="w-16 text-right">{r.debit}</span>
                <span className="w-16 text-right">{r.credit}</span>
              </div>
            ))}
          </div>
        </Tile>
        <Tile icon={ArrowRightLeft} title="Cross-border" body="Collect in the payer’s currency and settle in yours, at a rate locked when the payment is created." className="lg:col-span-3">
          <div className="flex items-center justify-between gap-3 rounded-lg border bg-background p-4">
            <div>
              <p className="text-xs text-muted-foreground">Payer pays</p>
              <p className="font-semibold tabular-nums">KES 1,000</p>
            </div>
            <span className="flex items-center gap-1 rounded-full bg-accent px-2.5 py-1 text-xs font-medium text-accent-foreground">
              <Lock className="size-3" /> Rate locked
            </span>
            <div className="text-right">
              <p className="text-xs text-muted-foreground">You settle in</p>
              <p className="font-semibold">ETB</p>
            </div>
          </div>
        </Tile>
        <Tile icon={Shield} title="Risk rules" body="Payments are checked against your rules and limits before they reach a provider." className="lg:col-span-2" />
        <Tile icon={Webhook} title="Signed webhooks" body="Get an event when a payment changes, signed so you can verify it came from us." className="lg:col-span-2" />
        <Tile icon={FlaskConical} title="Test mode" body="Build against test keys and sandbox providers. No real money moves until you go live." className="md:col-span-2" />
      </div>
    </section>
  );
}

/* ---------- Developers ---------- */

function Developers() {
  return (
    <section className="border-y bg-muted/40">
      <div className="mx-auto grid max-w-7xl gap-12 px-4 py-20 sm:px-6 lg:grid-cols-2 lg:items-center lg:py-28">
        <div>
          <SectionHeading eyebrow="For developers" title="Your first payment in one request" lead="A small, predictable REST API, with test keys from day one." />
          <ul className="mt-8 space-y-4">
            {DEV_POINTS.map((p) => (
              <li key={p} className="flex gap-3">
                <span className="mt-0.5 flex size-5 shrink-0 items-center justify-center rounded-full bg-primary text-primary-foreground">
                  <Check className="size-3" aria-hidden />
                </span>
                <span className="text-muted-foreground">{p}</span>
              </li>
            ))}
          </ul>
          <div className="mt-8 flex flex-wrap gap-3">
            <Link to="/docs/quickstart" className={cn(buttonVariants(), 'h-11 px-5')}>
              <BookOpen aria-hidden /> Quickstart
            </Link>
            <Link to="/docs/api" className={cn(buttonVariants({ variant: 'outline' }), 'h-11 bg-background px-5')}>
              API reference <ArrowRight aria-hidden />
            </Link>
          </div>
        </div>
        <figure className="min-w-0 overflow-hidden rounded-2xl border bg-card shadow-2xl shadow-primary/10">
          <figcaption className="flex items-center gap-3 border-b px-4 py-3">
            <span className="flex gap-1.5" aria-hidden>
              <span className="size-3 rounded-full bg-destructive/70" />
              <span className="size-3 rounded-full bg-warning/80" />
              <span className="size-3 rounded-full bg-success/70" />
            </span>
            <span className="text-xs font-medium text-muted-foreground">Make a checkout</span>
          </figcaption>
          <pre className="overflow-x-auto p-5 font-mono text-xs leading-relaxed sm:text-sm">
            <code>{SAMPLE}</code>
          </pre>
          <div className="flex items-center gap-2 border-t bg-muted/40 px-5 py-3 font-mono text-xs">
            <span className="rounded bg-success px-1.5 py-0.5 font-semibold text-success-foreground">201</span>
            <span className="text-muted-foreground">{'{ "url": "https://…/checkout/s/…", … }'}</span>
          </div>
        </figure>
      </div>
    </section>
  );
}

/* ---------- Page ---------- */

export default function LandingPage() {
  return (
    <>
      <section className="relative isolate overflow-hidden border-b">
        <Backdrop />
        <div className="mx-auto grid max-w-7xl gap-14 px-4 pt-16 pb-20 sm:px-6 lg:grid-cols-[1.05fr_1fr] lg:items-center lg:pt-24 lg:pb-28">
          <div>
            <Link
              to="/docs/sandbox"
              className="inline-flex items-center gap-2 rounded-full border bg-background/70 py-1 pr-3 pl-1 text-sm backdrop-blur transition-colors hover:bg-muted"
            >
              <span className="rounded-full bg-primary px-2 py-0.5 text-xs font-semibold text-primary-foreground">Sandbox</span>
              Try every payment flow with test keys
              <ArrowRight className="size-3.5" aria-hidden />
            </Link>
            <h1 className="mt-6 text-5xl font-semibold tracking-tighter text-balance sm:text-6xl lg:text-7xl">
              Payments for Africa, <span className="bg-linear-to-r from-primary to-chart-4 bg-clip-text text-transparent">made simple.</span>
            </h1>
            <p className="mt-6 max-w-xl text-lg text-muted-foreground sm:text-xl">
              Your customers pay from their country, with their wallet, in their currency. You are paid in yours. One API, one hosted checkout, one dashboard.
            </p>
            <div className="mt-8 flex flex-wrap gap-3">
              <Link to="/login?mode=signup" className={cn(buttonVariants(), CTA_SIZE, 'shadow-lg shadow-primary/25')}>
                Get started <ArrowRight aria-hidden />
              </Link>
              <Link to="/docs/quickstart" className={cn(buttonVariants({ variant: 'outline' }), CTA_SIZE, 'bg-background/70 backdrop-blur')}>
                <BookOpen aria-hidden /> Read the docs
              </Link>
            </div>
            <ul className="mt-8 flex flex-wrap gap-x-6 gap-y-2 text-sm text-muted-foreground">
              {PROMISES.map((p) => (
                <li key={p} className="flex items-center gap-1.5">
                  <BadgeCheck className="size-4 text-primary" aria-hidden /> {p}
                </li>
              ))}
            </ul>
          </div>
          <HeroVisual />
        </div>
      </section>

      <section aria-label="Supported payment methods" className="border-b">
        <div className="mx-auto flex max-w-7xl flex-col items-center gap-6 px-4 py-10 sm:flex-row sm:justify-between sm:px-6">
          <p className="text-sm font-medium text-muted-foreground">Mobile wallets across Africa</p>
          <ul className="flex flex-wrap items-center justify-center gap-x-10 gap-y-3">
            {[...WALLETS, 'QR code'].map((w) => (
              <li key={w} className="text-xl font-semibold tracking-tight text-muted-foreground">
                {w}
              </li>
            ))}
          </ul>
        </div>
      </section>

      <Features />
      <Developers />

      <Steps eyebrow="Get started" title="Live in three steps" steps={STEPS} />
      <ClosingCta />
    </>
  );
}

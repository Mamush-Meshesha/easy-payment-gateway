import { useState } from 'react';
import { useDispatch, useSelector } from 'react-redux';
import { Link, useLocation, useNavigate, useSearchParams } from 'react-router-dom';
import { Check, CircleCheck, Smartphone } from 'lucide-react';
import { SUPPORT_EMAIL } from '@/components/public/siteNav';
import { Logo } from '@/components/shell/Logo';
import { ThemeToggle } from '@/components/theme/ThemeToggle';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { describeError } from '@/lib/errors';
import { httpJson } from '@/lib/http';
import { cn } from '@/lib/utils';
import { homePath, userFromLogin, type LoginUser } from '@/lib/session';
import { setCredentials } from '@/store/slices/authSlice';
import type { RootState } from '@/store/store';

/** Same minimum auth-service enforces. */
const MIN_PASSWORD = 8;

/** Seeded accounts for local development (see .env.example); never in production builds. */
const DEV_DEMO_ACCOUNTS = import.meta.env.DEV
  ? [
      { label: 'Merchant', email: import.meta.env.VITE_DEMO_MERCHANT_EMAIL, password: import.meta.env.VITE_DEMO_PASSWORD },
      { label: 'Platform admin', email: import.meta.env.VITE_DEMO_ADMIN_EMAIL, password: import.meta.env.VITE_DEMO_PASSWORD },
    ].filter((a): a is { label: string; email: string; password: string } => Boolean(a.email && a.password))
  : [];

interface AuthResult {
  accessToken: string;
  refreshToken: string;
  user: LoginUser;
}

export default function Login() {
  const dispatch = useDispatch();
  const navigate = useNavigate();
  const location = useLocation();
  const [params] = useSearchParams();
  const signup = params.get('mode') === 'signup';
  const sessionExpired = useSelector((s: RootState) => s.auth.logoutReason === 'expired');
  const returnTo = (location.state as { from?: { pathname?: string } } | null)?.from?.pathname;

  const [f, setF] = useState({ firstName: '', lastName: '', businessName: '', email: '', password: '', confirm: '' });
  const set = (k: keyof typeof f) => (e: React.ChangeEvent<HTMLInputElement>) => setF((x) => ({ ...x, [k]: e.target.value }));
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');

  const problem = !signup
    ? null
    : f.password.length > 0 && f.password.length < MIN_PASSWORD
      ? `Use at least ${MIN_PASSWORD} characters`
      : f.confirm && f.confirm !== f.password
        ? 'The passwords do not match'
        : null;

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (busy || problem) return;
    setBusy(true);
    setError('');
    try {
      const body = signup
        ? { firstName: f.firstName.trim(), lastName: f.lastName.trim(), businessName: f.businessName.trim(), email: f.email.trim(), password: f.password }
        : { email: f.email.trim(), password: f.password };
      const data = await httpJson<AuthResult>(signup ? '/api/v1/auth/register-merchant' : '/api/v1/auth/login', {
        auth: false,
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(body),
      });
      const user = userFromLogin(data.user);
      dispatch(setCredentials({ user, accessToken: data.accessToken, refreshToken: data.refreshToken }));
      navigate(returnTo || homePath(user), { replace: true });
    } catch (err) {
      setError(describeError(err).message);
      setBusy(false);
    }
  };

  return (
    <div className="grid min-h-svh lg:grid-cols-[1fr_minmax(0,40rem)]">
      <div className="flex flex-col">
        <header className="flex items-center justify-between p-4 sm:px-8">
          <Link to="/" aria-label="EasyPay home" className="rounded-md focus-visible:ring-3 focus-visible:ring-ring/50 focus-visible:outline-none">
            <Logo />
          </Link>
          <ThemeToggle />
        </header>

        <main className="flex flex-1 items-start justify-center px-4 pt-8 pb-12 sm:items-center sm:px-8 sm:pt-0">
          <div className="w-full max-w-sm">
            <nav aria-label="Account" className="mb-8 grid grid-cols-2 rounded-xl border bg-muted/60 p-1 text-sm font-medium">
              {[
                { to: '/login', label: 'Sign in', active: !signup },
                { to: '/login?mode=signup', label: 'Create account', active: signup },
              ].map((t) => (
                <Link
                  key={t.to}
                  to={t.to}
                  aria-current={t.active ? 'page' : undefined}
                  className={cn(
                    'rounded-lg px-3 py-2 text-center transition-colors',
                    t.active ? 'bg-background text-foreground shadow-sm' : 'text-muted-foreground hover:text-foreground',
                  )}
                >
                  {t.label}
                </Link>
              ))}
            </nav>

            <h1 className="text-3xl font-semibold tracking-tight">{signup ? 'Create your merchant account' : 'Welcome back'}</h1>
            <p className="mt-2 text-muted-foreground">
              {signup ? 'You start in test mode. Live payments open once your business is verified.' : 'Sign in with the email you were registered or invited with.'}
            </p>

            {sessionExpired && !error && (
              <p role="status" className="mt-4 rounded-md border border-warning/30 bg-warning/10 px-3 py-2 text-sm dark:text-warning">
                Your session expired. Sign in again to continue.
              </p>
            )}
            {error && (
              <p role="alert" className="mt-4 rounded-md border border-destructive/25 bg-destructive/10 px-3 py-2 text-sm text-destructive">
                {error}
              </p>
            )}

            <form onSubmit={submit} className="mt-6 grid gap-4 [&_input]:h-10">
              {signup && (
                <>
                  <div className="grid grid-cols-2 gap-3">
                    <div className="grid gap-1.5">
                      <Label htmlFor="firstName">First name</Label>
                      <Input id="firstName" autoComplete="given-name" value={f.firstName} onChange={set('firstName')} required />
                    </div>
                    <div className="grid gap-1.5">
                      <Label htmlFor="lastName">Last name</Label>
                      <Input id="lastName" autoComplete="family-name" value={f.lastName} onChange={set('lastName')} required />
                    </div>
                  </div>
                  <div className="grid gap-1.5">
                    <Label htmlFor="businessName">Business name</Label>
                    <Input id="businessName" autoComplete="organization" value={f.businessName} onChange={set('businessName')} required />
                  </div>
                </>
              )}
              <div className="grid gap-1.5">
                <Label htmlFor="email">Email</Label>
                <Input id="email" type="email" autoComplete="email" value={f.email} onChange={set('email')} required autoFocus={!signup} />
              </div>
              <div className="grid gap-1.5">
                <Label htmlFor="password">Password</Label>
                <Input
                  id="password"
                  type="password"
                  autoComplete={signup ? 'new-password' : 'current-password'}
                  value={f.password}
                  onChange={set('password')}
                  minLength={signup ? MIN_PASSWORD : undefined}
                  required
                />
                {signup && <p className="text-xs text-muted-foreground">At least {MIN_PASSWORD} characters.</p>}
              </div>
              {signup && (
                <div className="grid gap-1.5">
                  <Label htmlFor="confirm">Confirm password</Label>
                  <Input id="confirm" type="password" autoComplete="new-password" value={f.confirm} onChange={set('confirm')} required aria-invalid={Boolean(problem) || undefined} />
                </div>
              )}
              {problem && <p className="text-sm text-destructive">{problem}.</p>}

              <Button type="submit" size="lg" className="mt-1 h-11 text-base" disabled={busy || Boolean(problem)}>
                {busy ? (signup ? 'Creating account…' : 'Signing in…') : signup ? 'Create account' : 'Sign in'}
              </Button>
            </form>

            {!signup && SUPPORT_EMAIL && (
              <p className="mt-4 text-sm text-muted-foreground">
                Forgot your password? Email{' '}
                <a className="font-medium text-foreground underline-offset-4 hover:underline" href={`mailto:${SUPPORT_EMAIL}`}>
                  {SUPPORT_EMAIL}
                </a>
                .
              </p>
            )}

            {DEV_DEMO_ACCOUNTS.length > 0 && !signup && (
              <div className="mt-5 border-t pt-4">
                <p className="mb-2 text-xs font-medium text-muted-foreground">Local dev: seeded accounts</p>
                <div className="grid grid-cols-2 gap-2">
                  {DEV_DEMO_ACCOUNTS.map((a) => (
                    <Button key={a.label} type="button" variant="outline" size="sm" onClick={() => setF((x) => ({ ...x, email: a.email, password: a.password }))}>
                      {a.label}
                    </Button>
                  ))}
                </div>
              </div>
            )}

          </div>
        </main>

        <p className="pb-8 text-center text-xs text-muted-foreground">© {new Date().getFullYear()} EasyPay</p>
      </div>

      <BrandPanel signup={signup} />
    </div>
  );
}

const PANEL_POINTS = ['Payers in other countries pay in their own currency', 'Test keys straight away, no real money', 'Every payment, refund and payout in one ledger'];

/** The blue side panel on wide screens: what EasyPay does, and a payment going through. */
function BrandPanel({ signup }: { signup: boolean }) {
  return (
    <aside className="relative isolate hidden overflow-hidden bg-primary p-12 text-primary-foreground lg:flex lg:flex-col lg:justify-center lg:gap-16">
      <div aria-hidden className="absolute inset-0 -z-10 bg-[radial-gradient(70%_60%_at_100%_0%,color-mix(in_oklab,var(--primary-foreground)_22%,transparent),transparent),radial-gradient(60%_50%_at_0%_100%,color-mix(in_oklab,var(--chart-4)_45%,transparent),transparent)]" />
      <div aria-hidden className="absolute inset-0 -z-10 bg-[linear-gradient(to_right,color-mix(in_oklab,var(--primary-foreground)_8%,transparent)_1px,transparent_1px),linear-gradient(to_bottom,color-mix(in_oklab,var(--primary-foreground)_8%,transparent)_1px,transparent_1px)] bg-size-[48px_48px]" />

      <div>
        <p className="text-sm font-semibold tracking-wide uppercase">{signup ? 'Start in test mode' : 'EasyPay'}</p>
        <h2 className="mt-4 max-w-md text-4xl font-semibold tracking-tight text-balance">Payments for Africa, made simple.</h2>
        <ul className="mt-8 space-y-3">
          {PANEL_POINTS.map((p) => (
            <li key={p} className="flex items-center gap-3">
              <span className="flex size-6 shrink-0 items-center justify-center rounded-full bg-primary-foreground/15">
                <Check className="size-3.5" aria-hidden />
              </span>
              {p}
            </li>
          ))}
        </ul>
      </div>

      <div aria-hidden className="relative h-56 max-w-md">
        <div className="absolute top-0 left-0 w-72 rounded-2xl bg-card p-5 text-card-foreground shadow-2xl motion-safe:animate-float">
          <p className="text-xs text-muted-foreground">Amount to pay</p>
          <p className="text-2xl font-semibold tracking-tight tabular-nums">ETB 1,250.00</p>
          <div className="mt-3 flex items-center justify-between rounded-lg border border-primary bg-primary/5 px-3 py-2 text-sm">
            <span className="flex items-center gap-2">
              <Smartphone className="size-4 text-muted-foreground" /> Telebirr
            </span>
            <span className="size-4 rounded-full border-[5px] border-primary" />
          </div>
        </div>
        <div className="absolute right-0 bottom-0 w-64 rounded-xl bg-card p-3 text-card-foreground shadow-2xl motion-safe:animate-float motion-safe:[animation-delay:-3.5s]">
          <div className="flex items-center gap-3">
            <span className="flex size-9 items-center justify-center rounded-full bg-success/15 text-success">
              <CircleCheck className="size-5" />
            </span>
            <div>
              <p className="text-sm font-semibold">Payment successful</p>
              <p className="text-xs text-muted-foreground">Settled to your balance</p>
            </div>
          </div>
        </div>
      </div>
    </aside>
  );
}

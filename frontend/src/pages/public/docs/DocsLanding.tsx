import { Link } from 'react-router-dom';
import { ArrowRight } from 'lucide-react';
import { DocsPage } from '@/components/public/DocsPage';
import { SITE_NAV } from '@/components/public/siteNav';

const SECTIONS = (SITE_NAV.find((s) => s.label === 'Developers')?.links ?? []).filter((l) => l.to !== '/docs');
const [START, ...REST] = SECTIONS;

export default function DocsLanding() {
  return (
    <DocsPage title="Documentation" lead="Everything you need to take payments with the EasyPay API.">
      {START && (
        <Link
          to={START.to}
          className="group relative isolate block overflow-hidden rounded-2xl bg-primary p-8 text-primary-foreground shadow-xl shadow-primary/20"
        >
          <div aria-hidden className="absolute inset-0 -z-10 bg-[radial-gradient(60%_90%_at_100%_0%,color-mix(in_oklab,var(--primary-foreground)_22%,transparent),transparent)]" />
          <START.icon className="size-6" aria-hidden />
          <h2 className="mt-4 text-2xl font-semibold tracking-tight">{START.label}</h2>
          <p className="mt-1 max-w-md">{START.description} Create a test key, send one request and confirm it by webhook.</p>
          <span className="mt-6 inline-flex items-center gap-1.5 text-sm font-semibold">
            Start building <ArrowRight className="size-4 transition-transform group-hover:translate-x-1" aria-hidden />
          </span>
        </Link>
      )}
      <div className="grid gap-4 sm:grid-cols-2">
        {REST.map(({ to, label, description, icon: Icon }) => (
          <Link key={to} to={to} className="group rounded-2xl border bg-card p-6 transition-all hover:border-primary/40 hover:shadow-lg hover:shadow-primary/5">
            <span className="flex size-10 items-center justify-center rounded-xl bg-primary/10 text-primary ring-1 ring-primary/15">
              <Icon className="size-5" aria-hidden />
            </span>
            <h2 className="mt-5 flex items-center gap-1.5 text-lg font-semibold tracking-tight">
              {label}
              <ArrowRight className="size-4 text-muted-foreground transition-transform group-hover:translate-x-1 group-hover:text-primary" aria-hidden />
            </h2>
            <p className="mt-1 text-sm text-muted-foreground">{description}</p>
          </Link>
        ))}
      </div>
    </DocsPage>
  );
}

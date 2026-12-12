import { Link } from 'react-router-dom';
import { PAYER_LINKS, SITE_NAV } from '@/components/public/siteNav';

const COLUMNS = [...SITE_NAV, { label: 'Pay', links: PAYER_LINKS }];

export default function Footer() {
  return (
    <footer className="border-t bg-muted/40">
      <div className="mx-auto max-w-7xl px-4 py-12 sm:px-6">
        <div className="grid grid-cols-2 gap-8 sm:grid-cols-3 lg:grid-cols-6">
          <div className="col-span-2 sm:col-span-3 lg:col-span-1">
            <Link to="/" className="flex items-center gap-2 font-semibold tracking-tight">
              <span className="flex size-7 items-center justify-center rounded-md bg-primary text-sm font-bold text-primary-foreground" aria-hidden>
                E
              </span>
              EasyPay
            </Link>
            <p className="mt-3 max-w-xs text-sm text-muted-foreground">Accept mobile-wallet payments in Ethiopia and settle across borders.</p>
          </div>
          {COLUMNS.map((col) => (
            <nav key={col.label} aria-label={col.label}>
              <h2 className="text-sm font-semibold">{col.label}</h2>
              <ul className="mt-3 space-y-2 text-sm">
                {col.links.map((l) => (
                  <li key={l.to}>
                    <Link to={l.to} className="text-muted-foreground transition-colors hover:text-foreground">
                      {l.label}
                    </Link>
                  </li>
                ))}
              </ul>
            </nav>
          ))}
        </div>
        <p className="mt-10 border-t pt-6 text-sm text-muted-foreground">© {new Date().getFullYear()} EasyPay</p>
      </div>
    </footer>
  );
}

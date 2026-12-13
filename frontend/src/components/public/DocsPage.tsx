import { useCallback, useState, type ReactNode } from 'react';
import { Link, NavLink, useLocation } from 'react-router-dom';
import { ArrowLeft, ArrowRight, ChevronRight } from 'lucide-react';
import { CopyButton } from '@/components/patterns/CopyButton';
import { SITE_NAV } from '@/components/public/siteNav';
import { cn } from '@/lib/utils';

const DOCS = SITE_NAV.find((s) => s.label === 'Developers')?.links ?? [];

const slug = (text: string) =>
  text
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, '-')
    .replace(/^-|-$/g, '');

interface Heading {
  id: string;
  text: string;
}

/** The article's h2 headings and the one in view; attach `ref` to the article. */
function useHeadings() {
  const [headings, setHeadings] = useState<Heading[]>([]);
  const [active, setActive] = useState('');

  const ref = useCallback((article: HTMLElement | null) => {
    if (!article) return;
    const els = Array.from(article.querySelectorAll<HTMLHeadingElement>('h2[id]'));
    setHeadings(els.map((el) => ({ id: el.id, text: el.textContent ?? '' })));
    const observer = new IntersectionObserver(
      (entries) => {
        const visible = entries.filter((e) => e.isIntersecting).sort((a, b) => a.boundingClientRect.top - b.boundingClientRect.top);
        if (visible[0]) setActive(visible[0].target.id);
      },
      { rootMargin: '-80px 0px -65% 0px' },
    );
    els.forEach((el) => observer.observe(el));
    return () => observer.disconnect();
  }, []);

  return { ref, headings, active };
}

function Sidebar() {
  return (
    <nav aria-label="Documentation" className="-mx-4 mb-8 overflow-x-auto border-b px-4 pb-3 lg:mx-0 lg:mb-0 lg:overflow-visible lg:border-0 lg:px-0 lg:pb-0">
      <p className="mb-3 hidden px-3 text-xs font-semibold tracking-wide text-muted-foreground uppercase lg:block">Documentation</p>
      <ul className="flex gap-1 lg:sticky lg:top-24 lg:flex-col">
        {DOCS.map(({ to, label, icon: Icon }) => (
          <li key={to}>
            <NavLink
              to={to}
              end
              className={({ isActive }) =>
                cn(
                  'flex items-center gap-2.5 rounded-lg px-3 py-2 text-sm whitespace-nowrap transition-colors',
                  isActive ? 'bg-accent font-medium text-accent-foreground' : 'text-muted-foreground hover:bg-muted hover:text-foreground',
                )
              }
            >
              <Icon className="size-4 shrink-0" aria-hidden />
              {label}
            </NavLink>
          </li>
        ))}
      </ul>
    </nav>
  );
}

function OnThisPage({ headings, active }: { headings: Heading[]; active: string }) {
  if (headings.length < 2) return null;
  return (
    <nav aria-label="On this page" className="hidden xl:block">
      <div className="sticky top-24">
        <p className="mb-3 text-xs font-semibold tracking-wide text-muted-foreground uppercase">On this page</p>
        <ul className="space-y-1 border-l text-sm">
          {headings.map((h) => (
            <li key={h.id}>
              <a
                href={`#${h.id}`}
                aria-current={active === h.id ? 'location' : undefined}
                className={cn(
                  '-ml-px block border-l py-1 pl-4 transition-colors',
                  active === h.id ? 'border-primary font-medium text-foreground' : 'border-transparent text-muted-foreground hover:text-foreground',
                )}
              >
                {h.text}
              </a>
            </li>
          ))}
        </ul>
      </div>
    </nav>
  );
}

/** Previous and next guide, in sidebar order. */
function Pager() {
  const { pathname } = useLocation();
  const i = DOCS.findIndex((d) => d.to === pathname);
  if (i < 1) return null; // not a guide, or the docs home
  const prev = DOCS[i - 1];
  const next = DOCS[i + 1];
  const card = 'group flex flex-col gap-1 rounded-xl border bg-card p-4 transition-colors hover:border-primary/40 hover:bg-accent/40';
  return (
    <nav aria-label="Pagination" className="grid gap-4 border-t pt-8 sm:grid-cols-2">
      {prev ? (
        <Link to={prev.to} className={card}>
          <span className="flex items-center gap-1 text-xs text-muted-foreground">
            <ArrowLeft className="size-3.5 transition-transform group-hover:-translate-x-0.5" aria-hidden /> Previous
          </span>
          <span className="font-medium">{prev.label}</span>
        </Link>
      ) : (
        <span />
      )}
      {next && (
        <Link to={next.to} className={cn(card, 'text-right')}>
          <span className="flex items-center justify-end gap-1 text-xs text-muted-foreground">
            Next <ArrowRight className="size-3.5 transition-transform group-hover:translate-x-0.5" aria-hidden />
          </span>
          <span className="font-medium">{next.label}</span>
        </Link>
      )}
    </nav>
  );
}

/** Docs layout: guide list (tabs on phones, a sidebar on desktop), the article, and "On this page" on wide screens. */
export function DocsPage({ title, lead, children }: { title: string; lead: string; children: ReactNode }) {
  const { ref, headings, active } = useHeadings();
  const { pathname } = useLocation();
  return (
    <div className="mx-auto w-full max-w-7xl px-4 py-10 sm:px-6 lg:grid lg:grid-cols-[14rem_minmax(0,1fr)] lg:gap-12 lg:py-14 xl:grid-cols-[14rem_minmax(0,1fr)_12rem]">
      <Sidebar />
      <article ref={ref} className="min-w-0 space-y-10">
        <header className="space-y-3 border-b pb-8">
          {pathname !== '/docs' && (
            <p className="flex items-center gap-1 text-sm text-muted-foreground">
              <Link to="/docs" className="hover:text-foreground">
                Docs
              </Link>
              <ChevronRight className="size-3.5" aria-hidden />
              <span className="text-foreground">{title}</span>
            </p>
          )}
          <h1 className="text-3xl font-semibold tracking-tight sm:text-4xl">{title}</h1>
          <p className="max-w-2xl text-lg text-muted-foreground">{lead}</p>
        </header>
        {children}
        <Pager />
      </article>
      <OnThisPage headings={headings} active={active} />
    </div>
  );
}

export function DocSection({ title, children }: { title: string; children: ReactNode }) {
  return (
    <section className="space-y-4">
      <h2 id={slug(title)} className="scroll-mt-24 text-xl font-semibold tracking-tight sm:text-2xl">
        {title}
      </h2>
      <div className="space-y-4 leading-relaxed text-muted-foreground [&_strong]:text-foreground">{children}</div>
    </section>
  );
}

export function Code({ children, label }: { children: string; label?: string }) {
  return (
    <figure className="overflow-hidden rounded-xl border bg-card shadow-sm">
      <figcaption className="flex items-center gap-3 border-b bg-muted/40 py-1.5 pr-2 pl-4">
        <span className="flex gap-1.5" aria-hidden>
          <span className="size-2.5 rounded-full bg-border" />
          <span className="size-2.5 rounded-full bg-border" />
          <span className="size-2.5 rounded-full bg-border" />
        </span>
        <span className="text-xs font-medium text-muted-foreground">{label ?? 'Example'}</span>
        <CopyButton value={children} label={`Copy ${label ?? 'code'}`} className="ml-auto" />
      </figcaption>
      <pre className="overflow-x-auto p-4 font-mono text-xs leading-relaxed text-foreground sm:text-sm">
        <code>{children}</code>
      </pre>
    </figure>
  );
}

/** Inline code. */
export function C({ children }: { children: ReactNode }) {
  return <code className="rounded-md border bg-muted px-1.5 py-0.5 font-mono text-[0.85em] text-foreground">{children}</code>;
}

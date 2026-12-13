import type { LucideIcon } from 'lucide-react';
import { CornerDownLeft, CreditCard, FlaskConical, Moon, Search, ShieldCheck, Store } from 'lucide-react';
import { useMemo, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { Dialog, DialogContent, DialogTitle } from '@/components/ui/dialog';
import { useTheme } from '@/components/theme/ThemeProvider';
import { useAppDispatch, useCan, useSession } from '@/hooks/useSession';
import { merchantLabel } from '@/lib/session';
import { cn } from '@/lib/utils';
import { selectMerchant } from '@/store/slices/authSlice';
import { setEnvironment } from '@/store/slices/workspaceSlice';
import type { NavSection } from './nav';

interface Command {
  id: string;
  label: string;
  group: string;
  icon: LucideIcon;
  keywords?: string;
  run: () => void;
}

/** A payment id typed into the palette: our `pay_…` ids or a UUID. */
const PAYMENT_ID = /^(pay_[A-Za-z0-9]+|[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12})$/i;

interface CommandPaletteProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  nav: NavSection[];
  scope: 'merchant' | 'admin';
}

/** ⌘K / Ctrl+K: jump to a page, open a payment by id, switch workspace or mode. */
export function CommandPalette({ open, onOpenChange, nav, scope }: CommandPaletteProps) {
  const [query, setQuery] = useState('');
  const [index, setIndex] = useState(0);
  const navigate = useNavigate();
  const dispatch = useAppDispatch();
  const can = useCan();
  const { user, isTest } = useSession();
  const { resolvedTheme, setTheme } = useTheme();

  const commands = useMemo<Command[]>(() => {
    const list: Command[] = nav.flatMap((s) =>
      s.items.map((i) => ({
        id: `nav:${i.to}`,
        label: i.label,
        group: 'Pages',
        icon: i.icon,
        keywords: `${s.label ?? ''} ${i.keywords ?? ''}`,
        run: () => navigate(i.to),
      })),
    );
    list.push({
      id: 'mode',
      label: isTest ? 'Switch to live mode' : 'Switch to test mode',
      group: 'Actions',
      icon: FlaskConical,
      keywords: 'sandbox environment',
      run: () => dispatch(setEnvironment(isTest ? 'LIVE' : 'TEST')),
    });
    list.push({
      id: 'theme',
      label: resolvedTheme === 'dark' ? 'Use light theme' : 'Use dark theme',
      group: 'Actions',
      icon: Moon,
      keywords: 'appearance',
      run: () => setTheme(resolvedTheme === 'dark' ? 'light' : 'dark'),
    });
    for (const m of user?.memberships ?? []) {
      if (scope === 'merchant' && m.merchantId === user?.merchantId) continue;
      list.push({
        id: `ws:${m.merchantId}`,
        label: `Switch to ${merchantLabel(m)}`,
        group: 'Workspaces',
        icon: Store,
        keywords: 'merchant workspace',
        run: () => {
          dispatch(selectMerchant(m.merchantId));
          navigate('/dashboard');
        },
      });
    }
    if (user?.isPlatformAdmin && scope !== 'admin') {
      list.push({ id: 'ws:admin', label: 'Platform admin console', group: 'Workspaces', icon: ShieldCheck, run: () => navigate('/admin') });
    }
    return list;
  }, [nav, scope, isTest, resolvedTheme, user, navigate, dispatch, setTheme]);

  const q = query.trim();
  const results = useMemo(() => {
    const words = q.toLowerCase().split(/\s+/).filter(Boolean);
    const matched = commands.filter((c) => {
      const hay = `${c.label} ${c.group} ${c.keywords ?? ''}`.toLowerCase();
      return words.every((w) => hay.includes(w));
    });
    if (PAYMENT_ID.test(q) && can('payments.read')) {
      const base = scope === 'admin' ? '/admin/payments' : '/dashboard/payments';
      matched.unshift({ id: 'pay', label: `Open payment ${q}`, group: 'Search', icon: CreditCard, run: () => navigate(`${base}/${q}`) });
    }
    return matched;
  }, [commands, q, can, scope, navigate]);

  const active = Math.min(index, Math.max(results.length - 1, 0));

  const run = (c: Command | undefined) => {
    if (!c) return;
    onOpenChange(false);
    c.run();
  };

  /** Highlights a result and keeps it in view in the scrolling list. */
  const highlight = (i: number) => {
    setIndex(i);
    const c = results[i];
    if (c) document.getElementById(`cmd-${c.id}`)?.scrollIntoView({ block: 'nearest' });
  };

  const onKeyDown = (e: React.KeyboardEvent) => {
    if (e.key === 'ArrowDown') {
      e.preventDefault();
      highlight((active + 1) % Math.max(results.length, 1));
    } else if (e.key === 'ArrowUp') {
      e.preventDefault();
      highlight((active - 1 + results.length) % Math.max(results.length, 1));
    } else if (e.key === 'Enter') {
      e.preventDefault();
      run(results[active]);
    }
  };

  return (
    <Dialog
      open={open}
      onOpenChange={(o) => {
        onOpenChange(o);
        if (!o) {
          setQuery('');
          setIndex(0);
        }
      }}
    >
      <DialogContent showCloseButton={false} className="top-[15vh] translate-y-0 gap-0 overflow-hidden p-0 sm:max-w-lg">
        <DialogTitle className="sr-only">Search</DialogTitle>
        <div className="flex items-center gap-2 border-b px-3">
          <Search className="size-4 text-muted-foreground" aria-hidden />
          <input
            autoFocus
            value={query}
            onChange={(e) => {
              setQuery(e.target.value);
              setIndex(0);
            }}
            onKeyDown={onKeyDown}
            placeholder="Search pages, or paste a payment ID…"
            role="combobox"
            aria-label="Search"
            aria-expanded="true"
            aria-autocomplete="list"
            aria-controls="command-results"
            aria-activedescendant={results[active] ? `cmd-${results[active].id}` : undefined}
            className="h-11 flex-1 bg-transparent text-sm outline-none placeholder:text-muted-foreground"
          />
          <kbd className="hidden rounded border px-1.5 text-[0.7rem] text-muted-foreground sm:inline">Esc</kbd>
        </div>
        {results.length === 0 && (
          <p role="status" className="px-3 py-8 text-center text-sm text-muted-foreground">
            No results for “{q}”.
          </p>
        )}
        <ul id="command-results" role="listbox" aria-label="Search results" className="max-h-80 overflow-y-auto p-1.5 empty:hidden">
          {results.map((c, i) => {
            const header = c.group !== results[i - 1]?.group ? c.group : null;
            return (
              <li key={c.id} role="presentation">
                {header && <p className="px-2 pt-2 pb-1 text-xs font-medium text-muted-foreground">{header}</p>}
                <div
                  id={`cmd-${c.id}`}
                  role="option"
                  aria-selected={i === active}
                  onMouseMove={() => setIndex(i)}
                  onClick={() => run(c)}
                  className={cn(
                    'flex cursor-pointer items-center gap-2.5 rounded-md px-2 py-2 text-sm',
                    i === active && 'bg-accent text-accent-foreground',
                  )}
                >
                  <c.icon className="size-4 text-muted-foreground" aria-hidden />
                  <span className="flex-1 truncate">{c.label}</span>
                  {i === active && <CornerDownLeft className="size-3.5 text-muted-foreground" aria-hidden />}
                </div>
              </li>
            );
          })}
        </ul>
      </DialogContent>
    </Dialog>
  );
}

import { Menu, PanelLeftClose, PanelLeftOpen, Search } from 'lucide-react';
import { Suspense, useState } from 'react';
import { Outlet, useLocation } from 'react-router-dom';
import { PageLoader } from '@/components/patterns/PageLoader';
import { ThemeToggle } from '@/components/theme/ThemeToggle';
import { Button } from '@/components/ui/button';
import { TooltipProvider } from '@/components/ui/tooltip';
import { Sheet, SheetContent, SheetTitle } from '@/components/ui/sheet';
import { useCan, useSession } from '@/hooks/useSession';
import { cn } from '@/lib/utils';
import { useCommandShortcut } from '@/hooks/useCommandShortcut';
import { CommandPalette } from './CommandPalette';
import { visibleNav, type NavSection } from './nav';
import { NotificationsMenu } from './NotificationsMenu';
import { Logo } from './Logo';
import { SidebarNav } from './Sidebar';
import { TestModeBanner, TestModeToggle } from './TestMode';
import { UserMenu } from './UserMenu';
import { WorkspaceSwitcher } from './WorkspaceSwitcher';

const COLLAPSED_KEY = 'easypay-sidebar-collapsed';

interface AppShellProps {
  nav: NavSection[];
  /** merchant: one tenant; admin: platform console across tenants. Both switch TEST/LIVE. */
  scope: 'merchant' | 'admin';
}

/**
 * The signed-in layout: sidebar (drawer below lg), top bar with workspace,
 * search, test mode, notifications and account, and the routed page.
 */
export function AppShell({ nav, scope }: AppShellProps) {
  const can = useCan();
  const { user, environment } = useSession();
  const location = useLocation();
  const [collapsed, setCollapsed] = useState(() => localStorage.getItem(COLLAPSED_KEY) === '1');
  const [drawerOpen, setDrawerOpen] = useState(false);
  const [paletteOpen, setPaletteOpen] = useState(false);
  useCommandShortcut(setPaletteOpen);

  const sections = scope === 'admin' ? nav : visibleNav(nav, can);
  const isMac = typeof navigator !== 'undefined' && /Mac|iPhone|iPad/.test(navigator.platform);

  const toggleCollapsed = () => {
    setCollapsed((c) => {
      localStorage.setItem(COLLAPSED_KEY, c ? '0' : '1');
      return !c;
    });
  };

  // Remount the page when the tenant or mode changes so no page keeps another tenant's data.
  const scopeKey = scope === 'merchant' ? `${user?.merchantId}:${environment}` : `admin:${environment}`;

  // Tooltips are only used inside the app, so their provider lives here, not in every page's bundle.
  return (
    <TooltipProvider>
      <div className="flex h-dvh flex-col bg-background text-foreground">
        <a href="#main" className="sr-only focus:not-sr-only focus:fixed focus:top-2 focus:left-2 focus:z-50 focus:rounded-md focus:bg-background focus:px-3 focus:py-2 focus:ring-2 focus:ring-ring">
          Skip to content
        </a>
        <TestModeBanner />

        <div className="flex min-h-0 flex-1">
          {/* Desktop sidebar */}
          <aside
            className={cn(
              'hidden shrink-0 flex-col border-r bg-sidebar text-sidebar-foreground transition-[width] duration-200 lg:flex',
              collapsed ? 'w-16' : 'w-60',
            )}
          >
            <div className={cn('flex h-14 items-center border-b px-4', collapsed && 'justify-center px-0')}>
              <Logo collapsed={collapsed} />
            </div>
            <div className="flex-1 overflow-y-auto">
              <SidebarNav sections={sections} collapsed={collapsed} />
            </div>
            <div className={cn('border-t p-2', collapsed && 'flex justify-center')}>
              <Button variant="ghost" size={collapsed ? 'icon' : 'sm'} onClick={toggleCollapsed} aria-label={collapsed ? 'Expand sidebar' : 'Collapse sidebar'} className="text-muted-foreground">
                {collapsed ? <PanelLeftOpen /> : <><PanelLeftClose /> Collapse</>}
              </Button>
            </div>
          </aside>

          {/* Mobile drawer */}
          <Sheet open={drawerOpen} onOpenChange={setDrawerOpen}>
            <SheetContent side="left" className="w-72 gap-0 bg-sidebar p-0 text-sidebar-foreground">
              <SheetTitle className="sr-only">Navigation</SheetTitle>
              <div className="flex h-14 items-center border-b px-4">
                <Logo />
              </div>
              <div className="flex-1 overflow-y-auto">
                <SidebarNav sections={sections} onNavigate={() => setDrawerOpen(false)} />
              </div>
              <div className="border-t p-3 md:hidden">
                <TestModeToggle />
              </div>
            </SheetContent>
          </Sheet>

          <div className="flex min-w-0 flex-1 flex-col">
            <header className="flex h-14 shrink-0 items-center gap-1 border-b bg-background px-2 sm:gap-2 sm:px-4">
              <Button variant="ghost" size="icon" className="lg:hidden" onClick={() => setDrawerOpen(true)} aria-label="Open navigation">
                <Menu />
              </Button>
              <WorkspaceSwitcher scope={scope} />

              <button
                type="button"
                onClick={() => setPaletteOpen(true)}
                className="ml-auto hidden h-8 w-full max-w-xs items-center gap-2 rounded-md border bg-muted/40 px-2.5 text-sm text-muted-foreground hover:bg-muted md:flex lg:ml-4"
              >
                <Search className="size-4" aria-hidden />
                <span className="flex-1 text-left">Search…</span>
                <kbd className="rounded border bg-background px-1.5 text-[0.7rem]">{isMac ? '⌘' : 'Ctrl'} K</kbd>
              </button>

              <div className="ml-auto flex items-center gap-0.5 sm:gap-1">
                <Button variant="ghost" size="icon" className="md:hidden" onClick={() => setPaletteOpen(true)} aria-label="Search">
                  <Search />
                </Button>
                <div className="hidden md:block">
                  <TestModeToggle />
                </div>
                {scope === 'merchant' && can('notifications.read') && <NotificationsMenu />}
                <ThemeToggle />
                <UserMenu scope={scope} />
              </div>
            </header>

            {/* A tab stop so keyboard users can scroll it even when the page has nothing focusable. */}
            <main id="main" tabIndex={0} className="flex-1 overflow-y-auto focus:outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-inset">
              <div className="mx-auto w-full max-w-7xl p-4 sm:p-6 lg:p-8">
                <Suspense fallback={<PageLoader />}>
                  <Outlet key={scopeKey} />
                </Suspense>
              </div>
            </main>
          </div>
        </div>

        <CommandPalette open={paletteOpen} onOpenChange={setPaletteOpen} nav={sections} scope={scope} />
        {/* Announce route changes to screen readers. */}
        <p className="sr-only" aria-live="polite">{location.pathname}</p>
      </div>
    </TooltipProvider>
  );
}

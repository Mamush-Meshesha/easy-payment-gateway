import { useState } from 'react';
import { Link, Outlet, useLocation } from 'react-router-dom';
import { ChevronDown, Menu } from 'lucide-react';
import Footer from '@/components/layout/Footer';
import { PAYER_LINKS, SITE_NAV, type SiteLink } from '@/components/public/siteNav';
import { ThemeToggle } from '@/components/theme/ThemeToggle';
import { Button, buttonVariants } from '@/components/ui/button';
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover';
import { Sheet, SheetContent, SheetTitle } from '@/components/ui/sheet';
import { cn } from '@/lib/utils';

export function SiteLogo() {
  return (
    <Link to="/" className="flex items-center gap-2 text-lg font-semibold tracking-tight">
      <span className="flex size-7 items-center justify-center rounded-md bg-primary text-sm font-bold text-primary-foreground" aria-hidden>
        E
      </span>
      EasyPay
    </Link>
  );
}

function MenuLink({ link, onNavigate }: { link: SiteLink; onNavigate?: () => void }) {
  const Icon = link.icon;
  return (
    <Link to={link.to} onClick={onNavigate} className="flex gap-3 rounded-lg p-2.5 transition-colors hover:bg-muted focus-visible:bg-muted focus-visible:outline-none">
      <span className="flex size-9 shrink-0 items-center justify-center rounded-md bg-primary/10 text-primary">
        <Icon className="size-4" aria-hidden />
      </span>
      <span className="min-w-0">
        <span className="block text-sm font-medium">{link.label}</span>
        <span className="block text-xs text-muted-foreground">{link.description}</span>
      </span>
    </Link>
  );
}

/** One header menu: opens on click or keyboard, closes when a link is followed. */
function DesktopMenu({ label, links }: { label: string; links: SiteLink[] }) {
  const [open, setOpen] = useState(false);
  return (
    <Popover open={open} onOpenChange={setOpen}>
      <PopoverTrigger render={<Button variant="ghost" className="gap-1 text-sm font-medium" />}>
        {label}
        <ChevronDown className={cn('size-3.5 transition-transform', open && 'rotate-180')} aria-hidden />
      </PopoverTrigger>
      <PopoverContent align="start" sideOffset={8} className={cn('p-2', links.length > 4 ? 'w-[36rem]' : 'w-80')}>
        <div className={cn('grid gap-1', links.length > 4 && 'grid-cols-2')}>
          {links.map((l) => (
            <MenuLink key={l.to} link={l} onNavigate={() => setOpen(false)} />
          ))}
        </div>
      </PopoverContent>
    </Popover>
  );
}

function MobileMenu() {
  const [open, setOpen] = useState(false);
  const close = () => setOpen(false);
  return (
    <>
      <Button variant="ghost" size="icon" className="lg:hidden" aria-label="Open menu" onClick={() => setOpen(true)}>
        <Menu />
      </Button>
      <Sheet open={open} onOpenChange={setOpen}>
        <SheetContent side="right" className="w-full gap-0 overflow-y-auto p-0 sm:max-w-sm">
          <SheetTitle className="border-b p-4">Menu</SheetTitle>
          <nav aria-label="Site" className="space-y-1 p-2">
            {[...SITE_NAV, { label: 'Pay', links: PAYER_LINKS }].map((section) => (
              <details key={section.label} className="group rounded-lg">
                <summary className="flex cursor-pointer list-none items-center justify-between rounded-lg px-3 py-3 font-medium hover:bg-muted [&::-webkit-details-marker]:hidden">
                  {section.label}
                  <ChevronDown className="size-4 transition-transform group-open:rotate-180" aria-hidden />
                </summary>
                <div className="pb-2">
                  {section.links.map((l) => (
                    <MenuLink key={l.to} link={l} onNavigate={close} />
                  ))}
                </div>
              </details>
            ))}
            <Link to="/pricing" onClick={close} className="block rounded-lg px-3 py-3 font-medium hover:bg-muted">
              Pricing
            </Link>
          </nav>
          <div className="mt-auto grid gap-2 border-t p-4">
            <Link to="/login" onClick={close} className={cn(buttonVariants({ variant: 'outline' }), 'h-10')}>
              Sign in
            </Link>
            <Link to="/login?mode=signup" onClick={close} className={cn(buttonVariants(), 'h-10')}>
              Create account
            </Link>
          </div>
        </SheetContent>
      </Sheet>
    </>
  );
}

export default function PublicLayout() {
  const { pathname } = useLocation();
  return (
    <div className="flex min-h-dvh flex-col bg-background text-foreground">
      <a href="#main" className="sr-only focus:not-sr-only focus:fixed focus:top-2 focus:left-2 focus:z-50 focus:rounded-md focus:bg-background focus:px-3 focus:py-2">
        Skip to content
      </a>
      <header className="sticky top-0 z-40 border-b bg-background/90 backdrop-blur supports-backdrop-filter:bg-background/75">
        <div className="mx-auto flex h-16 max-w-7xl items-center gap-4 px-4 sm:px-6">
          <SiteLogo />
          <nav aria-label="Site" className="hidden items-center gap-0.5 lg:flex">
            {SITE_NAV.map((s) => (
              <DesktopMenu key={s.label} label={s.label} links={s.links} />
            ))}
            <Link to="/pricing" aria-current={pathname === '/pricing' ? 'page' : undefined} className={cn(buttonVariants({ variant: 'ghost' }), 'text-sm font-medium')}>
              Pricing
            </Link>
            <DesktopMenu label="Pay" links={PAYER_LINKS} />
          </nav>
          <div className="ml-auto flex items-center gap-1 sm:gap-2">
            <ThemeToggle />
            <Link to="/login" className={cn(buttonVariants({ variant: 'ghost' }), 'hidden sm:inline-flex')}>
              Sign in
            </Link>
            <Link to="/login?mode=signup" className={cn(buttonVariants(), 'hidden sm:inline-flex')}>
              Create account
            </Link>
            <MobileMenu />
          </div>
        </div>
      </header>
      <main id="main" className="flex flex-1 flex-col">
        <Outlet />
      </main>
      <Footer />
    </div>
  );
}

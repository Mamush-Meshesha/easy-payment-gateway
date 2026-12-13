import { lazy, Suspense, type ReactNode } from 'react';
import { PageLoader } from '@/components/patterns/PageLoader';
import CheckoutPage from '@/pages/public/CheckoutPage';
import CheckoutSessionPage from '@/pages/public/CheckoutSessionPage';
import MerchantPayPage from '@/pages/public/MerchantPayPage';
import { usePathname } from './navigation';

// Checkout and pay are the payer's main path and small: bundled in, to save a round trip
// on slow networks. The QR pages (the scanner carries a decoder library) load on demand.
const QrPayPage = lazy(() => import('@/pages/public/QrPayPage'));
const QrScanPage = lazy(() => import('@/pages/public/QrScanPage'));

const param = (v: string | undefined) => {
  try {
    return decodeURIComponent(v ?? '');
  } catch {
    return '';
  }
};

const ROUTES: { path: RegExp; render: (m: RegExpMatchArray) => ReactNode }[] = [
  { path: /^\/checkout\/s\/([^/]+)\/?$/, render: (m) => <CheckoutSessionPage sessionId={param(m[1])} /> },
  { path: /^\/checkout\/([^/]+)\/?$/, render: (m) => <CheckoutPage paymentId={param(m[1])} /> },
  { path: /^\/pay\/([^/]+)\/?$/, render: (m) => <MerchantPayPage merchantId={param(m[1])} /> },
  { path: /^\/qr(?:\/([^/]+))?\/?$/, render: (m) => <QrPayPage id={param(m[1])} /> },
  { path: /^\/(?:scan|qr-scan)\/?$/, render: () => <QrScanPage /> },
];

function NotFound() {
  return (
    <main className="flex min-h-svh flex-col items-center justify-center gap-3 p-6 text-center">
      <h1 className="text-xl font-semibold">This payment page does not exist</h1>
      <p className="text-sm text-muted-foreground">Check the link you were sent, or scan the QR code again.</p>
      <a href="/" className="text-sm font-medium underline underline-offset-4">
        Go to EasyPay
      </a>
    </main>
  );
}

export function PayerApp() {
  const pathname = usePathname();
  for (const r of ROUTES) {
    const m = pathname.match(r.path);
    // Keyed by path so moving between payments starts each page fresh.
    if (m) return <Suspense key={pathname} fallback={<PageLoader />}>{r.render(m)}</Suspense>;
  }
  return <NotFound />;
}

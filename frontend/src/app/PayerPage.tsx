import { CircleAlert } from 'lucide-react';
import { useEffect } from 'react';
import { useLocation } from 'react-router-dom';
import { StatusPage } from '@/pages/system/StatusPage';

/** True when this URL is the one the browser loaded, not a client-side move inside the app. */
function loadedHere(): boolean {
  const nav = performance.getEntriesByType('navigation')[0] as PerformanceNavigationTiming | undefined;
  return nav?.name === window.location.href;
}

/**
 * Payer pages (checkout, pay, QR, scan) are served by pay.html. Reached inside the
 * app, load them for real. If the server itself sent this app for a payer URL, the
 * host's rewrite is missing: say so instead of reloading forever.
 */
export function PayerPage() {
  const { pathname, search } = useLocation();
  const misrouted = loadedHere();
  useEffect(() => {
    if (!misrouted) window.location.replace(pathname + search);
  }, [misrouted, pathname, search]);
  if (!misrouted) return null;
  return <StatusPage code="503" title="This payment page is unavailable" description="Please try again in a moment." icon={CircleAlert} />;
}

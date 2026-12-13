import { useSyncExternalStore } from 'react';

/**
 * Navigation for the payer pages (checkout, pay, QR, scan), which ship without
 * react-router to stay small on phones. Paths outside them load the main app.
 */
export const PAYER_PATH = /^\/(checkout|pay|qr|scan|qr-scan)(\/|$)/;

const CHANGE = 'payer:navigate';

export function navigate(path: string, { replace = false } = {}) {
  if (!PAYER_PATH.test(path)) {
    window.location.assign(path);
    return;
  }
  if (replace) history.replaceState(null, '', path);
  else history.pushState(null, '', path);
  window.scrollTo(0, 0);
  window.dispatchEvent(new Event(CHANGE));
}

function subscribe(onChange: () => void) {
  window.addEventListener('popstate', onChange);
  window.addEventListener(CHANGE, onChange);
  return () => {
    window.removeEventListener('popstate', onChange);
    window.removeEventListener(CHANGE, onChange);
  };
}

export function usePathname() {
  return useSyncExternalStore(subscribe, () => window.location.pathname);
}

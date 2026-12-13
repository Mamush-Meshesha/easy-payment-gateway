import { useCallback, useEffect, useState } from 'react';
import { CHECKOUT_POLL_MS, getCheckout, type CheckoutSession } from '@/lib/checkout';

interface State {
  forId: string;
  session: CheckoutSession | null;
  error: unknown;
}

/**
 * Loads a checkout session and, while it waits on the payer's phone, re-reads
 * it every few seconds until it settles. A failed re-read keeps the last
 * session; only a failed first load shows an error.
 */
export function useCheckout(paymentId: string) {
  const [state, setState] = useState<State>({ forId: '', session: null, error: null });
  const [tick, setTick] = useState(0);

  useEffect(() => {
    let live = true;
    getCheckout(paymentId)
      .then((session) => live && setState({ forId: paymentId, session, error: null }))
      .catch((error: unknown) =>
        live && setState((s) => (s.forId === paymentId && s.session ? { ...s } : { forId: paymentId, session: null, error })),
      );
    return () => {
      live = false;
    };
  }, [paymentId, tick]);

  const current = state.forId === paymentId ? state : null;
  const waiting = current?.session?.phase === 'waiting' || current?.session?.phase === 'review';

  useEffect(() => {
    if (!waiting) return;
    const timer = window.setTimeout(() => setTick((t) => t + 1), CHECKOUT_POLL_MS);
    return () => window.clearTimeout(timer);
  }, [waiting, state]);

  const reload = useCallback(() => setTick((t) => t + 1), []);

  return {
    session: current?.session ?? null,
    error: current?.error ?? null,
    loading: !current,
    reload,
  };
}

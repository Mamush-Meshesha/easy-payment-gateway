/** Where the signed-in session is kept. Its own module so pages without the store can read it. */
export const AUTH_STORAGE_KEY = 'authState';

/** The active merchant of a stored session, read without the Redux store (payer pages). */
export function storedMerchantId(): string | null {
  try {
    const raw = localStorage.getItem(AUTH_STORAGE_KEY);
    const id = raw ? JSON.parse(raw)?.user?.merchantId : null;
    return typeof id === 'string' ? id : null;
  } catch {
    return null;
  }
}

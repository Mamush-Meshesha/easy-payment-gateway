import { createSlice } from '@reduxjs/toolkit';
import type { PayloadAction } from '@reduxjs/toolkit';

/** One merchant the user can act for, as returned by login. */
export interface Membership {
  merchantId: string;
  role: string;
  /** null when the name could not be looked up; show the id. */
  merchantName: string | null;
  merchantStatus: string | null;
}

export interface User {
  id: string;
  email: string;
  name?: string;
  memberships: Membership[];
  isPlatformAdmin: boolean;
  /** Role at the active merchant (or SUPER_ADMIN with no merchant selected). */
  role: 'MERCHANT_OWNER' | 'MERCHANT_ADMIN' | 'MERCHANT_MEMBER' | 'MERCHANT_DEV' | 'SUPER_ADMIN';
  /** The active merchant; every request is scoped to it. */
  merchantId?: string;
}

export type LogoutReason = 'signed_out' | 'expired';

interface AuthState {
  user: User | null;
  accessToken: string | null;
  refreshToken: string | null;
  isAuthenticated: boolean;
  isInitialized: boolean;
  /** Why the last session ended; the login page explains an expiry. */
  logoutReason: LogoutReason | null;
}

import { AUTH_STORAGE_KEY as STORAGE_KEY } from './storageKeys';

/** Older stored sessions had one role and no memberships. */
function upgradeUser(u: User & { memberships?: Membership[] }): User {
  if (Array.isArray(u.memberships)) return u;
  const memberships = u.merchantId ? [{ merchantId: u.merchantId, role: u.role, merchantName: null, merchantStatus: null }] : [];
  return { ...u, memberships, isPlatformAdmin: u.role === 'SUPER_ADMIN' };
}

const loadInitialState = (): AuthState => {
  const empty: AuthState = {
    user: null,
    accessToken: null,
    refreshToken: null,
    isAuthenticated: false,
    isInitialized: true,
    logoutReason: null,
  };
  try {
    const raw = localStorage.getItem(STORAGE_KEY);
    if (raw) {
      const parsed = JSON.parse(raw);
      if (parsed?.user && parsed?.accessToken) {
        return { ...empty, ...parsed, user: upgradeUser(parsed.user), isAuthenticated: true };
      }
    }
  } catch (err) {
    console.error('Failed to load auth state from localStorage:', err);
  }
  return empty;
};

function persist(state: AuthState) {
  localStorage.setItem(
    STORAGE_KEY,
    JSON.stringify({ user: state.user, accessToken: state.accessToken, refreshToken: state.refreshToken }),
  );
}

const authSlice = createSlice({
  name: 'auth',
  initialState: loadInitialState(),
  reducers: {
    setCredentials: (state, action: PayloadAction<{ user: User; accessToken: string; refreshToken?: string }>) => {
      state.user = action.payload.user;
      state.accessToken = action.payload.accessToken;
      if (action.payload.refreshToken) state.refreshToken = action.payload.refreshToken;
      state.isAuthenticated = true;
      state.isInitialized = true;
      state.logoutReason = null;
      persist(state);
    },
    /** Make another of the user's merchants active. Unknown ids are ignored. */
    selectMerchant: (state, action: PayloadAction<string>) => {
      const m = state.user?.memberships.find((x) => x.merchantId === action.payload);
      if (!state.user || !m) return;
      state.user.merchantId = m.merchantId;
      state.user.role = m.role as User['role'];
      persist(state);
    },
    logout: (state, action: PayloadAction<LogoutReason | undefined>) => {
      state.user = null;
      state.accessToken = null;
      state.refreshToken = null;
      state.isAuthenticated = false;
      state.isInitialized = true;
      state.logoutReason = action.payload ?? 'signed_out';
      localStorage.removeItem(STORAGE_KEY);
      localStorage.removeItem('token'); // left by older versions
    },
    setInitialized: (state) => {
      state.isInitialized = true;
    },
  },
});

export const { setCredentials, selectMerchant, logout, setInitialized } = authSlice.actions;
export default authSlice.reducer;

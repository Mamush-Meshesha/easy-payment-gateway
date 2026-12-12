import { createSlice, type PayloadAction } from '@reduxjs/toolkit';

export type Environment = 'TEST' | 'LIVE';

interface WorkspaceState {
  environment: Environment;
}

const KEY_PREFIX = 'easypay-workspace:';

/** Saved per user so each person returns to their last merchant and mode. */
export interface WorkspacePrefs {
  merchantId?: string;
  environment?: Environment;
}

export function loadWorkspacePrefs(userId: string): WorkspacePrefs {
  try {
    return JSON.parse(localStorage.getItem(KEY_PREFIX + userId) || '{}');
  } catch {
    return {};
  }
}

export function saveWorkspacePrefs(userId: string, prefs: WorkspacePrefs) {
  localStorage.setItem(KEY_PREFIX + userId, JSON.stringify(prefs));
}

function initialEnvironment(): Environment {
  try {
    const user = JSON.parse(localStorage.getItem('authState') || 'null')?.user;
    if (user?.id) return loadWorkspacePrefs(user.id).environment === 'TEST' ? 'TEST' : 'LIVE';
  } catch {
    // fall through to LIVE
  }
  return 'LIVE';
}

const workspaceSlice = createSlice({
  name: 'workspace',
  initialState: (): WorkspaceState => ({ environment: initialEnvironment() }),
  reducers: {
    setEnvironment: (state, action: PayloadAction<Environment>) => {
      state.environment = action.payload;
    },
  },
});

export const { setEnvironment } = workspaceSlice.actions;
export default workspaceSlice.reducer;

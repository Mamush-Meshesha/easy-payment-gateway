import { configureStore, createListenerMiddleware, isAnyOf } from '@reduxjs/toolkit';
import authReducer, { logout, selectMerchant, setCredentials } from './slices/authSlice';
import workspaceReducer, { saveWorkspacePrefs, setEnvironment } from './slices/workspaceSlice';
import { baseApi } from '../services/api/baseApi';
import { bindSessionStore } from '../lib/http';

/**
 * When the merchant, the environment or the user changes, drop every cached
 * response so nothing from one tenant or mode is shown in another, and save
 * the choice for this user.
 */
const workspaceListener = createListenerMiddleware();
workspaceListener.startListening({
  matcher: isAnyOf(selectMerchant, setEnvironment, setCredentials, logout),
  effect: (action, api) => {
    const state = api.getState() as RootState;
    const prev = api.getOriginalState() as RootState;
    const user = state.auth.user;
    if (user) saveWorkspacePrefs(user.id, { merchantId: user.merchantId, environment: state.workspace.environment });

    const scopeChanged =
      prev.auth.user?.id !== user?.id ||
      prev.auth.user?.merchantId !== user?.merchantId ||
      prev.workspace.environment !== state.workspace.environment;
    if (scopeChanged || logout.match(action)) api.dispatch(baseApi.util.resetApiState());
  },
});

export const store = configureStore({
  reducer: {
    auth: authReducer,
    workspace: workspaceReducer,
    [baseApi.reducerPath]: baseApi.reducer,
  },
  middleware: (getDefaultMiddleware) =>
    getDefaultMiddleware().prepend(workspaceListener.middleware).concat(baseApi.middleware),
});

export type RootState = ReturnType<typeof store.getState>;
export type AppDispatch = typeof store.dispatch;

bindSessionStore(store);

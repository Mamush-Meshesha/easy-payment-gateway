import React from 'react';
import { createRoot } from 'react-dom/client';
import { Provider } from 'react-redux';
import { RouterProvider } from 'react-router-dom';
import { Toaster } from 'react-hot-toast';
import { store } from './store/store';
import { router } from './app/router';
import { ThemeProvider } from './components/theme/ThemeProvider';
import { TOAST_OPTIONS } from './components/theme/toast';
import { PageLoader } from './components/patterns/PageLoader';
import './index.css';

createRoot(document.getElementById('root')!).render(
  <React.StrictMode>
    <Provider store={store}>
      <ThemeProvider>
        <React.Suspense fallback={<PageLoader />}>
          <RouterProvider router={router} />
        </React.Suspense>
        <Toaster
          position="bottom-right"
          toastOptions={TOAST_OPTIONS}
        />
      </ThemeProvider>
    </Provider>
  </React.StrictMode>
);

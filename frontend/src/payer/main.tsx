import { StrictMode } from 'react';
import { createRoot } from 'react-dom/client';
import { Toaster } from 'react-hot-toast';
import { ThemeProvider } from '@/components/theme/ThemeProvider';
import { TOAST_OPTIONS } from '@/components/theme/toast';
import '@/index.css';
import { startLanguage } from './i18n';
import { PayerApp } from './PayerApp';

/**
 * Entry for the pages a payer opens on their phone. It leaves out react-router,
 * the Redux store and the app shell so checkout loads fast on slow networks;
 * see pay.html and the rewrites in vite.config.ts and vercel.json.
 */
void startLanguage().then(() =>
  createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <ThemeProvider>
      <PayerApp />
      <Toaster position="bottom-center" toastOptions={TOAST_OPTIONS} />
    </ThemeProvider>
  </StrictMode>,
  ),
);

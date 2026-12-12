import type { ToasterProps } from 'react-hot-toast';

/** Toasts styled with the theme tokens; shared by the app and the payer entry. */
export const TOAST_OPTIONS: ToasterProps['toastOptions'] = {
  className: '!bg-popover !text-popover-foreground !border !border-border !shadow-lg !text-sm',
};

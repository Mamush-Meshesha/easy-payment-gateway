import type { LucideIcon } from 'lucide-react';
import type { ReactNode } from 'react';

/** Full-page message for 403/404 and similar; works with or without the app shell. */
export function StatusPage({ code, title, description, icon: Icon, actions }: {
  code: string;
  title: string;
  description: ReactNode;
  icon: LucideIcon;
  actions?: ReactNode;
}) {
  return (
    <main className="flex min-h-[70vh] flex-col items-center justify-center px-6 py-16 text-center">
      <div className="mb-5 flex size-12 items-center justify-center rounded-full bg-muted">
        <Icon className="size-6 text-muted-foreground" aria-hidden />
      </div>
      <p className="text-sm font-medium text-primary">{code}</p>
      <h1 className="mt-1 text-2xl font-semibold tracking-tight">{title}</h1>
      <p className="mt-2 max-w-md text-sm text-muted-foreground">{description}</p>
      {actions && <div className="mt-6 flex flex-wrap justify-center gap-2">{actions}</div>}
    </main>
  );
}

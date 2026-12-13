import { AlertTriangle, ArrowRight } from 'lucide-react';
import { Link } from 'react-router-dom';

/** One row of a "Needs attention" list: a warning that links to where it is fixed. */
export function AttentionItem({ to, text }: { to: string; text: string }) {
  return (
    <li>
      <Link to={to} className="flex items-center gap-3 px-4 py-3 text-sm hover:bg-muted/50 sm:px-5">
        <AlertTriangle className="size-4 shrink-0 text-warning" aria-hidden />
        <span className="flex-1">{text}</span>
        <ArrowRight className="size-4 text-muted-foreground" aria-hidden />
      </Link>
    </li>
  );
}

import { ArrowRight, BookOpen, Boxes, FlaskConical, KeyRound, Rocket, Webhook } from 'lucide-react';
import type { LucideIcon } from 'lucide-react';
import { Link } from 'react-router-dom';
import { Skeleton } from '@/components/ui/skeleton';
import { CopyableText, PageHeader, Panel } from '@/components/patterns';
import { useSession } from '@/hooks/useSession';
import { API_BASE } from '@/lib/http';
import { useGetApiKeysQuery, useGetWebhookEndpointsQuery } from '@/services/api/developerApi';

const GUIDES: { to: string; title: string; text: string; icon: LucideIcon }[] = [
  { to: '/docs/quickstart', title: 'Quickstart', text: 'Take your first test payment in a few minutes.', icon: Rocket },
  { to: '/docs/api', title: 'API reference', text: 'Every endpoint, parameter and error code.', icon: BookOpen },
  { to: '/docs/sdks', title: 'SDKs', text: 'Server libraries that sign and retry for you.', icon: Boxes },
  { to: '/docs/sandbox', title: 'Sandbox testing', text: 'Test phone numbers and how to trigger each outcome.', icon: FlaskConical },
  { to: '/docs/webhooks', title: 'Webhooks', text: 'Event types and how to verify signatures.', icon: Webhook },
];

/** Where your server sends API requests: the gateway this dashboard talks to. */
const apiBaseUrl = () => `${API_BASE || window.location.origin}/api/v1`;

export default function DeveloperDocs() {
  const { user, environment } = useSession();
  const merchantId = user?.merchantId ?? '';
  const mode = environment === 'TEST' ? 'test' : 'live';
  const keys = useGetApiKeysQuery(merchantId, { skip: !merchantId });
  const endpoints = useGetWebhookEndpointsQuery(merchantId, { skip: !merchantId });

  const keyCount = (keys.data ?? []).filter((k) => k.environment === environment).length;
  const endpoint = (endpoints.data ?? []).find((e) => e.environment === environment && e.isActive);

  return (
    <>
      <PageHeader title="Developers" description={`Your integration in ${mode} mode.`} />

      <div className="mb-6 grid gap-4 md:grid-cols-3">
        <Panel title="API base URL">
          <CopyableText value={apiBaseUrl()} />
          <p className="mt-2 text-xs text-muted-foreground">
            Send your secret key in the <code className="font-mono">X-API-Key</code> header, and an <code className="font-mono">Idempotency-Key</code> on every create.
          </p>
        </Panel>
        <SetupCard
          title="API keys"
          icon={KeyRound}
          to="/dashboard/api-keys"
          loading={keys.isLoading}
          done={keyCount > 0}
          doneText={`${keyCount} ${mode} ${keyCount === 1 ? 'key' : 'keys'}`}
          todoText={`Create a ${mode} key to call the API`}
        />
        <SetupCard
          title="Webhook endpoint"
          icon={Webhook}
          to="/dashboard/webhooks"
          loading={endpoints.isLoading}
          done={Boolean(endpoint)}
          doneText={endpoint?.url ?? ''}
          todoText="Add an endpoint to hear about payments"
        />
      </div>

      <Panel title="Guides" flush>
        <ul className="grid divide-y sm:grid-cols-2 sm:divide-y-0 lg:grid-cols-3">
          {GUIDES.map(({ to, title, text, icon: Icon }) => (
            <li key={to}>
              <Link to={to} className="group flex h-full items-start gap-3 p-4 hover:bg-muted/50 sm:p-5">
                <Icon className="mt-0.5 size-5 shrink-0 text-primary" aria-hidden />
                <span className="min-w-0">
                  <span className="flex items-center gap-1 text-sm font-medium">
                    {title} <ArrowRight className="size-3.5 opacity-0 transition-opacity group-hover:opacity-100" aria-hidden />
                  </span>
                  <span className="text-xs text-muted-foreground">{text}</span>
                </span>
              </Link>
            </li>
          ))}
        </ul>
      </Panel>
    </>
  );
}

function SetupCard(props: { title: string; icon: LucideIcon; to: string; loading: boolean; done: boolean; doneText: string; todoText: string }) {
  const { title, icon: Icon, to, loading, done, doneText, todoText } = props;
  return (
    <Link to={to} className="block rounded-xl border bg-card p-4 shadow-xs transition-colors hover:bg-muted/40 sm:p-5">
      <p className="flex items-center gap-2 text-sm font-semibold">
        <Icon className="size-4 text-muted-foreground" aria-hidden /> {title}
      </p>
      {loading ? (
        <Skeleton className="mt-3 h-4 w-2/3" />
      ) : (
        <p className={done ? 'mt-2 truncate text-sm' : 'mt-2 text-sm text-muted-foreground'}>
          <span className={done ? 'mr-1.5 inline-block size-2 rounded-full bg-success' : 'mr-1.5 inline-block size-2 rounded-full bg-warning'} aria-hidden />
          {done ? doneText : todoText}
        </p>
      )}
    </Link>
  );
}

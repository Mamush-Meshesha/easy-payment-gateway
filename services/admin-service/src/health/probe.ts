import * as net from 'net';
import { prisma } from '../dal/prisma';
import { healthTargets, slowMs, timeoutMs, type HealthCheck, type HealthTarget } from './catalog';

export type HealthStatus = 'ok' | 'slow' | 'down' | 'unchecked';

export interface ComponentHealth {
  id: string;
  name: string;
  group: HealthTarget['group'];
  critical: boolean;
  check: HealthCheck['kind'];
  status: HealthStatus;
  latencyMs: number | null;
  /** Why it is down or unchecked. */
  detail: string | null;
}

function hostPort(address: string): [string, number] {
  const i = address.lastIndexOf(':');
  const port = Number(address.slice(i + 1));
  if (i < 1 || !Number.isInteger(port)) throw new Error(`not host:port: ${address}`);
  return [address.slice(0, i), port];
}

/** Opens a socket; with `send`, also waits for a reply that `accept` approves. */
function socketCheck(address: string, ms: number, send?: string, accept?: (reply: string) => boolean): Promise<void> {
  return new Promise((resolve, reject) => {
    const [host, port] = hostPort(address);
    const socket = net.connect({ host, port });
    const done = (err?: Error) => {
      socket.destroy();
      if (err) reject(err);
      else resolve();
    };
    socket.setTimeout(ms, () => done(new Error(`no answer in ${ms} ms`)));
    socket.on('error', (err) => done(err));
    socket.on('connect', () => (send ? socket.write(send) : done()));
    socket.on('data', (d) => (accept?.(d.toString()) ? done() : done(new Error(`unexpected reply: ${d.toString().trim().slice(0, 60)}`))));
  });
}

async function run(check: HealthCheck, ms: number): Promise<void> {
  switch (check.kind) {
    case 'postgres':
      await Promise.race([prisma.$queryRawUnsafe('SELECT 1'), new Promise((_, r) => setTimeout(() => r(new Error(`no answer in ${ms} ms`)), ms))]);
      return;
    case 'redis': {
      const u = new URL(check.url);
      // NOAUTH still proves the server is up and answering.
      return socketCheck(`${u.hostname}:${u.port || 6379}`, ms, 'PING\r\n', (r) => r.startsWith('+PONG') || r.startsWith('-NOAUTH'));
    }
    case 'tcp':
      return socketCheck(check.address, ms);
    case 'http': {
      const res = await fetch(check.url, { signal: AbortSignal.timeout(ms) });
      if (!res.ok) throw new Error(`HTTP ${res.status}`);
      const body = await res.json().catch(() => null);
      if (body && typeof body.status === 'string' && body.status !== 'ok') throw new Error(`reports ${body.status}`);
      return;
    }
    case 'none':
      return;
  }
}

export async function checkOne(t: HealthTarget): Promise<ComponentHealth> {
  const base = { id: t.id, name: t.name, group: t.group, critical: t.critical, check: t.check.kind };
  if (t.check.kind === 'none') return { ...base, status: 'unchecked', latencyMs: null, detail: t.check.why };
  const start = Date.now();
  try {
    await run(t.check, timeoutMs());
    const latencyMs = Date.now() - start;
    return { ...base, status: latencyMs > slowMs() ? 'slow' : 'ok', latencyMs, detail: null };
  } catch (err: any) {
    const reason = err?.name === 'TimeoutError' ? `no answer in ${timeoutMs()} ms` : err?.code || err?.message || 'unreachable';
    return { ...base, status: 'down', latencyMs: null, detail: String(reason) };
  }
}

export async function checkAll() {
  const components = await Promise.all(healthTargets().map(checkOne));
  return { checkedAt: new Date().toISOString(), slowMs: slowMs(), components };
}

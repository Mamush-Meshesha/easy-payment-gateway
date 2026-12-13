jest.mock('../src/dal/prisma', () => ({ prisma: { $queryRawUnsafe: jest.fn().mockResolvedValue([{ 1: 1 }]) } }));

import * as http from 'http';
import * as net from 'net';
import type { AddressInfo } from 'net';
import { checkOne } from '../src/health/probe';
import { healthTargets } from '../src/health/catalog';
import type { HealthTarget } from '../src/health/catalog';

const target = (check: HealthTarget['check']): HealthTarget => ({ id: 'x', name: 'X', group: 'service', critical: true, check });

describe('System health probes', () => {
  const servers: (http.Server | net.Server)[] = [];
  const listen = async <S extends http.Server | net.Server>(s: S) => {
    servers.push(s);
    await new Promise<void>((r) => s.listen(0, '127.0.0.1', () => r()));
    return (s.address() as AddressInfo).port;
  };
  afterAll(() => servers.forEach((s) => s.close()));

  it('reads an HTTP health body, not just the status code', async () => {
    const ok = await listen(http.createServer((_q, r) => r.end(JSON.stringify({ status: 'ok' }))));
    const degraded = await listen(http.createServer((_q, r) => r.end(JSON.stringify({ status: 'degraded' }))));
    const missing = await listen(http.createServer((_q, r) => { r.statusCode = 404; r.end(); }));
    expect((await checkOne(target({ kind: 'http', url: `http://127.0.0.1:${ok}/health` }))).status).toMatch(/ok|slow/);
    expect(await checkOne(target({ kind: 'http', url: `http://127.0.0.1:${degraded}/health` }))).toMatchObject({ status: 'down', detail: 'reports degraded' });
    expect(await checkOne(target({ kind: 'http', url: `http://127.0.0.1:${missing}/health` }))).toMatchObject({ status: 'down', detail: 'HTTP 404' });
  });

  it('pings redis and opens tcp ports; a closed port is down, never assumed up', async () => {
    const redis = await listen(net.createServer((s) => s.on('data', () => s.write('+PONG\r\n'))));
    const wrong = await listen(net.createServer((s) => s.on('data', () => s.write('HTTP/1.1 400\r\n'))));
    const closed = await listen(net.createServer());
    servers.pop()!.close();
    await new Promise((r) => setTimeout(r, 20));

    expect((await checkOne(target({ kind: 'redis', url: `redis://127.0.0.1:${redis}` }))).status).toMatch(/ok|slow/);
    expect((await checkOne(target({ kind: 'redis', url: `redis://127.0.0.1:${wrong}` }))).status).toBe('down');
    expect((await checkOne(target({ kind: 'tcp', address: `127.0.0.1:${redis}` }))).status).toMatch(/ok|slow/);
    expect(await checkOne(target({ kind: 'tcp', address: `127.0.0.1:${closed}` }))).toMatchObject({ status: 'down', detail: 'ECONNREFUSED', latencyMs: null });
  });

  it('reports what it cannot check as unchecked, and honours env overrides', async () => {
    expect(await checkOne(target({ kind: 'none', why: 'no endpoint' }))).toMatchObject({ status: 'unchecked', detail: 'no endpoint' });
    process.env.NOTIFICATION_SERVICE_HEALTH_URL = 'http://elsewhere:1/health';
    const n = healthTargets().find((t) => t.id === 'notification-service')!;
    expect(n.check).toEqual({ kind: 'http', url: 'http://elsewhere:1/health' });
  });
});

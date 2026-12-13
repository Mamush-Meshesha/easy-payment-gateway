const assert = require('node:assert/strict');
const crypto = require('node:crypto');
const http = require('node:http');
const { test } = require('node:test');
const { PaymentGateway, PayerDetailsRequiredError, PaymentFailedError } = require('../dist');

/** Runs fn against a gateway that gives one answer; returns the request it got. */
async function against(status, body, fn) {
  let seen;
  const server = http.createServer(async (req, res) => {
    const chunks = [];
    for await (const c of req) chunks.push(c);
    seen = { method: req.method, url: req.url, headers: req.headers, body: chunks.length ? JSON.parse(Buffer.concat(chunks)) : undefined };
    res.writeHead(status, { 'content-type': 'application/json' }).end(JSON.stringify(body));
  });
  await new Promise((ready) => server.listen(0, '127.0.0.1', ready));
  try {
    await fn(new PaymentGateway('sk_test_x', { baseUrl: `http://127.0.0.1:${server.address().port}/api/v1/` }));
  } finally {
    server.close();
  }
  return seen;
}

const order = { merchantReference: 'order-1', amount: 100000, currency: 'KES', payerCountry: 'KE', settlementCurrency: 'ETB' };

test('a key is never sent to a guessed address', () => {
  assert.throws(() => new PaymentGateway('sk_live_x', {}), /baseUrl/);
});

test('checkout.create returns where to send the payer', async () => {
  const answer = { id: 'c1', url: 'https://pay.example.com/checkout/s/c1', expiresAt: '2026-12-13T10:00:00Z' };
  const req = await against(201, answer, async (g) => {
    assert.deepEqual(await g.checkout.create({ amount: 1250000, currency: 'ETB', merchantReference: 'order-1' }, 'key-1'), answer);
  });
  assert.equal(`${req.method} ${req.url}`, 'POST /api/v1/checkout/sessions');
  assert.equal(req.headers['idempotency-key'], 'key-1');
  assert.equal(req.headers['x-api-key'], 'sk_test_x');
});

test('payments.retrieve', async () => {
  const req = await against(200, { id: 'p1', status: 'IN_REVIEW' }, async (g) => {
    assert.equal((await g.payments.retrieve('p1')).status, 'IN_REVIEW');
  });
  assert.equal(`${req.method} ${req.url}`, 'GET /api/v1/payments/p1');
});

test('the payer details the law asks for are on the error', async () => {
  const answer = { id: 'p1', status: 'FAILED', reason: 'The law asks who pays.', code: 'payer_details_required', missing: ['payer.name', 'payer.birthDate'] };
  await against(422, answer, async (g) => {
    await assert.rejects(g.payments.create(order), (e) => e instanceof PayerDetailsRequiredError && e.missing.join() === 'name,birthDate');
  });
});

test('a declined payment keeps its id', async () => {
  await against(422, { id: 'p1', status: 'FAILED', reason: 'declined' }, async (g) => {
    await assert.rejects(g.payments.create(order), (e) => e instanceof PaymentFailedError && e.payment.id === 'p1');
  });
});

test('webhook signatures', () => {
  const { webhooks } = new PaymentGateway('sk_test_x', { baseUrl: 'http://localhost/api/v1' });
  const sign = (t, body, secret) => `v1=${crypto.createHmac('sha256', secret).update(`${t}.${body}`).digest('hex')}`;
  const now = Math.floor(Date.now() / 1000);
  const body = '{"eventId":"e1"}';
  assert.equal(webhooks.verifySignature(body, `t=${now},${sign(now, body, 'new')},${sign(now, body, 'old')}`, 'old'), true);
  assert.throws(() => webhooks.verifySignature(body + ' ', `t=${now},${sign(now, body, 's')}`, 's'), { code: 'invalid_signature' });
  assert.throws(() => webhooks.verifySignature(body, `t=${now - 301},${sign(now - 301, body, 's')}`, 's'), { code: 'timestamp_out_of_tolerance' });
});

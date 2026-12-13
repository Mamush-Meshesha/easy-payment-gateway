jest.mock('../src/services/network.clients', () => ({
  routingClient: { ListCountries: jest.fn(), UpdateCountry: jest.fn(), ListCountryChanges: jest.fn() },
}));

import request from 'supertest';
import app from '../src/app';
import { generateAccessToken } from '@payment-gateway/shared-auth';
import { routingClient } from '../src/services/network.clients';

const client = routingClient as unknown as Record<string, jest.Mock>;
const row = {
  iso2: 'KE', iso3: 'KEN', name: 'Kenya', phone_code: '254', timezone: 'Africa/Nairobi', status: 'TEST_ONLY', currencies: ['KES'], languages: ['en', 'sw'],
  regulator: 'Central Bank of Kenya', papss_status: 'UNKNOWN', fx_regime: 'UNKNOWN', fx_notes: '', repatriation_rules: '', licence_route: 'UNKNOWN',
  licensee: '', data_residency: 'UNKNOWN', business_days: ['MON'], holidays: [{ date: '2026-12-25', name: 'Christmas Day' }], version: '1', updated_by: '', updated_at: '2026-12-12T00:00:00Z',
};
const body = {
  status: 'DISABLED', currencies: ['KES'], languages: ['en'], regulator: 'CBK', papssStatus: 'NONE', fxRegime: 'FREE', officialRateSource: '', fxNotes: '', repatriationRules: '',
  licenceRoute: 'PARTNER', licensee: 'Bank', dataResidency: 'NONE', businessDays: ['MON', 'TUE'], holidays: [{ date: '2026-12-25', name: 'Christmas Day' }], version: 1, reason: 'regulator notice',
};

describe('Admin country registry', () => {
  const admin = `Bearer ${generateAccessToken({ userId: 'admin-1', roles: [{ role: 'SUPER_ADMIN' }] })}`;
  const merchant = `Bearer ${generateAccessToken({ userId: 'user-1', roles: [{ role: 'MERCHANT_OWNER', merchantId: 'm-1' }] })}`;
  const url = '/api/v1/admin/countries';

  it.each([['get', url], ['get', `${url}/history`], ['put', `${url}/KE`]] as const)('refuses a merchant: %s %s', async (method, path) => {
    expect((await request(app)[method](path).set('Authorization', merchant).send(body)).status).toBe(403);
    for (const fn of Object.values(client)) expect(fn).not.toHaveBeenCalled();
  });

  it('lists countries in camelCase', async () => {
    client.ListCountries.mockImplementation((_r, cb) => cb(null, { countries: [row] }));
    const res = await request(app).get(url).set('Authorization', admin);
    expect(res.body.data[0]).toMatchObject({ iso2: 'KE', phoneCode: '254', currencies: ['KES'], papssStatus: 'UNKNOWN', businessDays: ['MON'], holidays: [{ date: '2026-12-25', name: 'Christmas Day' }], version: 1, updatedBy: null });
  });

  it('saves as the signed-in admin', async () => {
    client.UpdateCountry.mockImplementation((_r, cb) => cb(null, { ...row, status: 'DISABLED', version: '2' }));
    const res = await request(app).put(`${url}/KE`).set('Authorization', admin).send({ ...body, actorId: 'someone-else' });
    expect(res.status).toBe(200);
    expect(res.body).toMatchObject({ status: 'DISABLED', version: 2 });
    expect(client.UpdateCountry.mock.calls[0][0]).toMatchObject({
      actor_id: 'admin-1', reason: 'regulator notice', country: { iso2: 'KE', status: 'DISABLED', fx_regime: 'FREE', business_days: ['MON', 'TUE'], holidays: body.holidays, version: '1' },
    });
  });

  it.each(['status', 'currencies', 'fxNotes', 'businessDays', 'holidays', 'version', 'reason'])('refuses an update without %s', async (field) => {
    const res = await request(app).put(`${url}/KE`).set('Authorization', admin).send({ ...body, [field]: undefined });
    expect(res.status).toBe(400);
    expect(res.body.message).toContain(field);
    expect(client.UpdateCountry).not.toHaveBeenCalled();
  });

  it('answers 409 when the country changed since it was read', async () => {
    client.UpdateCountry.mockImplementation((_r, cb) => cb(Object.assign(new Error('changed'), { code: 10, details: 'changed' })));
    expect((await request(app).put(`${url}/KE`).set('Authorization', admin).send(body)).status).toBe(409);
  });
});

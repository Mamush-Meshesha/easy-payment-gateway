import { expect, test } from '@playwright/test';
import { requireMerchant, SANDBOX_SUCCESS_PHONE, setTestMode, signIn, merchant } from './helpers';

/**
 * The F5 smoke suite: the paths a merchant and a payer cannot do without.
 * Runs in order (see playwright.config.ts).
 */
test.beforeEach(() => requireMerchant());

test('sign in, and a wrong password is refused with the reason', async ({ page }) => {
  await page.goto('/login');
  await page.getByLabel('Email').fill(merchant.email);
  await page.getByLabel('Password').fill(`${merchant.password}-wrong`);
  await page.getByRole('button', { name: 'Sign in' }).click();
  await expect(page.getByRole('alert')).toContainText(/invalid/i);

  await signIn(page);
  await expect(page.getByRole('navigation', { name: 'Main' })).toBeVisible();
});

test('switch environment and merchant', async ({ page }) => {
  await signIn(page);
  await setTestMode(page, true);
  await expect(page.getByRole('status').filter({ hasText: 'Test mode' })).toBeVisible();
  await setTestMode(page, false);
  await expect(page.getByRole('status').filter({ hasText: 'Test mode' })).toHaveCount(0);

  const switcher = page.getByRole('button', { name: /Switch workspace/ });
  if ((await switcher.count()) === 0) {
    test.info().annotations.push({ type: 'note', description: 'Account has one merchant: no merchant switch to test.' });
    return;
  }
  await switcher.click();
  const other = page.getByRole('menuitem').filter({ hasNot: page.getByLabel('Active') }).first();
  const name = (await other.locator('span span').first().textContent())?.trim() ?? '';
  await other.click();
  await expect(page).toHaveURL(/\/dashboard$/);
  await expect(page.getByRole('button', { name: new RegExp(`Workspace: ${name.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')}`) })).toBeVisible();
});

test('checkout: a payer pays the store QR in the sandbox', async ({ page, browser }) => {
  await signIn(page);
  await page.goto('/dashboard/qr-terminal');
  const payUrl = (await page.locator('text=/\\/pay\\//').first().textContent())?.trim() ?? '';
  expect(payUrl).toMatch(/\/pay\/[0-9a-f-]{36}$/);

  // The payer has no session.
  const payer = await (await browser.newContext()).newPage();
  await payer.goto(payUrl);
  await payer.getByLabel('Amount').fill('12.34');
  await payer.getByRole('button', { name: /Continue to pay/ }).click();
  await expect(payer).toHaveURL(/\/checkout\/s\//);

  const telebirr = payer.getByRole('radio', { name: /Telebirr/ });
  if (await telebirr.count()) await telebirr.check({ force: true });
  await payer.getByLabel(/mobile number/).fill(SANDBOX_SUCCESS_PHONE);
  await payer.getByRole('button', { name: /^Pay .*\d/ }).click();
  await expect(payer.getByRole('heading', { name: 'Payment successful' })).toBeVisible({ timeout: 45_000 });
  await payer.context().close();
});

test('payments list and detail', async ({ page }) => {
  await signIn(page);
  await setTestMode(page, true);
  await page.getByRole('navigation', { name: 'Main' }).getByRole('link', { name: 'Payments', exact: true }).click();
  await expect(page.getByRole('heading', { name: 'Payments', level: 1 })).toBeVisible();
  const firstRow = page.getByRole('row').nth(1);
  await expect(firstRow).toBeVisible();
  await firstRow.click();
  await expect(page).toHaveURL(/\/dashboard\/payments\/[0-9a-f-]{36}$/);
  await expect(page.getByRole('heading', { level: 1 })).toBeVisible();
});

test('create an API key, see it once, then revoke it', async ({ page }) => {
  await signIn(page);
  await setTestMode(page, true);
  await page.goto('/dashboard/api-keys');
  const name = `e2e smoke ${Date.now()}`;

  await page.getByRole('button', { name: 'Create test key' }).first().click();
  await page.getByLabel('Name').fill(name);
  await page.getByRole('dialog').getByRole('button', { name: /Create/ }).click();

  const reveal = page.getByRole('dialog', { name: 'Your new API key' });
  await expect(reveal.locator('code')).toHaveText(/\S{20,}/);
  await expect(reveal.getByRole('button', { name: 'Done' })).toBeDisabled();
  await reveal.getByRole('checkbox').click();
  await reveal.getByRole('button', { name: 'Done' }).click();

  // Clean up: a smoke run leaves no usable key behind.
  await page.getByRole('button', { name: `Revoke ${name}` }).click();
  await page.getByRole('button', { name: 'Revoke key' }).click();
  await expect(page.getByRole('button', { name: `Revoke ${name}` })).toHaveCount(0);
});

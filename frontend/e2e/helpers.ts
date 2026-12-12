import { expect, test, type Page } from '@playwright/test';

export const merchant = {
  email: process.env.E2E_MERCHANT_EMAIL ?? '',
  password: process.env.E2E_MERCHANT_PASSWORD ?? '',
};

/** Skips the calling test file when no merchant account is configured. */
export function requireMerchant() {
  test.skip(!merchant.email || !merchant.password, 'Set E2E_MERCHANT_EMAIL and E2E_MERCHANT_PASSWORD (see e2e/README.md)');
}

export async function signIn(page: Page, account = merchant) {
  await page.goto('/login');
  await page.getByLabel('Email').fill(account.email);
  await page.getByLabel('Password').fill(account.password);
  await page.getByRole('button', { name: 'Sign in' }).click();
  await expect(page).toHaveURL(/\/dashboard/);
}

/** Puts the dashboard in TEST or LIVE mode through the header switch. */
export async function setTestMode(page: Page, on: boolean) {
  const toggle = page.getByRole('switch', { name: 'Test mode' });
  if ((await toggle.getAttribute('aria-checked')) !== String(on)) await toggle.click();
  await expect(toggle).toHaveAttribute('aria-checked', String(on));
}

/** A sandbox wallet number that succeeds (sandbox rule: last digit 0 fails, 9 stays pending). */
export const SANDBOX_SUCCESS_PHONE = '0911234567';

export const admin = {
  email: process.env.E2E_ADMIN_EMAIL ?? '',
  password: process.env.E2E_ADMIN_PASSWORD ?? '',
};

/** Signs in as the platform admin (lands on /admin). */
export async function signInAdmin(page: Page) {
  await page.goto('/login');
  await page.getByLabel('Email').fill(admin.email);
  await page.getByLabel('Password').fill(admin.password);
  await page.getByRole('button', { name: 'Sign in' }).click();
  await expect(page).toHaveURL(/\/admin/);
}

/**
 * Waits until the page has really rendered: pages arrive in lazy pieces, so
 * "network idle" can come while a loader is still showing. Every page has an h1.
 */
export async function settled(page: Page) {
  await page.waitForLoadState('networkidle');
  await expect(page.locator('h1').first()).toBeVisible({ timeout: 15_000 });
}

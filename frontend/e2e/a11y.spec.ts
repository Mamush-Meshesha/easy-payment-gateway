import AxeBuilder from '@axe-core/playwright';
import { expect, test, type Page } from '@playwright/test';
import { admin, merchant, settled, signIn, signInAdmin } from './helpers';

/**
 * WCAG 2.1 AA scan (axe-core) of every main page, in light and dark themes.
 * Fails on serious and critical findings; minor ones are listed in the report.
 */
const THEMES = ['light', 'dark'] as const;
const TAGS = ['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa'];
const BLOCKING = new Set(['serious', 'critical']);

const PUBLIC_PAGES = ['/', '/pricing', '/products/checkout', '/solutions/ecommerce', '/company/about', '/docs', '/docs/api', '/login', '/login?mode=signup', '/scan'];
const MERCHANT_PAGES = [
  '/dashboard', '/dashboard/payments', '/dashboard/transactions', '/dashboard/cross-border', '/dashboard/refunds', '/dashboard/disputes', '/dashboard/qr-terminal',
  '/dashboard/settlements', '/dashboard/risk', '/dashboard/developers', '/dashboard/api-keys', '/dashboard/webhooks',
  '/dashboard/notifications', '/dashboard/kyc', '/dashboard/settings/business', '/dashboard/settings/payment-methods', '/dashboard/settings/team',
];
const ADMIN_PAGES = ['/admin', '/admin/approvals', '/admin/schemes', '/admin/returns', '/admin/liquidity', '/admin/compliance', '/admin/merchants', '/admin/kyc', '/admin/providers', '/admin/corridors', '/admin/countries', '/admin/pricing', '/admin/kpis', '/admin/risk', '/admin/reconciliation', '/admin/reconciliation/accounts', '/admin/reconciliation/proof', '/admin/health', '/admin/payments'];

async function scan(page: Page, paths: string[], theme: string) {
  // Never shrink an already-expanded test timeout when scan() is invoked multiple times in one test.
  test.setTimeout(Math.max(test.info().timeout, paths.length * 20_000));
  const found: string[] = [];
  for (const path of paths) {
    await page.goto(path);
    await settled(page);
    const { violations } = await new AxeBuilder({ page }).withTags(TAGS).analyze();
    for (const v of violations) {
      const where = v.nodes.slice(0, 3).map((n) => n.target.join(' ')).join(' | ');
      const line = `[${v.impact}] ${theme} ${path} ${v.id}: ${v.help} (${v.nodes.length}×) ${where}`;
      if (BLOCKING.has(v.impact ?? '')) found.push(line);
      else test.info().annotations.push({ type: 'minor', description: line });
    }
  }
  return found;
}

for (const theme of THEMES) {
  test.describe(`${theme} theme`, () => {
    test.use({ colorScheme: theme });
    test.beforeEach(async ({ page }) => {
      await page.addInitScript((t) => localStorage.setItem('easypay-theme', t), theme);
    });

    test('public and payer pages', async ({ page }) => {
      expect(await scan(page, PUBLIC_PAGES, theme)).toEqual([]);
    });

    test('merchant dashboard', async ({ page }) => {
      test.skip(!merchant.email, 'Set E2E_MERCHANT_EMAIL and E2E_MERCHANT_PASSWORD');
      test.setTimeout((MERCHANT_PAGES.length + 4) * 20_000);
      await signIn(page);
      // The payer pages for this merchant, reached from its own store link.
      await page.goto('/dashboard/qr-terminal');
      const payUrl = new URL((await page.locator('text=/\\/pay\\//').first().textContent())!.trim()).pathname;
      expect(await scan(page, [...MERCHANT_PAGES, payUrl], theme)).toEqual([]);
      await page.goto(payUrl);
      await page.getByLabel('Amount').fill('12.34');
      await page.getByRole('button', { name: /Continue to pay/ }).click();
      await page.waitForURL(/\/checkout\/s\//);
      expect(await scan(page, [new URL(page.url()).pathname], theme)).toEqual([]);
    });

    test('admin console', async ({ page }) => {
      test.skip(!admin.email, 'Set E2E_ADMIN_EMAIL and E2E_ADMIN_PASSWORD');
      await signInAdmin(page);
      expect(await scan(page, ADMIN_PAGES, theme)).toEqual([]);
    });
  });
}

/** True when the focused element shows a focus indicator (outline or ring). */
async function focusIsVisible(page: Page) {
  return page.evaluate(() => {
    const el = document.activeElement as HTMLElement | null;
    if (!el || el === document.body) return { ok: false, what: 'nothing focused' };
    // A ring may be drawn by the element or, for visually hidden inputs, by its label.
    const shows = (e: Element | null) => {
      if (!e) return false;
      const s = getComputedStyle(e);
      return (s.outlineStyle !== 'none' && parseFloat(s.outlineWidth) > 0) || s.boxShadow !== 'none';
    };
    const r = el.getBoundingClientRect();
    const visible = r.width > 0 && r.height > 0;
    return { ok: visible && (shows(el) || shows(el.closest('label'))), what: `${el.tagName.toLowerCase()} "${(el.getAttribute('aria-label') || el.textContent || '').trim().slice(0, 40)}"` };
  });
}

test.describe('keyboard', () => {
  test.beforeEach(() => test.skip(!merchant.email, 'Set E2E_MERCHANT_EMAIL and E2E_MERCHANT_PASSWORD'));

  test('sign in with the keyboard alone', async ({ page }) => {
    await page.goto('/login');
    await page.getByLabel('Email').focus();
    await page.keyboard.type(merchant.email);
    await page.keyboard.press('Tab');
    await page.keyboard.type(merchant.password);
    await page.keyboard.press('Enter');
    await expect(page).toHaveURL(/\/dashboard/);
  });

  test('skip link, then every stop in the dashboard shows focus', async ({ page }) => {
    await signIn(page);
    await page.goto('/dashboard/payments');
    await settled(page);
    await page.keyboard.press('Tab');
    await expect(page.getByRole('link', { name: 'Skip to content' })).toBeFocused();

    const missing: string[] = [];
    for (let i = 0; i < 40; i++) {
      await page.keyboard.press('Tab');
      const f = await focusIsVisible(page);
      // Focus left the page: every stop has been visited.
      if (f.what === 'nothing focused' && i > 0) break;
      if (!f.ok) missing.push(`${i}: ${f.what}`);
    }
    expect(missing).toEqual([]);
  });

  test('dialogs: scanned open, Escape closes, focus returns', async ({ page }) => {
    await signIn(page);
    await page.goto('/dashboard/api-keys');
    const open = page.getByRole('button', { name: /^Create (test|live) key$/ }).first();
    await open.click();
    await expect(page.getByRole('dialog')).toBeVisible();
    const dialogScan = await new AxeBuilder({ page }).withTags(TAGS).include('[role="dialog"]').analyze();
    expect(dialogScan.violations.filter((v) => BLOCKING.has(v.impact ?? '')).map((v) => v.id)).toEqual([]);
    await page.keyboard.press('Escape');
    await expect(page.getByRole('dialog')).toHaveCount(0);
    await expect(open).toBeFocused();

    await page.keyboard.press('Control+k');
    await expect(page.getByRole('dialog')).toBeVisible();
    const paletteScan = await new AxeBuilder({ page }).withTags(TAGS).include('[role="dialog"]').analyze();
    expect(paletteScan.violations.filter((v) => BLOCKING.has(v.impact ?? '')).map((v) => v.id)).toEqual([]);
    await page.keyboard.press('Escape');
    await expect(page.getByRole('dialog')).toHaveCount(0);
  });

  test('admin rule builder dialog', async ({ page }) => {
    test.skip(!admin.email, 'Set E2E_ADMIN_EMAIL and E2E_ADMIN_PASSWORD');
    await signInAdmin(page);
    await page.goto('/admin/risk');
    await page.getByRole('button', { name: 'New rule' }).click();
    await page.getByRole('button', { name: 'Add condition' }).click();
    const scan = await new AxeBuilder({ page }).withTags(TAGS).include('[role="dialog"]').analyze();
    expect(scan.violations.filter((v) => BLOCKING.has(v.impact ?? '')).map((v) => `${v.id}: ${v.nodes.map((n) => n.html.slice(0, 80)).join(' | ')}`)).toEqual([]);
  });
});

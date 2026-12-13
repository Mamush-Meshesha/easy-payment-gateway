# Smoke tests (Playwright)

- `smoke.spec.ts`: the paths a merchant and a payer cannot do without: sign in, switch environment
  and merchant, pay the store QR in the sandbox, open a payment, create and revoke an API key.
- `a11y.spec.ts`: axe-core WCAG 2.1 AA scan of every main page in light and dark (fails on serious
  and critical findings), keyboard-only sign in, focus visible at every Tab stop, dialogs scanned
  open, and focus returned to the opener when a dialog closes.

They run against a real stack, so start it first (`docker compose up -d` at the repo root).
The Vite dev server is started for you unless `E2E_BASE_URL` points elsewhere.

```sh
E2E_MERCHANT_EMAIL=owner@example.test E2E_MERCHANT_PASSWORD=... npm run test:e2e                 # everything
npx playwright test e2e/a11y.spec.ts   # accessibility only
```

| Variable | Meaning |
| --- | --- |
| `E2E_MERCHANT_EMAIL`, `E2E_MERCHANT_PASSWORD` | A merchant owner or admin. Without them every test is skipped. |
| `E2E_ADMIN_EMAIL`, `E2E_ADMIN_PASSWORD` | A platform admin, for the admin console scans. Optional. |
| `E2E_BASE_URL` | Frontend to test. Default `http://localhost:5173` (dev server started automatically). |

The checkout test needs public payments to use the sandbox (`PUBLIC_QR_ENVIRONMENT=TEST`).
Browsers: `npx playwright install chromium` once.

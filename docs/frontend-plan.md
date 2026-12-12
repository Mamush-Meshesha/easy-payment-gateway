# Frontend plan: industry-standard, multi-tenant, responsive

Scope: `frontend/` (React 19, Vite, Tailwind 3, shadcn/Base UI, Redux Toolkit, Recharts).
Goal: a merchant dashboard and admin console comparable to Stripe, Adyen or Paystack:
calm and dense, correct per tenant and per environment, usable on a phone, and built
from one small set of components. No rewrite of the stack: the libraries already in
`package.json` are enough. Two small additions are proposed (§ Libraries).

## Progress

| Step | Status | Notes |
|---|---|---|
| F0 Foundation | ✅ Done (10 Dec 2026) | Tailwind v4, OKLCH tokens + dark mode, shadcn primitives, one HTTP layer (`lib/http.ts`), `lib/format.ts` (go-money exponents), theme provider, pattern components (`components/patterns`), dev gallery at `/dev/patterns`. Checked at 360/768/1024/1440 in light and dark. Legacy CSS aliases remain until F2. |
| F1 Shell and multi-tenancy | ✅ Done (10 Dec 2026) | Memberships at login (auth-service, with merchant names); dashboard-service honours `X-Merchant-Id` only for the caller's own merchants and checks the role at that merchant, `X-Environment` TEST/LIVE (400 otherwise); one AppShell for merchant and admin (sidebar/drawer, workspace switcher, test-mode toggle + banner, ⌘K palette, real notifications, user menu); `can()` permissions on nav and routes; fake demo logins removed; 403/404/session-expired. Refresh token in an httpOnly cookie is still open (hardening). |
| F2 Merchant dashboard | 🟡 In progress | Done: Home (stats, volume chart, balances, needs-attention), Payments (URL filters, cursor paging, CSV export), Payment detail (activity, cross-border journey, refund with idempotency key), Balances & payouts (balances per currency, payout history, payout destinations: owner-only edit), Refunds (list, per-payment panel), Disputes (list, detail, accept with confirmation), Developers (overview, API keys: secret only, shown once, revoke; webhooks: one endpoint per environment, LIVE https-only, signing secret shown once, delivery log with payload and resend), Settings (business profile with editable display name, payment methods on/off, team: invite by one-time link, change role, remove). Backend: payment list filters + keyset paging, stats, legs, history, dashboard refund, typed payout list, refunds/disputes scoped by merchant + environment, dispute-service internal-only, merchant-scoped API key/webhook routes (raw keys no longer stored), webhook deliveries scoped by environment, payment methods fail closed (explicit enabled list, config event envelope fixed), merchant profile read no longer leaks webhook secrets or creates merchants, preferences mass-assignment route removed, team API in auth-service (Invitation table). Onboarding: 5-step business verification (business, contact, representative, documents, review) with per-country rules from `merchant-service/src/config/kyc-requirements.json` (ET, KE, RW); documents sniffed by magic bytes, encrypted AES-256-GCM and stored in S3-compatible object storage (SeaweedFS locally; uploads fail closed with 503 until storage is configured); admin approve/reject is atomic and a rejection needs a reason; LIVE API keys, LIVE webhooks and LIVE payments require a VERIFIED business. Transactions (ledger entries with signed changes per balance, keyset cursor; ledger reads now check the caller's merchant) and Notifications (sent emails/SMS) rebuilt; unused page CSS and old components removed. Legacy CSS aliases and `DashboardShared.css` stay until the two F3 admin pages that import them are rebuilt. |
| F3 Admin console | ✅ Done | Done: Overview (platform volume, success rate, merchants, KYC queue, needs-attention, success rate per payment method; payment stats allow "all merchants" for super admins only). Admins can switch TEST/LIVE. Merchants: list (search, status filter) and detail (profile, KYC, integration counts); approve/suspend/reactivate need a reason, run in one transaction with a status history row, and the ledger freezes/unfreezes accounts (events keyed by merchant so they stay in order); admin-service merchant proxies removed. KYC review: queue (oldest submission first, search, status filter) and review page reusing the merchant summary; approve, or reject with a reason the merchant sees and optional documents to replace; the reviewer and time are recorded, no storage keys are exposed, decisions are 409 when not under review. Providers: the real provider-service catalog (live configured or not, own sandbox or simulated, currencies) with payments and success rate per provider for the range; pause/resume with a reason, kept with the provider (who and when); a paused provider refuses new payments and payouts but still takes refunds and status queries; the fake admin-service provider table is gone. Legacy alias block and DashboardShared.css deleted. Corridors & FX: corridors with route, providers, per-payment limits, daily limit used today, and whether their FX rate is current, stale or missing; add/edit (route fixed once created, providers from the catalog, amounts in major units, converted exactly); exchange rates with base and effective rate (spread), age, stale flag and who set them; a new rate more than 10% off the current one needs an explicit check; per-merchant corridor switches on the merchant page. Reconciliation done (admin-only via admin-service; public `/api/v1/reconciliation` closed; statement upload, jobs, exceptions with audited resolve). System health done (real probes from one env-overridable catalog: query, Redis ping, HTTP health body, gRPC port; nothing reported up unless checked; payment-path impact summary). KPI vs baseline done (per corridor and amount band: median/p90 settlement time and all-in cost from `payment_legs` next to the current-route baseline; settled end to end count; CSV export; follows TEST/LIVE). F3 complete. |
| F4 Checkout and public site | ✅ Done | Checkout, pay-by-QR, QR display and scan (shared `CheckoutShell`, polling, result pages, cross-border amounts, TEST banner; backend refuses to restart a payment already sent to a provider). Public site: new header (menus, mobile sheet, theme toggle) and footer from one nav list; marketing pages on one `MarketingPage` template and docs on `DocsPage`, rewritten from what the code does; Blog, Community, Careers and Payment links pages removed; Contact shown only when `VITE_SUPPORT_EMAIL` is set. |
| F5 Quality gate | ✅ Done | Lint 0; risk/billing closed at the gateway; risk rules (admin) and risk decisions (merchant) rebuilt safely; Subscriptions removed; Login and QR terminal rebuilt (no legacy pages left besides the Mock 3DS screen). Playwright smoke suite in `frontend/e2e` (`npm run test:e2e`); accessibility: axe WCAG 2.1 AA scan of every main page in both themes, keyboard and dialog checks, all passing. Lighthouse on checkout: mobile 94–96, desktop 100 (payer pages are their own entry, see below). F5 done. |

## What is wrong today (measured, 10 Dec 2026)

**Multi-tenancy is not real**
- Login keeps only `roles[0]`. A user who belongs to two merchants can only ever see the first. There is no workspace switcher.
- There is no TEST/LIVE switch. The frontend never sends `X-Environment`, and dashboard-service defaults to `LIVE`, so a merchant **cannot see its sandbox payments at all**. Stripe's "test mode" toggle and banner are the norm.
- The frontend sends `X-Merchant-Id`, but dashboard-service ignores it (it takes the first merchant role from the JWT). Switching tenants needs a small backend change (below).
- One `role` per user in the store, so the owner/admin/developer permissions are not enforced in the UI per merchant.
- **Fake logins ship to production.** `DevRoleSwitcher` (on every page) and the Login page's "quick demo" buttons write invented users and tokens (`demo_merchant_owner_jwt_token`) into the store. The backend rejects them, so the user sees a dashboard that silently fails.
- Tokens (access and refresh) are kept in `localStorage`, readable by any injected script.

**Looks dated and inconsistent ("boring")**
- Three colour systems at once: shadcn CSS variables, a custom `--brand-*` set (indigo), and **293 hard-coded hex colours (57 distinct)**, e.g. the sidebar uses `#0284c7` (sky) while the theme says indigo.
- **339 arbitrary font sizes** (`text-[11px]`, `text-[13px]` …) instead of a type scale; two fonts declared (Geist imported, Inter used).
- Decoration instead of information: gradient hero banners, glows and blur on the dashboard home, a "Good morning, Merchant" greeting, and an always-green "All systems operational".
- **Invented data on screen:** the home chart is a hard-coded week; the notification bell shows three fixed messages ("ETB 145,200 has been transferred …"); the profile menu falls back to `admin@easypay.com` / `merch_123456789`.
- Only 18 of 58 pages use the shared `components/ui`; the rest hand-build buttons, badges and tables.

**Not responsive**
- The core merchant pages have **zero** responsive breakpoints and heavy inline `style={{…}}`: Payments (43 inline styles), Payment details (40), Settlements (49), Transactions (29), API keys (25), Webhooks, Webhook logs (42), KYC (55). Wide tables have no small-screen layout.
- The shell (sidebar drawer) is responsive; the pages inside it are not.

**Code health**
- Three ways to call the API: `lib/api.ts` (20 files), `lib/fetchAuth.ts` (7) and RTK Query (6), plus raw `fetch`. Each handles errors, auth and tenancy differently.
- ESLint: **313 errors** (145 `any`, 86 unused variables, 62 fast-refresh, 8 set-state-in-effect).
- No shared loading, empty or error states; the catch-all route renders a bare `<div>404 Not Found</div>`.
- Almost no accessibility (20 `aria-` attributes in the whole app); currency formatting assumes 2 decimals and the `en-ET` locale everywhere.

**Missing for EAG-03 (cross-border)**
- Nothing shows the settlement currency, FX rate or legs of a payment, the payout destinations, the payouts list, corridors or FX rates, although the APIs now exist (3.4–3.13, 4.2).

## Design direction

- **Neutral surfaces, one accent.** Light and dark themes from one token set (`--background`, `--foreground`, `--muted`, `--border`, `--primary`, plus semantic `--success`, `--warning`, `--danger`, `--info`). The brand colour is used for primary actions and the active nav item only.
- **Type scale:** Geist for UI and tabular numbers (`font-variant-numeric: tabular-nums`) for amounts; sizes `xs/sm/base/lg/xl/2xl` only.
- **Density:** 14 px body text, 36–40 px rows, 8 px spacing grid. Data first: no hero banners inside the dashboard.
- **States everywhere:** a skeleton while loading, an empty state that says what to do next, and an error state with a retry button.
- **Test mode is unmistakable:** an orange top bar "TEST MODE: data is simulated" and an orange toggle, as Stripe does.
- **Mobile:** every list becomes stacked cards under `md`; filters go into a sheet; primary actions stay reachable. Breakpoints are checked at 360, 768, 1024 and 1440 px.

## F0 Foundation (do first: everything else builds on it)

**Files:** `src/index.css`, `tailwind.config.js`, `src/components/ui/*`, new `src/components/patterns/*`, `src/lib/format.ts`, `src/services/api/*`.

1. **Tokens.** Replace both variable sets with one shadcn token set for light and dark. Add the semantic colours. Remove the body gradient. Delete `App.css` leftovers.
2. **Components.** Use the shadcn primitives (button, input, select, dialog, dropdown, badge, card, table, plus sheet, tabs, tooltip, skeleton, toast, command, switch). Add patterns built on them:
   - `PageHeader` (title, description, actions);
   - `StatCard`;
   - `DataTable` (sorting, pagination, column visibility, row click; becomes a card list under `md`);
   - `FilterBar` (date range, status, search; in a sheet on mobile);
   - `EmptyState`, `ErrorState`;
   - `StatusBadge` (one mapping for payment, refund, payout and dispute states);
   - `Money` (amount + currency, correct exponent per currency);
   - `DateTime` (relative time with the absolute time in a tooltip);
   - `CopyButton`, `KeyValueList`, `Timeline`.
3. **One data layer: RTK Query.**
   - **One base query:** a single `baseQuery` adds `Authorization`, the active merchant (`X-Merchant-Id`) and environment (`X-Environment`), refreshes the token once on 401, and maps API errors (`{error, message, reference}`) to one shape.
   - **Migration:** move the 20 `apiFetch` and 7 `fetchAuth` users onto it, then delete `lib/api.ts` and `lib/fetchAuth.ts`.
4. **Formatting.** `format.ts`: money from minor units with `Intl.NumberFormat` and the currency's own exponent (ETB/KES 2, XOF 0); the locale comes from user preferences.

## F1 Shell and multi-tenancy

**Files:** `src/layouts/*`, `src/store/slices/*`, `src/app/router.tsx`, `src/pages/auth/Login.tsx`, `src/components/layout/ProtectedRoute.tsx`.

1. **Session model.** Store the user and all of their memberships (`roles[]`: merchant, role). The active merchant and the environment live in a `workspace` slice, persisted per user. Switching either one clears the RTK Query cache, so no data leaks between tenants.
2. **One app shell for merchant and admin:**
   - **Sidebar:** collapsible, grouped (Payments, Balances, Customers, Developers, Settings); it becomes a drawer on mobile.
   - **Top bar:** workspace switcher (merchant name, role and environment), test-mode toggle, search (⌘K command palette over pages and payment ids), real notifications from the notifications API, and the user menu.
   - **Test-mode banner** across the top when `TEST`.
3. **Permissions.** One `can(action)` helper from the active membership's role (owner, admin, developer, viewer) hides navigation and disables actions. The backend still enforces; the UI just doesn't offer what will be refused.
4. **Remove fake auth.** `DevRoleSwitcher` and the quick-demo buttons are rendered only when `import.meta.env.DEV`; no invented tokens in production builds. Add real 404, 403 and session-expired pages.
5. **Backend changes needed** (small, done in this step):
   - dashboard-service: honour `X-Merchant-Id` **only if** the JWT has a role for that merchant (403 otherwise); today it takes the first role.
   - auth-service: return memberships with merchant names at login, so the switcher can show names, not ids.
   - Later (security hardening): refresh token in an `httpOnly` cookie instead of `localStorage`.

## F2 Merchant dashboard (page by page, each fully responsive)

**Order by use:** Home → Payments → Payment detail → Balances & payouts → Refunds/Disputes → Developers → Settings → Onboarding.

- **Home:**
  - real KPIs (gross volume, net, success rate, refunds) for a chosen period;
  - a volume chart from the API (replaces the hard-coded week);
  - balances per currency (available, pending);
  - recent payments; "what needs attention" (failed webhooks, open disputes, KYC steps).
- **Payments:**
  - a `DataTable` with filters (status, method, date, amount, currency, reference) and URL query state, so a filtered view can be shared;
  - CSV export;
  - a cross-border badge.
- **Payment detail:**
  - amount, status, timeline (state history);
  - **legs** (collection, FX, payout) with time and cost;
  - FX rate and settlement amount;
  - refund action (domestic only, as the API allows); raw events.
- **Balances & payouts** (EAG-03):
  - balances per currency;
  - payouts list (`GET /api/v1/payouts`) with masked destinations and status;
  - payout destinations per currency (owner-only edit, as the API enforces).
- **Developers:**
  - API keys: TEST/LIVE, show-once secret, revoke;
  - webhooks: endpoints, delivery logs with retry, signing-secret rotation;
  - quickstart snippets using the real SDK.
- **Settings:** business profile, team members and roles (needs an API, see Dependencies), payment methods, notification preferences.
- **Onboarding/KYC:** a stepper with saved progress and clear document requirements per country.

## F3 Admin console

- Overview with platform KPIs: volume, success rate per provider, queue/health.
- Merchants: list, detail and actions (approve, suspend, limits), all with a reason; KYC review queue.
- Providers.
- **Corridors and FX rates** on the new admin endpoints (`/api/v1/admin/corridors`, `/api/v1/admin/fx/rates`), including enabling a merchant on a corridor.
- Reconciliation uploads and breaks.
- System health.
- **KPI vs baseline** per corridor (needs 3.11).
- Every admin action asks for confirmation and shows the API's error message.

## F4 Checkout and public site

- **Checkout, QR pay and scan:**
  - mobile-first at 360 px;
  - clear amount and merchant;
  - provider choice;
  - a waiting state while the payer approves on their phone;
  - result pages;
  - amounts in the payer's currency, with the converted amount for cross-border.
- **Public site:** reuse the tokens and components; replace the 82 inline styles in `PublicLayout`; the mega-menu and footer become responsive; remove claims the product does not support.

## F5 Quality gate (applies to every step; final pass at the end)

- ESLint 0 errors (the 313 removed as pages are touched; no new `any`).
- Accessibility: keyboard navigation, focus rings, labels, `aria` on icon buttons, contrast AA in both themes.
- Responsive check at 360/768/1024/1440 for every page in F2–F4.
- Playwright smoke tests:
  - login;
  - switch merchant and environment;
  - payments list and detail;
  - create an API key;
  - checkout happy path.
- Performance: route-level code splitting (already lazy), charts loaded only where used, Lighthouse ≥ 90 on checkout.

### Done in F5 so far

- The gateway no longer routes `/api/v1/risk` or `/api/v1/billing` (both were open without a login and leaked other merchants' data).
- Risk rules are platform-wide, so they are an admin page (`/admin/risk`, through admin-service). Rules are validated by risk-service, record who made and changed them, and are turned off rather than edited.
- Merchants see the risk decisions on their own payments (`/dashboard/risk`, through dashboard-service, scoped to the merchant and environment in the session).

### Lighthouse (checkout, production build)

| Page | Mobile (slow 4G, 4× CPU) | Desktop | Accessibility | Best practices |
| --- | --- | --- | --- | --- |
| Checkout | 94–96 (was 72–76) | 100 | 100 | 100 |
| Pay (store QR) | 97 | 100 | 100 | 100 |

Payer pages (`/checkout`, `/pay`, `/qr`, `/scan`) are a separate entry, `pay.html` → `src/payer/`, without react-router, the Redux store or the app shell. Rewrites: `vercel.json` in production, a small plugin in `vite.config.ts` for dev and preview. Checkout and pay are bundled into that entry; the QR pages and the "Pay on another phone" dialog load on demand. A link to a payer page inside the main app does a full load (`app/PayerPage.tsx`), and says so instead of looping if a host lacks the rewrite. SEO reads low on these pages by design: `robots.txt` and `noindex` keep payer links out of search.

### QR terminal: store code only

The fixed-amount invoice QR made the merchant paste a secret API key into the browser and used a hard-coded provider id, so it is gone. The page shows the merchant's permanent store code (payer enters the amount). A fixed-amount code returns only with a dashboard endpoint that creates the payment from the signed-in session.

### Subscriptions: removed until there is a payer-approved flow

billing-service charged stored `TOKEN` payment methods on a schedule, but EasyPay's wallets (telebirr, M-Pesa, CBE Birr) need the payer to approve each payment, so it could not collect. It also hard-coded LIVE. The pages are removed and billing-service stays internal. Recurring billing comes back only with a flow the payer approves each cycle, for example an invoice link sent per period.

## Libraries

Keep the current stack. Add two libraries:
- **`@tanstack/react-table`:** sorting, pagination and column state for `DataTable`; headless, so it fits shadcn.
- **`react-hook-form` + `zod`:** forms with validation shared between client checks and error messages (KYC, settings, admin actions).

Remove unused or duplicated packages: `classnames` and `cn` (use `lib/utils.ts` `cn`), and the `framer-motion` uses that only animate decoration.

## Dependencies on the backend

| Need | Service | Step |
|---|---|---|
| Honour `X-Merchant-Id`, validated against JWT roles | dashboard-service | F1 |
| Memberships with merchant names at login | auth-service | F1 |
| Volume/time-series metrics for the home chart | dashboard-service (reporting) | F2 |
| Team members and invitations | auth-service | F2 ✅ |
| Payment legs on the payment detail read | dashboard-service | F2 |
| KPI vs baseline | dashboard/reporting (3.11) | F3 |
| Refresh token in `httpOnly` cookie | auth-service | Hardening |

## Order and effort (one developer)

| Step | Effort | Result |
|---|---|---|
| F0 | 3–4 days | Tokens, components, one data layer |
| F1 | 3–4 days | Real tenancy and test mode; no fake auth |
| F2 | 6–8 days | Merchant dashboard rebuilt, responsive |
| F3 | 3–4 days | Admin console incl. corridors/FX |
| F4 | 2–3 days | Checkout and public site |
| F5 | ongoing + 1–2 days | Lint 0, a11y, smoke tests |

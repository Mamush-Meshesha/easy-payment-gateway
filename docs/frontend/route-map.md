# Route Map

## Public Routes
- `/login` : Authentication entry point.
- `/register` : Merchant onboarding.
- `/forgot-password`, `/reset-password` : Recovery flows.

## Customer Routes (Public Checkout)
- `/checkout/:paymentId` : Standalone, mobile-first checkout UI for end-customers to fulfill payment intents.
- `/checkout/s/:sessionId` : A cross-border checkout: the payer picks country and method, sees the price in their own currency.
- `/payment/success`, `/payment/failed`, `/payment/pending` : Post-checkout status pages.

## Merchant Dashboard Routes (Protected)
- `/dashboard` : Global metrics and overview.
- `/dashboard/payments` : Payment ledger and filters.
- `/dashboard/payments/:id` : Detailed payment timeline and lifecycle.
- `/dashboard/transactions` : Underlying system transactions.
- `/dashboard/refunds` : Refund ledger.
- `/dashboard/refunds/:id` : Refund details.
- `/dashboard/settlements` : Payout/Settlement tracking.
- `/dashboard/cross-border` : Corridors, prices in force and payer countries.
- `/dashboard/invoices` : Fee invoices.
- `/dashboard/api-keys` : Key rotation and reveal (Developer context).
- `/dashboard/webhooks` : Subscriptions and delivery history.
- `/dashboard/notifications` : Email/SMS delivery tracking.
- `/dashboard/reports` : CSV/PDF statement exports.
- `/dashboard/settings` : Business info and configuration.

## Developer Portal Routes (Protected)
- `/developer/api-reference` : API documentation.
- `/developer/events` : Event types and schemas.
- `/developer/sandbox` : Testing tools.

## Admin Portal Routes (Strictly SUPER_ADMIN)
- `/admin` : System overview.
- `/admin/merchants` : Global merchant directory.
- `/admin/merchants/:id` : Merchant suspension, configuration overrides, limits.
- `/admin/risk` : Velocity rules, risk flagging.
- `/admin/countries`, `/admin/corridors`, `/admin/schemes` : What is open, for which merchants, over which rails; certification.
- `/admin/approvals` : Changes that wait for a second administrator.
- `/admin/liquidity` : Balances at partners, netting cycles and bank instructions.
- `/admin/returns` : Payouts that failed and payers who are still owed their money.
- `/admin/compliance`, `/admin/compliance/{lists,rules,reports}` : Held payments, screening lists, limits and reports.
- `/admin/pricing`, `/admin/pricing/{costs,shares,taxes,owed}` : Prices, partner costs, revenue shares and taxes.
- `/admin/kpis` : Corridors compared with the route used before.
- `/admin/reconciliation` : Accounts at partners, breaks, statements and the daily proof.
- `/admin/audit-logs` : Security tracking.

# One-off release task: applies every reviewed migration, then exits.
# Runs infra/scripts/run-migrations.sh with DATABASE_URL from Secrets Manager.
# Build from the repository root:
#   docker build -f infra/migrator/Dockerfile -t payment-gateway/migrator .
FROM node:20-alpine

# Same Prisma as the services (package.json); psql applies the Go SQL files.
ARG PRISMA_VERSION=6.19.3
RUN apk add --no-cache bash openssl postgresql16-client \
 && npm install -g "prisma@${PRISMA_VERSION}" \
 && npm cache clean --force

WORKDIR /app
COPY infra/scripts/run-migrations.sh infra/scripts/run-migrations.sh

# Prisma services: schema and migrations only.
COPY services/auth-service/prisma services/auth-service/prisma
COPY services/merchant-service/prisma services/merchant-service/prisma
COPY services/notification-service/prisma services/notification-service/prisma
COPY services/reporting-service/prisma services/reporting-service/prisma
COPY services/admin-service/prisma services/admin-service/prisma

# Go services: embedded SQL migrations.
COPY services/billing-service/migrations services/billing-service/migrations
COPY services/compliance-service/migrations services/compliance-service/migrations
COPY services/dispute-service/migrations services/dispute-service/migrations
COPY services/fx-service/migrations services/fx-service/migrations
COPY services/ledger-service/migrations services/ledger-service/migrations
COPY services/liquidity-service/migrations services/liquidity-service/migrations
COPY services/payment-service/migrations services/payment-service/migrations
COPY services/pricing-service/migrations services/pricing-service/migrations
COPY services/provider-service/migrations services/provider-service/migrations
COPY services/reconciliation-service/migrations services/reconciliation-service/migrations
COPY services/risk-service/migrations services/risk-service/migrations
COPY services/routing-service/migrations services/routing-service/migrations
COPY services/settlement-service/migrations services/settlement-service/migrations
COPY services/transaction-service/migrations services/transaction-service/migrations
COPY services/webhook-service/migrations services/webhook-service/migrations

USER node
ENTRYPOINT ["bash", "infra/scripts/run-migrations.sh"]

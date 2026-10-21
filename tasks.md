# Phase 3 Tasks: Auth & Merchant Services

*This document outlines the detailed, step-by-step tasks required to implement the Auth and Merchant services in a production-ready manner.*

## 1. Project Scaffolding
- [x] Initialize `package.json` for both `auth-service` and `merchant-service`.
- [x] Install production dependencies (Express, Prisma, Zod, jsonwebtoken, bcrypt, helmet, cors).
- [x] Install dev dependencies (TypeScript, Jest, Supertest, ESLint, Prettier, nodemon).
- [x] Configure `tsconfig.json` for both services.
- [x] Configure ESLint and Prettier for strict code quality.

## 2. Database & ORM Setup
- [x] Create `schema.prisma` for `auth-service` (User, Role, UserRole, AuditLog).
- [x] Create `schema.prisma` for `merchant-service` (Merchant, ApiKey, WebhookConfig).
- [x] Run initial migrations to generate the databases inside the local Postgres container.
- [x] Setup singleton Prisma clients in the `dal/` layer.

## 3. Core Architecture Implementation (Auth Service)
- [x] Implement `utils/logger.ts` for structured JSON logging.
- [x] Implement `middlewares/errorHandler.ts` (mapping Zod errors, internal errors, etc. securely).
- [x] Implement `middlewares/rateLimiter.ts` using Redis (or memory temporarily if Redis setup requires extra library).
- [x] Implement `dtos/auth.dto.ts` with class-validator schemas.
- [x] Implement `services/auth.service.ts` containing bcrypt hashing, JWT issuance, and business logic.
- [x] Implement `controller/auth.controller.ts`.
- [x] Wire up `routes/auth.routes.ts` and mount in `app.ts`.

## 4. Core Architecture Implementation (Merchant Service)
- [x] Implement standard middlewares (Logger, Error Handler).
- [x] Implement `middlewares/auth.middleware.ts` to protect routes by validating the JWT from the Auth service.
- [x] Implement `dtos/merchant.dto.ts` with class-validator schemas.
- [x] Implement `services/merchant.service.ts` containing API key generation logic (hashing the key before DB storage, returning raw key only once).
- [x] Implement `controller/merchant.controller.ts`.
- [x] Wire up `routes/merchant.routes.ts` and mount in `app.ts`.

## 5. Automated Testing
- [x] Setup Jest configuration.
- [x] Write unit tests for `auth.service.ts` (password hashing, token generation).
- [x] Write unit tests for `merchant.service.ts` (API key secure generation).
- [x] Write integration tests for Auth endpoints (`POST /login` with valid/invalid credentials).
- [x] Write integration tests for Merchant endpoints (`POST /api-keys` ensuring proper RBAC/auth protection).

## 6. Dockerization
- [x] Create production-ready `Dockerfile` for `auth-service` (multi-stage build).
- [x] Create production-ready `Dockerfile` for `merchant-service` (multi-stage build).
- [x] Update `docker-compose.yml` to build and mount these services properly instead of the placeholder `tail -f /dev/null`.

## 7. Verification
- [x] Run full test suite (`npm run test`).
- [x] Spin up Docker Compose and execute E2E manual curl/Postman tests against the Nginx API gateway.

FROM node:20-alpine AS builder

WORKDIR /app

# Copy root configurations (if any) and package.json
COPY package*.json ./
COPY packages/ ./packages/
COPY services/auth-service/package*.json ./services/auth-service/

WORKDIR /app
RUN --mount=type=cache,target=/root/.npm npm config set registry https://registry.npmjs.org/ && npm config set fetch-retry-maxtimeout 600000 && npm config set fetch-retries 5 && npm install --no-audit --no-fund --legacy-peer-deps && npm install @bufbuild/protobuf@^2.15.0 --no-audit --no-fund --legacy-peer-deps

WORKDIR /app
COPY . .

WORKDIR /app/services/auth-service
# Run prisma generate if prisma schema exists
RUN if [ -d "prisma" ]; then npx prisma generate; fi

# Build TypeScript
RUN npm run build

# Final runtime image
FROM node:20-alpine
WORKDIR /app/services/auth-service

# Copy node_modules and src/dist from builder
COPY --from=builder /app/services/auth-service .
COPY --from=builder /app/node_modules /app/node_modules

# Copy local packages that are symlinked by npm
COPY --from=builder /app/packages /app/packages

RUN chown -R node:node /app
USER node

CMD ["npm", "start"]

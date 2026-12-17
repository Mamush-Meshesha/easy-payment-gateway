FROM golang:alpine AS builder

WORKDIR /app

COPY services/billing-service/go.mod services/billing-service/

WORKDIR /app/services/billing-service
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build go mod download || true

WORKDIR /app
COPY . .

WORKDIR /app/services/billing-service
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build go mod tidy && go build -o app ./cmd/server

FROM alpine:latest
WORKDIR /app
COPY --from=builder /app/services/billing-service/app .

RUN adduser -D -u 10001 appuser && chown -R appuser:appuser /app
USER appuser

CMD ["./app"]

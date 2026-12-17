FROM golang:alpine AS builder

WORKDIR /app

COPY services/dispute-service/go.mod services/dispute-service/

WORKDIR /app/services/dispute-service
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build go mod download || true

WORKDIR /app
COPY . .

WORKDIR /app/services/dispute-service
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build go mod tidy && go build -o app ./cmd/server

FROM alpine:latest
WORKDIR /app
COPY --from=builder /app/services/dispute-service/app .

RUN adduser -D -u 10001 appuser && chown -R appuser:appuser /app
USER appuser

CMD ["./app"]

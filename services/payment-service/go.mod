module payment-gateway/payment-service

go 1.26.0

require (
	github.com/gin-gonic/gin v1.12.0
	github.com/google/uuid v1.6.0
	github.com/jackc/pgx/v5 v5.11.0
	github.com/segmentio/kafka-go v0.4.51
	google.golang.org/grpc v1.84.0
	google.golang.org/protobuf v1.36.12
	gorm.io/driver/postgres v1.6.3
	gorm.io/driver/sqlite v1.6.0
	gorm.io/gorm v1.31.2
	payment-gateway/go-apierrors v0.0.0-00010101000000-000000000000
	payment-gateway/go-grpc-auth v0.0.0-00010101000000-000000000000
	payment-gateway/go-migrate v0.0.0
)

require (
	github.com/beorn7/perks v1.0.1 // indirect
	github.com/bytedance/gopkg v0.1.4 // indirect
	github.com/bytedance/sonic v1.15.2 // indirect
	github.com/bytedance/sonic/loader v0.5.2 // indirect
	github.com/cenkalti/backoff/v5 v5.0.3 // indirect
	github.com/cespare/xxhash/v2 v2.3.0 // indirect
	github.com/cloudwego/base64x v0.1.7 // indirect
	github.com/gabriel-vasile/mimetype v1.4.15 // indirect
	github.com/gin-contrib/sse v1.1.1 // indirect
	github.com/go-logr/logr v1.4.4 // indirect
	github.com/go-logr/stdr v1.2.2 // indirect
	github.com/go-playground/locales v0.14.1 // indirect
	github.com/go-playground/universal-translator v0.18.1 // indirect
	github.com/goccy/go-json v0.10.6 // indirect
	github.com/goccy/go-yaml v1.19.2 // indirect
	github.com/grpc-ecosystem/grpc-gateway/v2 v2.30.0 // indirect
	github.com/jackc/pgpassfile v1.0.0 // indirect
	github.com/jackc/pgservicefile v0.0.0-20240606120523-5a60cdf6a761 // indirect
	github.com/jackc/puddle/v2 v2.2.2 // indirect
	github.com/jinzhu/inflection v1.0.0 // indirect
	github.com/jinzhu/now v1.1.5 // indirect
	github.com/json-iterator/go v1.1.12 // indirect
	github.com/klauspost/compress v1.20.2 // indirect
	github.com/klauspost/cpuid/v2 v2.4.0 // indirect
	github.com/leodido/go-urn v1.5.0 // indirect
	github.com/mattn/go-isatty v0.0.24 // indirect
	github.com/mattn/go-sqlite3 v1.14.22 // indirect
	github.com/modern-go/concurrent v0.0.0-20180306012644-bacd9c7ef1dd // indirect
	github.com/modern-go/reflect2 v1.0.2 // indirect
	github.com/munnerz/goautoneg v0.0.0-20191010083416-a7dc8b61c822 // indirect
	github.com/pelletier/go-toml/v2 v2.4.3 // indirect
	github.com/pierrec/lz4/v4 v4.1.15 // indirect
	github.com/prometheus/client_golang v1.24.1 // indirect
	github.com/prometheus/client_model v0.6.2 // indirect
	github.com/prometheus/common v0.70.1 // indirect
	github.com/prometheus/procfs v0.21.1 // indirect
	github.com/quic-go/qpack v0.6.0 // indirect
	github.com/quic-go/quic-go v0.61.0 // indirect
	github.com/sirupsen/logrus v1.10.2 // indirect
	github.com/twitchyliquid64/golang-asm v0.15.1 // indirect
	github.com/ugorji/go/codec v1.3.2 // indirect
	github.com/xdg-go/pbkdf2 v1.0.0 // indirect
	github.com/xdg-go/scram v1.2.0 // indirect
	github.com/xdg-go/stringprep v1.0.4 // indirect
	go.mongodb.org/mongo-driver/v2 v2.8.1 // indirect
	go.opentelemetry.io/auto/sdk v1.2.1 // indirect
	go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc v0.71.0 // indirect
	go.opentelemetry.io/otel v1.46.0 // indirect
	go.opentelemetry.io/otel/exporters/otlp/otlptrace v1.46.0 // indirect
	go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracegrpc v1.46.0 // indirect
	go.opentelemetry.io/otel/exporters/stdout/stdouttrace v1.46.0 // indirect
	go.opentelemetry.io/otel/metric v1.46.0 // indirect
	go.opentelemetry.io/otel/sdk v1.46.0 // indirect
	go.opentelemetry.io/otel/trace v1.46.0 // indirect
	go.opentelemetry.io/proto/otlp v1.11.0 // indirect
	go.uber.org/atomic v1.11.0 // indirect
	go.yaml.in/yaml/v3 v3.0.5 // indirect
	golang.org/x/arch v0.30.0 // indirect
	golang.org/x/crypto v0.61.0 // indirect
	golang.org/x/net v0.65.0 // indirect
	golang.org/x/sys v0.51.0 // indirect
	golang.org/x/text v0.45.0 // indirect
	google.golang.org/genproto/googleapis/api v0.0.0-20260819154853-08b0e4226688 // indirect
	google.golang.org/genproto/googleapis/rpc v0.0.0-20260825221802-da73d73af1c5 // indirect
)

replace payment-gateway/go-grpc-auth => ../../packages/go-grpc-auth

replace payment-gateway/ledger-service => ../ledger-service

replace payment-gateway/provider-service => ../provider-service

replace payment-gateway/risk-service => ../risk-service

require (
	github.com/go-playground/validator/v10 v10.30.3
	github.com/redis/go-redis/v9 v9.22.0
	github.com/stretchr/testify v1.12.1
	golang.org/x/sync v0.25.0
	payment-gateway/compliance-service v0.0.0-00010101000000-000000000000
	payment-gateway/fx-service v0.0.0-00010101000000-000000000000
	payment-gateway/go-money v0.0.0-00010101000000-000000000000
	payment-gateway/go-msisdn v0.0.0-00010101000000-000000000000
	payment-gateway/go-observability v0.0.0-00010101000000-000000000000
	payment-gateway/go-pii v0.0.0-00010101000000-000000000000
	payment-gateway/go-schemes v0.0.0-00010101000000-000000000000
	payment-gateway/ledger-service v0.0.0-00010101000000-000000000000
	payment-gateway/pricing-service v0.0.0-00010101000000-000000000000
	payment-gateway/provider-service v0.0.0-00010101000000-000000000000
	payment-gateway/reconciliation-service v0.0.0-00010101000000-000000000000
	payment-gateway/risk-service v0.0.0-00010101000000-000000000000
	payment-gateway/routing-service v0.0.0-00010101000000-000000000000
)

replace payment-gateway/go-observability => ../../packages/go-observability

replace payment-gateway/go-apierrors => ../../packages/go-apierrors

replace payment-gateway/pricing-service => ../../services/pricing-service

replace payment-gateway/go-money => ../../packages/go-money

replace payment-gateway/fx-service => ../fx-service

replace payment-gateway/routing-service => ../routing-service

replace payment-gateway/compliance-service => ../compliance-service

replace payment-gateway/go-pii => ../../packages/go-pii

replace payment-gateway/reconciliation-service => ../reconciliation-service

replace payment-gateway/go-iso20022 => ../../packages/go-iso20022

replace payment-gateway/go-callbackauth => ../../packages/go-callbackauth

replace payment-gateway/go-msisdn => ../../packages/go-msisdn

replace payment-gateway/go-schemes => ../../packages/go-schemes

replace payment-gateway/go-migrate => ../../packages/go-migrate

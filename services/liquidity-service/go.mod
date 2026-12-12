module payment-gateway/liquidity-service

go 1.25.0

require (
	github.com/google/uuid v1.6.0
	github.com/stretchr/testify v1.12.1
	google.golang.org/grpc v1.84.0
	google.golang.org/protobuf v1.36.12
	gorm.io/driver/postgres v1.6.3
	gorm.io/driver/sqlite v1.6.0
	gorm.io/gorm v1.31.2
	payment-gateway/go-grpc-auth v0.0.0-00010101000000-000000000000
	payment-gateway/go-iso20022 v0.0.0-00010101000000-000000000000
	payment-gateway/go-money v0.0.0-00010101000000-000000000000
	payment-gateway/ledger-service v0.0.0-00010101000000-000000000000
	payment-gateway/payment-service v0.0.0-00010101000000-000000000000
	payment-gateway/provider-service v0.0.0-00010101000000-000000000000
	payment-gateway/routing-service v0.0.0-00010101000000-000000000000
)

require (
	github.com/cespare/xxhash/v2 v2.3.0 // indirect
	github.com/go-logr/logr v1.4.4 // indirect
	github.com/go-logr/stdr v1.2.2 // indirect
	github.com/jackc/pgpassfile v1.0.0 // indirect
	github.com/jackc/pgservicefile v0.0.0-20240606120523-5a60cdf6a761 // indirect
	github.com/jackc/pgx/v5 v5.11.0 // indirect
	github.com/jackc/puddle/v2 v2.2.2 // indirect
	github.com/jinzhu/inflection v1.0.0 // indirect
	github.com/jinzhu/now v1.1.5 // indirect
	github.com/mattn/go-sqlite3 v1.14.22 // indirect
	go.opentelemetry.io/auto/sdk v1.2.1 // indirect
	go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc v0.71.0 // indirect
	go.opentelemetry.io/otel v1.46.0 // indirect
	go.opentelemetry.io/otel/exporters/stdout/stdouttrace v1.46.0 // indirect
	go.opentelemetry.io/otel/metric v1.46.0 // indirect
	go.opentelemetry.io/otel/sdk v1.46.0 // indirect
	go.opentelemetry.io/otel/trace v1.46.0 // indirect
	go.yaml.in/yaml/v3 v3.0.5 // indirect
	golang.org/x/net v0.58.0 // indirect
	golang.org/x/sync v0.22.0 // indirect
	golang.org/x/sys v0.47.0 // indirect
	golang.org/x/text v0.41.0 // indirect
	google.golang.org/genproto/googleapis/rpc v0.0.0-20260825221802-da73d73af1c5 // indirect
)

replace payment-gateway/go-grpc-auth => ../../packages/go-grpc-auth

replace payment-gateway/go-money => ../../packages/go-money

replace payment-gateway/go-iso20022 => ../../packages/go-iso20022

replace payment-gateway/go-schemes => ../../packages/go-schemes

replace payment-gateway/go-apierrors => ../../packages/go-apierrors

replace payment-gateway/go-observability => ../../packages/go-observability

replace payment-gateway/go-callbackauth => ../../packages/go-callbackauth

replace payment-gateway/go-msisdn => ../../packages/go-msisdn

replace payment-gateway/ledger-service => ../ledger-service

replace payment-gateway/payment-service => ../payment-service

replace payment-gateway/provider-service => ../provider-service

replace payment-gateway/routing-service => ../routing-service

replace payment-gateway/pricing-service => ../pricing-service

replace payment-gateway/fx-service => ../fx-service

replace payment-gateway/risk-service => ../risk-service

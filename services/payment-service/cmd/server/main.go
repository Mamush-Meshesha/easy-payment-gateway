package main

import (
	"context"
	"log"
	"net"
	"os"
	grpcauth "payment-gateway/go-grpc-auth"
	"payment-gateway/go-observability"
	pii "payment-gateway/go-pii"
	"payment-gateway/payment-service/internal/domain"
	"payment-gateway/payment-service/internal/handler/http"
	"payment-gateway/payment-service/internal/infrastructure/cache"
	"payment-gateway/payment-service/internal/infrastructure/grpcclient"
	"payment-gateway/payment-service/internal/infrastructure/grpcserver"
	"payment-gateway/payment-service/internal/infrastructure/kafka"
	"payment-gateway/payment-service/internal/infrastructure/router"
	"payment-gateway/payment-service/internal/infrastructure/workers"
	"payment-gateway/payment-service/internal/repository"
	"payment-gateway/payment-service/internal/service"
	pb "payment-gateway/payment-service/proto"
	rpb "payment-gateway/reconciliation-service/proto"
	"strconv"
	"time"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func main() {

	// Initialize Observability
	tp, err := observability.InitTracing("payment-service")
	if err != nil {
		log.Fatalf("failed to initialize tracing: %v", err)
	}
	defer func() {
		if err := tp.Shutdown(context.Background()); err != nil {
			log.Printf("Error shutting down tracer provider: %v", err)
		}
	}()

	// 1. Database Setup
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		dsn = "host=localhost user=postgres password=postgres dbname=payment_db port=5433 sslmode=disable"
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	if err != nil {
		log.Fatalf("failed to connect to database: %v", err)
	}
	if err := observability.LimitDB(db); err != nil {
		log.Fatalf("database connections: %v", err)
	}

	box, err := pii.New(os.Getenv("PII_ENCRYPTION_KEY"), "payer-phone")
	if err != nil {
		log.Fatalf("PII_ENCRYPTION_KEY: %v", err)
	}
	regions, err := pii.OpenRegions(context.Background(), os.Environ(), "pgx")
	if err != nil {
		log.Fatalf("personal data regions: %v", err)
	}
	box.UseRegions(regions)
	domain.ProtectMsisdns(box)

	log.Println("Running AutoMigrate for payment models...")
	if err := db.AutoMigrate(
		&domain.Payment{},
		&domain.PaymentStateHistory{},
		&domain.PaymentLeg{},
		&domain.IdempotencyKey{},
		&domain.OutboxEvent{},
		&domain.Refund{},
		&domain.RefundStateHistory{},
		&domain.Quote{},
		&domain.Invoice{},
		&domain.CheckoutSession{},
	); err != nil {
		log.Fatalf("AutoMigrate failed: %v", err)
	}
	log.Println("AutoMigrate completed successfully!")
	if n, err := repository.SealMsisdns(db); err != nil {
		log.Fatalf("encrypting stored phone numbers: %v", err)
	} else if n > 0 {
		log.Printf("Encrypted %d stored phone numbers", n)
	}

	// 2. gRPC Clients
	merchantAddr := getEnv("MERCHANT_SERVICE_ADDR", "localhost:50051")
	merchantClient, err := grpcclient.NewMerchantClient(merchantAddr)
	if err != nil {
		log.Fatalf("failed to connect to merchant service: %v", err)
	}

	riskAddr := getEnv("RISK_SERVICE_ADDR", "localhost:50054")
	riskClient, err := grpcclient.NewRiskClient(riskAddr)
	if err != nil {
		log.Fatalf("failed to connect to risk service: %v", err)
	}

	providerAddr := getEnv("PROVIDER_SERVICE_ADDR", "localhost:50052")
	providerClient, err := grpcclient.NewProviderClient(providerAddr)
	if err != nil {
		log.Fatalf("failed to connect to provider service: %v", err)
	}

	ledgerAddr := getEnv("LEDGER_SERVICE_ADDR", "localhost:50053")
	ledgerClient, err := grpcclient.NewLedgerClient(ledgerAddr)
	if err != nil {
		log.Fatalf("failed to connect to ledger service: %v", err)
	}

	pricingAddr := getEnv("PRICING_SERVICE_ADDR", "localhost:50064")
	pricingClient, err := grpcclient.NewPricingClient(pricingAddr)
	if err != nil {
		log.Fatalf("failed to connect to pricing service: %v", err)
	}

	// 3. Dependency Injection
	paymentRepo := repository.NewPaymentRepository(db)

	redisUrl := getEnv("REDIS_URL", "redis://localhost:6379")
	configCache, err := cache.NewMerchantConfigCache(redisUrl)
	if err != nil {
		log.Printf("failed to initialize redis cache, continuing without cache: %v", err)
	}

	// Cross-border payments need fx-service and routing-service. Without both
	// FX_SERVICE_ADDR and ROUTING_SERVICE_ADDR they are refused (422);
	// domestic payments are unaffected.
	var opts []service.Option
	// Pricing volume tiers count the merchant's succeeded volume over this
	// many days (default 30).
	volumeDays, err := strconv.Atoi(getEnv("PRICING_VOLUME_WINDOW_DAYS", "30"))
	if err != nil || volumeDays < 1 {
		log.Fatalf("PRICING_VOLUME_WINDOW_DAYS must be a positive whole number of days")
	}
	opts = append(opts, service.WithPricingVolumeWindow(time.Duration(volumeDays)*24*time.Hour))
	quoteTTL, err := time.ParseDuration(getEnv("QUOTE_TTL", "15m"))
	if err != nil || quoteTTL <= 0 {
		log.Fatalf("QUOTE_TTL must be a positive duration, e.g. 15m")
	}
	quoteRepo := repository.NewQuoteRepository(db)
	opts = append(opts, service.WithQuotes(quoteRepo, quoteTTL))
	checkoutTTL, err := time.ParseDuration(getEnv("CHECKOUT_TTL", "24h"))
	if err != nil || checkoutTTL <= 0 {
		log.Fatalf("CHECKOUT_TTL must be a positive duration, e.g. 24h")
	}
	opts = append(opts, service.WithCheckout(repository.NewCheckoutRepository(db), checkoutTTL))
	if fxAddr := os.Getenv("FX_SERVICE_ADDR"); fxAddr != "" {
		fxClient, err := grpcclient.NewFXClient(fxAddr)
		if err != nil {
			log.Fatalf("failed to connect to fx service: %v", err)
		}
		opts = append(opts, service.WithFX(fxClient))
		log.Printf("Cross-border payments enabled (fx-service at %s)", fxAddr)
	} else {
		log.Println("FX_SERVICE_ADDR not set: cross-border payments are disabled")
	}
	if routingAddr := os.Getenv("ROUTING_SERVICE_ADDR"); routingAddr != "" {
		routingClient, err := grpcclient.NewRoutingClient(routingAddr)
		if err != nil {
			log.Fatalf("failed to connect to routing service: %v", err)
		}
		opts = append(opts, service.WithRouting(routingClient))
		log.Printf("Corridor routing enabled (routing-service at %s)", routingAddr)
	} else {
		log.Println("ROUTING_SERVICE_ADDR not set: cross-border payments are disabled")
	}

	complianceClient, err := grpcclient.NewComplianceClient(getEnv("COMPLIANCE_SERVICE_ADDR", "localhost:50070"))
	if err != nil {
		log.Fatalf("failed to connect to compliance service: %v", err)
	}
	rateHold, err := time.ParseDuration(getEnv("REVIEW_RATE_HOLD", "24h"))
	if err != nil || rateHold <= 0 {
		log.Fatalf("REVIEW_RATE_HOLD must be a positive duration, e.g. 24h")
	}
	opts = append(opts, service.WithCompliance(complianceClient, rateHold))

	settlementRepo := repository.NewSettlementRepository(db)
	opts = append(opts, service.WithSettlement(settlementRepo))
	orchestrator := service.NewPaymentOrchestrator(paymentRepo, merchantClient, configCache, riskClient, providerClient, ledgerClient, pricingClient, opts...)
	paymentHandler := http.NewPaymentHandler(orchestrator, providerClient) // provider-service verifies callbacks

	// 4. HTTP Router
	r := router.SetupRouter(paymentHandler, http.NewCheckoutHandler(orchestrator, os.Getenv("CHECKOUT_BASE_URL")))

	// 4.5 gRPC Server
	grpcPort := getEnv("GRPC_PORT", "50051")
	lis, err := net.Listen("tcp", "0.0.0.0:"+grpcPort)
	if err != nil {
		log.Fatalf("failed to listen on gRPC port: %v", err)
	}

	grpcServer, err := grpcauth.NewServerFromEnv(grpcauth.GlobalPolicy)
	if err != nil {
		log.Fatalf("gRPC server: %v", err)
	}

	invoiceRepo := repository.NewInvoiceRepository(db)
	readGrpcHandler := grpcserver.NewPaymentReadGrpcServer(paymentRepo, invoiceRepo, quoteRepo, orchestrator)
	pb.RegisterPaymentReadServiceServer(grpcServer, readGrpcHandler)

	writeGrpcHandler := grpcserver.NewPaymentWriteGrpcServer(paymentRepo, orchestrator)
	pb.RegisterPaymentWriteServiceServer(grpcServer, writeGrpcHandler)

	pb.RegisterPaymentLiquidityServiceServer(grpcServer, grpcserver.NewPaymentLiquidityGrpcServer(settlementRepo))
	movements := grpcserver.NewMovementGrpcServer(repository.NewMovementRepository(db))
	rpb.RegisterMovementSourceServer(grpcServer, movements)
	rpb.RegisterReconciledPaymentsServer(grpcServer, movements)
	pb.RegisterPaymentDisputeServiceServer(grpcServer, grpcserver.NewPaymentDisputeGrpcServer(orchestrator))
	pb.RegisterPaymentComplianceServiceServer(grpcServer, grpcserver.NewPaymentComplianceGrpcServer(paymentRepo, orchestrator))
	pb.RegisterPaymentSettlementServiceServer(grpcServer, grpcserver.NewPaymentSettlementGrpcServer(settlementRepo))

	go func() {
		log.Printf("gRPC server listening on port %s", grpcPort)
		if err := grpcServer.Serve(lis); err != nil {
			log.Fatalf("failed to serve gRPC: %v", err)
		}
	}()

	// 5. Background Workers
	kafkaBrokers := []string{getEnv("KAFKA_BROKERS", "kafka:9092")}
	transactionConsumer := kafka.NewTransactionStatusConsumer(kafkaBrokers, "transaction.status.updated", "payment-service-group", orchestrator)
	go transactionConsumer.Start(context.Background())

	merchantConfigConsumer := kafka.NewMerchantConfigConsumer(kafkaBrokers, "merchant.events", "payment-service-merchant-events-group", configCache)
	go merchantConfigConsumer.Start(context.Background())

	outboxWorker := kafka.NewOutboxRelayWorker(db, kafkaBrokers, "payment.events")
	go outboxWorker.Start(context.Background())

	ledgerWorker := workers.NewLedgerRecoveryWorker(db, ledgerClient, pricingClient, orchestrator)
	go ledgerWorker.Start(context.Background())

	// Resolves payments whose provider callback never arrived (provider status query).
	statusQuery := workers.NewStatusQueryWorker(db, orchestrator)
	statusQuery.AtOnce = 5
	if v := os.Getenv("STATUS_QUERY_AFTER"); v != "" {
		if statusQuery.QueryAfter, err = time.ParseDuration(v); err != nil || statusQuery.QueryAfter < time.Second {
			log.Fatalf("STATUS_QUERY_AFTER must be a duration of at least 1s, e.g. 2m")
		}
		statusQuery.Interval = statusQuery.QueryAfter / 2
	}
	go statusQuery.Start(context.Background())

	// Returns payments to their payers when the payout failed for good.
	go workers.NewQuoteExpiryWorker(quoteRepo).Start(context.Background())
	go workers.NewRefundWorker(db, orchestrator).Start(context.Background())
	go workers.NewRevenueWorker(settlementRepo, pricingClient, ledgerClient).Start(context.Background())
	go workers.NewInvoiceWorker(invoiceRepo, merchantClient, domain.InvoiceParty{
		Name: os.Getenv("INVOICE_SELLER_NAME"), TaxID: os.Getenv("INVOICE_SELLER_TAX_ID"),
		Address: os.Getenv("INVOICE_SELLER_ADDRESS"), Country: os.Getenv("INVOICE_SELLER_COUNTRY"),
	}).Start(context.Background())
	go workers.NewReturnWorker(settlementRepo, orchestrator).Start(context.Background())

	phoneDays, err := strconv.Atoi(getEnv("PAYER_PHONE_RETENTION_DAYS", "90"))
	if err != nil || phoneDays < 1 {
		log.Fatalf("PAYER_PHONE_RETENTION_DAYS must be a positive whole number of days")
	}
	importTime := time.Hour * 24                                                                    // 24 hours
	prunerWorker := workers.NewIdempotencyPruner(paymentRepo, quoteRepo, importTime, 30, phoneDays) // 30 days retention
	go prunerWorker.Start(context.Background())

	port := getEnv("PORT", "8084")

	log.Printf("Payment Service starting on port %s", port)
	if err := r.Run("0.0.0.0:" + port); err != nil {
		log.Fatalf("failed to run server: %v", err)
	}
}

func getEnv(key, fallback string) string {
	if value, exists := os.LookupEnv(key); exists {
		return value
	}
	return fallback
}

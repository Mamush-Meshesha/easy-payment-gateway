package main

import (
	"context"
	"log"
	"net"
	"os"
	grpcauth "payment-gateway/go-grpc-auth"
	"payment-gateway/go-observability"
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
	); err != nil {
		log.Fatalf("AutoMigrate failed: %v", err)
	}
	log.Println("AutoMigrate completed successfully!")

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

	settlementRepo := repository.NewSettlementRepository(db)
	opts = append(opts, service.WithSettlement(settlementRepo))
	orchestrator := service.NewPaymentOrchestrator(paymentRepo, merchantClient, configCache, riskClient, providerClient, ledgerClient, pricingClient, opts...)
	paymentHandler := http.NewPaymentHandler(orchestrator, providerClient) // provider-service verifies callbacks

	// 4. HTTP Router
	r := router.SetupRouter(paymentHandler)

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

	readGrpcHandler := grpcserver.NewPaymentReadGrpcServer(paymentRepo)
	pb.RegisterPaymentReadServiceServer(grpcServer, readGrpcHandler)

	writeGrpcHandler := grpcserver.NewPaymentWriteGrpcServer(paymentRepo, orchestrator)
	pb.RegisterPaymentWriteServiceServer(grpcServer, writeGrpcHandler)

	pb.RegisterPaymentLiquidityServiceServer(grpcServer, grpcserver.NewPaymentLiquidityGrpcServer(settlementRepo))
	pb.RegisterPaymentDisputeServiceServer(grpcServer, grpcserver.NewPaymentDisputeGrpcServer(orchestrator))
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
	go workers.NewStatusQueryWorker(db, orchestrator).Start(context.Background())

	// Returns payments to their payers when the payout failed for good.
	go workers.NewQuoteExpiryWorker(quoteRepo).Start(context.Background())
	go workers.NewRefundWorker(db, orchestrator).Start(context.Background())
	go workers.NewReturnWorker(settlementRepo, orchestrator).Start(context.Background())

	importTime := time.Hour * 24                                                         // 24 hours
	prunerWorker := workers.NewIdempotencyPruner(paymentRepo, quoteRepo, importTime, 30) // 30 days retention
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

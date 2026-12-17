package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"payment-gateway/go-observability"
	"strings"
	"syscall"
	"time"

	grpcauth "payment-gateway/go-grpc-auth"
	gomigrate "payment-gateway/go-migrate"

	settlementhandler "payment-gateway/settlement-service/internal/controller"
	grpcclient "payment-gateway/settlement-service/internal/infrastructure/grpcclient"
	"payment-gateway/settlement-service/internal/infrastructure/grpcserver"
	"payment-gateway/settlement-service/internal/infrastructure/provider"
	"payment-gateway/settlement-service/internal/repository"
	"payment-gateway/settlement-service/internal/service"
	"payment-gateway/settlement-service/migrations"

	"github.com/gin-gonic/gin"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func main() {

	// Initialize Observability
	tp, err := observability.InitTracing("settlement-service")
	if err != nil {
		log.Fatalf("failed to initialize tracing: %v", err)
	}
	defer func() {
		if err := tp.Shutdown(context.Background()); err != nil {
			log.Printf("Error shutting down tracer provider: %v", err)
		}
	}()

	// 1. Database
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		log.Fatal("DATABASE_URL is required but not set")
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	if err != nil {
		log.Fatalf("failed to connect to settlement database: %v", err)
	}
	if err := observability.LimitDB(db); err != nil {
		log.Fatalf("database connections: %v", err)
	}

	sqlDB, err := db.DB()
	if err != nil {
		log.Fatalf("failed to get database handle: %v", err)
	}
	if err := gomigrate.Apply(context.Background(), sqlDB, "settlement-service", migrations.FS); err != nil {
		log.Fatalf("failed to run migrations: %v", err)
	}

	// 2. Repository
	payoutRepo := repository.NewPayoutRepository(db)

	// 3. gRPC Clients
	ledgerAddr := getEnv("LEDGER_SERVICE_ADDR", "ledger-service:50053")
	ledgerClient, err := grpcclient.NewLedgerClient(ledgerAddr)
	if err != nil {
		log.Fatalf("failed to connect to ledger service: %v", err)
	}

	merchantAddr := getEnv("MERCHANT_SERVICE_ADDR", "merchant-service:50051")
	merchantClient, err := grpcclient.NewMerchantClient(merchantAddr)
	if err != nil {
		log.Fatalf("failed to connect to merchant service: %v", err)
	}

	// 4. Payout Provider: mobile money through provider-service, to the
	// merchant's payout destination. PAYOUT_ENVIRONMENT (LIVE or TEST) decides
	// whether real provider adapters or the mock/sandboxes pay out.
	payoutEnv := strings.ToUpper(strings.TrimSpace(os.Getenv("PAYOUT_ENVIRONMENT")))
	if payoutEnv != "LIVE" && payoutEnv != "TEST" {
		log.Fatal("PAYOUT_ENVIRONMENT must be LIVE or TEST")
	}
	providerAddr := os.Getenv("PROVIDER_SERVICE_ADDR")
	if providerAddr == "" {
		log.Fatal("PROVIDER_SERVICE_ADDR is required but not set")
	}
	payoutProvider, err := provider.NewMobileMoneyPayoutProvider(providerAddr)
	if err != nil {
		log.Fatalf("failed to connect to provider service: %v", err)
	}

	// 5. Service
	var opts []service.Option
	if addr := os.Getenv("ROUTING_SERVICE_ADDR"); addr != "" {
		routingClient, err := grpcclient.NewRoutingClient(addr)
		if err != nil {
			log.Fatalf("failed to connect to routing service: %v", err)
		}
		opts = append(opts, service.WithRails(routingClient))
	} else {
		log.Println("ROUTING_SERVICE_ADDR not set: payouts go to the provider their destination names, without failover")
	}
	paymentAddr := os.Getenv("PAYMENT_SERVICE_ADDR")
	if paymentAddr == "" {
		log.Fatal("PAYMENT_SERVICE_ADDR is required but not set")
	}
	paymentClient, err := grpcclient.NewPaymentClient(paymentAddr)
	if err != nil {
		log.Fatalf("failed to connect to payment service: %v", err)
	}
	opts = append(opts, service.WithPayments(paymentClient))
	settlementSvc := service.NewSettlementService(payoutRepo, ledgerClient, merchantClient, payoutProvider, payoutEnv, opts...)
	statusWorker := service.NewPayoutStatusWorker(payoutRepo, settlementSvc)
	payoutWorker := service.NewPaymentPayoutWorker(payoutRepo, paymentClient, settlementSvc, payoutEnv)
	statusWorker.AtOnce, payoutWorker.AtOnce = 4, 4 // below the service's database connections
	statusWorker.LockDB, payoutWorker.LockDB = sqlDB, sqlDB
	go statusWorker.Start(context.Background())
	go payoutWorker.Start(context.Background())

	// 6. HTTP server: health, metrics and the merchant payout list (API key).
	r := gin.New()
	r.Use(observability.MetricsMiddleware())
	r.GET("/metrics", observability.MetricsHandler())
	r.Use(gin.Logger(), gin.Recovery())

	r.GET("/health", func(c *gin.Context) {
		c.JSON(200, gin.H{"status": "ok", "service": "settlement-service"})
	})

	// Merchant-facing, authenticated by API key (routed by the gateway).
	settlementhandler.NewPublicPayoutsHandler(payoutRepo, merchantClient).RegisterRoutes(r)

	port := getEnv("PORT", "3010")
	go func() {
		log.Printf("Settlement Service listening on :%s", port)
		if err := r.Run(":" + port); err != nil {
			log.Fatalf("Settlement Service HTTP server failed: %v", err)
		}
	}()

	// 7. Internal settlement API: HTTPS with required client certificates, so
	// every caller has a verified service identity. Without certificates it is
	// not served at all (development only; staging/production refuse to start).
	internalTLS, err := grpcauth.LoadHTTPServerMTLSConfig(
		os.Getenv("MTLS_CA_CERT"), os.Getenv("MTLS_SERVER_CERT"), os.Getenv("MTLS_SERVER_KEY"))
	switch {
	case err == nil:
		ir := gin.New()
		ir.Use(gin.Logger(), gin.Recovery())
		settlementhandler.NewSettlementHandler(settlementSvc).RegisterInternalRoutes(ir)
		internalSrv := &http.Server{
			Addr:              ":" + getEnv("INTERNAL_HTTPS_PORT", "3443"),
			Handler:           ir,
			TLSConfig:         internalTLS,
			ReadHeaderTimeout: 10 * time.Second,
		}
		go func() {
			log.Printf("Settlement internal API listening on %s (mTLS)", internalSrv.Addr)
			if err := internalSrv.ListenAndServeTLS("", ""); err != nil {
				log.Fatalf("Settlement internal API failed: %v", err)
			}
		}()
	case errors.Is(err, grpcauth.ErrTLSRequired) && grpcauth.InsecureAllowed():
		log.Println("Settlement internal API disabled: no mTLS certificates (development)")
	default:
		log.Fatalf("Settlement internal API: %v", err)
	}

	go grpcserver.StartGrpcServer(payoutRepo, ":50057")

	// Graceful shutdown
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, os.Interrupt, syscall.SIGTERM)
	<-quit
	log.Println("Settlement Service shutting down...")
}

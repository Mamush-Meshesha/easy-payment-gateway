package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"github.com/gin-gonic/gin"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"

	disputeHttp "payment-gateway/dispute-service/internal/handler/http"
	"payment-gateway/dispute-service/internal/infrastructure/grpcclient"
	"payment-gateway/dispute-service/internal/infrastructure/workers"
	"payment-gateway/dispute-service/internal/repository"
	"payment-gateway/dispute-service/internal/service"
	"payment-gateway/dispute-service/migrations"
	gomigrate "payment-gateway/go-migrate"
	"payment-gateway/go-observability"
)

func main() {
	log.Println("Starting Dispute Service...")

	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		dsn = "host=localhost user=postgres password=postgres dbname=dispute_db port=5433 sslmode=disable"
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	if err != nil {
		log.Fatalf("Failed to connect to database: %v", err)
	}
	if err := observability.LimitDB(db); err != nil {
		log.Fatalf("database connections: %v", err)
	}

	sqlDB, err := db.DB()
	if err != nil {
		log.Fatalf("Failed to get database handle: %v", err)
	}
	if err := gomigrate.Apply(context.Background(), sqlDB, "dispute-service", migrations.FS); err != nil {
		log.Fatalf("Database migrations failed: %v", err)
	}

	// 2. Initialize gRPC Clients
	ledgerServiceAddr := os.Getenv("LEDGER_SERVICE_ADDR")
	if ledgerServiceAddr == "" {
		ledgerServiceAddr = "localhost:50053"
	}
	ledgerClient, err := grpcclient.NewLedgerClient(ledgerServiceAddr)
	if err != nil {
		log.Fatalf("Failed to initialize LedgerClient: %v", err)
	}

	paymentAddr, routingAddr := os.Getenv("PAYMENT_SERVICE_ADDR"), os.Getenv("ROUTING_SERVICE_ADDR")
	if paymentAddr == "" || routingAddr == "" {
		log.Fatal("PAYMENT_SERVICE_ADDR and ROUTING_SERVICE_ADDR are required")
	}
	paymentClient, err := grpcclient.NewPaymentClient(paymentAddr)
	if err != nil {
		log.Fatalf("Failed to initialize PaymentClient: %v", err)
	}
	schemeClient, err := grpcclient.NewSchemeClient(routingAddr)
	if err != nil {
		log.Fatalf("Failed to initialize SchemeClient: %v", err)
	}

	repo := repository.NewDisputeRepository(db)

	// 3. Initialize Domain Services / Orchestrators
	orchestrator := service.NewDisputeOrchestrator(repo, ledgerClient, paymentClient, schemeClient)

	// 4. Background Workers (advisory-locked for multi-replica LIVE safety)
	disputeWorker := workers.NewDisputeWorker(orchestrator)
	disputeWorker.LockDB = sqlDB
	go disputeWorker.Start(context.Background())

	handler := disputeHttp.NewDisputeHandler(orchestrator, repo)

	r := gin.Default()

	r.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})

	api := r.Group("/api/v1/disputes")
	{
		api.GET("", handler.ListDisputes)
		api.GET("/:id", handler.GetDispute)
		api.POST("/:id/evidence", handler.AddEvidence)
		api.POST("/:id/evidence/presigned-url", handler.GetPresignedEvidenceURL)
		api.POST("/:id/accept", handler.AcceptDispute)
	}

	// System endpoints (e.g. called internally by Webhook Service or Provider Service mock)
	sys := r.Group("/api/v1/system/disputes")
	{
		sys.POST("/trigger", handler.SystemTriggerDispute)
		sys.POST("/:id/resolve", handler.SystemResolveDispute)
	}

	port := os.Getenv("SERVICE_PORT")
	if port == "" {
		port = "3017"
	}

	srv := &http.Server{
		Addr:    ":" + port,
		Handler: r,
	}

	go func() {
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("listen: %s\n", err)
		}
	}()

	log.Printf("Dispute Service HTTP listening on :%s\n", port)

	// Graceful shutdown
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	log.Println("Shutting down Dispute Service...")
}

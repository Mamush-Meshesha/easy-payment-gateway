package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"

	billingHttp "payment-gateway/billing-service/internal/handler/http"
	"payment-gateway/billing-service/internal/infrastructure/grpcclient"
	"payment-gateway/billing-service/internal/repository"
	"payment-gateway/billing-service/internal/service"
	"payment-gateway/billing-service/migrations"
	gomigrate "payment-gateway/go-migrate"
	"payment-gateway/go-observability"
)

func main() {
	log.Println("Starting Billing Service...")

	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		dsn = "host=localhost user=postgres password=postgres dbname=billing_db port=5433 sslmode=disable"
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
	if err := gomigrate.Apply(context.Background(), sqlDB, "billing-service", migrations.FS); err != nil {
		log.Fatalf("Database migrations failed: %v", err)
	}

	// 2. Initialize gRPC Clients
	paymentServiceAddr := os.Getenv("PAYMENT_SERVICE_ADDR")
	if paymentServiceAddr == "" {
		paymentServiceAddr = "localhost:50059"
	}
	paymentClient, err := grpcclient.NewPaymentClient(paymentServiceAddr)
	if err != nil {
		log.Fatalf("Failed to initialize PaymentClient: %v", err)
	}

	repo := repository.NewBillingRepository(db)

	// 3. Initialize Domain Services / Orchestrators
	orchestrator := service.NewBillingOrchestrator(repo, paymentClient)

	// Start the cron worker in the background, guarded by a PostgreSQL
	// advisory lock so multi-replica LIVE deployments never double-bill.
	go func() {
		ticker := time.NewTicker(1 * time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				if _, err := gomigrate.TryWithAdvisoryLock(context.Background(), sqlDB, "job:billing:process_due_subscriptions", func(context.Context) error {
					orchestrator.ProcessDueSubscriptions()
					return nil
				}); err != nil {
					log.Printf("Billing cycle advisory lock error: %v", err)
				}
			}
		}
	}()

	kafkaBrokers := []string{"localhost:9092"}
	if os.Getenv("KAFKA_BROKERS") != "" {
		kafkaBrokers = []string{os.Getenv("KAFKA_BROKERS")}
	}
	kafkaConsumer := service.NewBillingKafkaConsumer(repo, kafkaBrokers)
	go kafkaConsumer.Start(context.Background())

	handler := billingHttp.NewBillingHandler(repo, orchestrator)

	r := gin.Default()

	r.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})

	handler.RegisterRoutes(r)

	port := os.Getenv("SERVICE_PORT")
	if port == "" {
		port = os.Getenv("PORT")
	}
	if port == "" {
		port = "3016" // billing-service port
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

	log.Printf("Billing Service HTTP listening on :%s\n", port)

	// Graceful shutdown
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	log.Println("Shutting down Billing Service...")
}

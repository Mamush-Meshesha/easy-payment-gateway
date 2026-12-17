package main

import (
	"context"
	"log"
	"net"
	"os"
	grpcauth "payment-gateway/go-grpc-auth"
	gomigrate "payment-gateway/go-migrate"
	"payment-gateway/go-observability"
	grpchandler "payment-gateway/ledger-service/internal/handler/grpc"
	"payment-gateway/ledger-service/internal/handler/http"
	"payment-gateway/ledger-service/internal/infrastructure/kafka"
	"payment-gateway/ledger-service/internal/infrastructure/router"
	"payment-gateway/ledger-service/internal/repository"
	"payment-gateway/ledger-service/internal/service"
	"payment-gateway/ledger-service/migrations"
	pb "payment-gateway/ledger-service/proto"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func main() {

	// Initialize Observability
	tp, err := observability.InitTracing("ledger-service")
	if err != nil {
		log.Fatalf("failed to initialize tracing: %v", err)
	}
	defer func() {
		if err := tp.Shutdown(context.Background()); err != nil {
			log.Printf("Error shutting down tracer provider: %v", err)
		}
	}()

	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		dsn = "host=localhost user=postgres password=postgres dbname=ledger_db port=5433 sslmode=disable"
	}

	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	if err != nil {
		log.Fatalf("failed to connect to database: %v", err)
	}
	if err := observability.LimitDB(db); err != nil {
		log.Fatalf("database connections: %v", err)
	}

	sqlDB, err := db.DB()
	if err != nil {
		log.Fatalf("failed to get database handle: %v", err)
	}
	if err := gomigrate.Apply(context.Background(), sqlDB, "ledger-service", migrations.FS); err != nil {
		log.Fatalf("database migrations failed: %v", err)
	}

	// Dependency Injection
	ledgerRepo := repository.NewLedgerRepository(db)
	ledgerService := service.NewLedgerService(ledgerRepo)
	ledgerHttpHandler := http.NewLedgerHandler(ledgerService)
	ledgerGrpcHandler := grpchandler.NewLedgerGrpcServer(ledgerService)

	grpcPort := os.Getenv("GRPC_PORT")
	if grpcPort == "" {
		grpcPort = "50053"
	}
	lis, err := net.Listen("tcp", ":"+grpcPort)
	if err != nil {
		log.Fatalf("failed to listen on gRPC port: %v", err)
	}

	// mTLS and Interceptor Setup
	grpcServer, err := grpcauth.NewServerFromEnv(grpcauth.GlobalPolicy)
	if err != nil {
		log.Fatalf("gRPC server: %v", err)
	}

	pb.RegisterLedgerServiceServer(grpcServer, ledgerGrpcHandler)

	go func() {
		log.Printf("gRPC server listening on port %s", grpcPort)
		if err := grpcServer.Serve(lis); err != nil {
			log.Fatalf("failed to serve gRPC: %v", err)
		}
	}()

	// Kafka Consumer Setup
	kafkaBrokers := []string{os.Getenv("KAFKA_BROKERS")}
	if kafkaBrokers[0] == "" {
		kafkaBrokers = []string{"localhost:9092"}
	}
	merchantEventsConsumer := kafka.NewMerchantEventsConsumer(kafkaBrokers, "merchant.events", "ledger-service-group", ledgerService)
	go merchantEventsConsumer.Start(context.Background())

	// HTTP Router Setup
	r := router.SetupRouter(ledgerHttpHandler)

	port := os.Getenv("SERVICE_PORT")
	if port == "" {
		port = os.Getenv("PORT")
	}
	if port == "" {
		port = "8085"
	}

	log.Printf("HTTP server listening on port %s", port)
	if err := r.Run(":" + port); err != nil {
		log.Fatalf("failed to run server: %v", err)
	}
}

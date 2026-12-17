package main

import (
	"context"
	"log"
	"net"
	"os"
	grpcauth "payment-gateway/go-grpc-auth"
	gomigrate "payment-gateway/go-migrate"
	"payment-gateway/go-observability"
	grpchandler "payment-gateway/provider-service/internal/handler/grpc"
	"payment-gateway/provider-service/internal/handler/http"
	"payment-gateway/provider-service/internal/infrastructure/router"
	"payment-gateway/provider-service/internal/integration"
	"payment-gateway/provider-service/internal/repository"
	"payment-gateway/provider-service/internal/service"
	"payment-gateway/provider-service/migrations"
	pb "payment-gateway/provider-service/proto"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func main() {

	// Initialize Observability
	tp, err := observability.InitTracing("provider-service")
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
		dsn = "host=localhost user=postgres password=postgres dbname=provider_db port=5433 sslmode=disable"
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
	if err := gomigrate.Apply(context.Background(), sqlDB, "provider-service", migrations.FS); err != nil {
		log.Fatalf("Failed to migrate database: %v", err)
	}

	// Dependency Injection
	providerRepo := repository.NewProviderRepository(db)
	sandboxes, err := integration.SandboxProvidersFromEnv(os.Getenv)
	if err != nil {
		log.Fatalf("Sandbox configuration invalid: %v", err)
	}
	var sandboxRows []service.CatalogEntry
	for _, sp := range sandboxes {
		sandboxRows = append(sandboxRows, service.CatalogEntry{
			Code: sp.Code, Name: "Sandbox " + sp.Country + " mobile money (TEST only)",
			Country: sp.Country, Currencies: []string{sp.Currency}, Refund: true,
		})
	}
	sandboxRows = append(sandboxRows, service.CatalogEntry{
		Code: integration.SandboxHub, Name: "Sandbox for every scheme (TEST only)",
		Currencies: integration.NewSandboxHub().Capabilities().Currencies, Refund: true,
	})
	if err := service.SeedCatalog(context.Background(), providerRepo, sandboxRows...); err != nil {
		log.Fatalf("Failed to seed provider catalog: %v", err)
	}

	// Adapters are built once from configuration. An enabled provider with
	// missing configuration stops the service instead of failing per payment.
	adapters, err := integration.RegistryFromEnv(os.Getenv)
	if err != nil {
		log.Fatalf("Provider configuration invalid: %v", err)
	}
	log.Printf("Providers enabled for LIVE payments: %v (TEST payments use the mock or a sandbox)", adapters.Enabled())
	// Asynchronous results (M-Pesa B2C payouts and reversals) are stored and read
	// back by QueryStatus.
	asyncResults := repository.NewAsyncResultStore(db)
	adapters.UseResultStore(asyncResults)
	var mpesaResults *http.MPesaResultHandler
	if secret := os.Getenv("CALLBACK_TOKEN_SECRET"); secret != "" {
		mpesaResults = http.NewMPesaResultHandler(asyncResults, secret)
	} else {
		log.Println("CALLBACK_TOKEN_SECRET not set: M-Pesa payout/reversal results are not accepted")
	}
	providerService := service.NewProviderService(providerRepo, adapters)
	providerHttpHandler := http.NewProviderHandler(providerService)
	providerGrpcHandler := grpchandler.NewProviderGrpcServer(providerService)

	grpcPort := os.Getenv("GRPC_PORT")
	if grpcPort == "" {
		grpcPort = "50055"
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

	pb.RegisterProviderServiceServer(grpcServer, providerGrpcHandler)

	go func() {
		log.Printf("gRPC server listening on port %s", grpcPort)
		if err := grpcServer.Serve(lis); err != nil {
			log.Fatalf("failed to serve gRPC: %v", err)
		}
	}()

	// HTTP Router Setup
	r := router.SetupRouter(providerHttpHandler, mpesaResults)

	port := os.Getenv("SERVICE_PORT")
	if port == "" {
		port = os.Getenv("PORT")
	}
	if port == "" {
		port = "8087" // provider service port
	}

	log.Printf("Provider service starting on port %s", port)
	if err := r.Run(":" + port); err != nil {
		log.Fatalf("Failed to start server: %v", err)
	}
}

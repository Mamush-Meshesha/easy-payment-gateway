package main

import (
	"context"
	"log"
	"net"
	"os"
	"os/signal"
	"syscall"

	"google.golang.org/grpc"
	"google.golang.org/grpc/health"
	"google.golang.org/grpc/health/grpc_health_v1"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"

	"payment-gateway/fx-service/internal/engine"
	fx_grpc "payment-gateway/fx-service/internal/handler/grpc"
	"payment-gateway/fx-service/internal/ingest"
	"payment-gateway/fx-service/internal/ledger"
	pb "payment-gateway/fx-service/proto"
	grpc_auth "payment-gateway/go-grpc-auth"
	"payment-gateway/go-observability"
)

func main() {
	log.Println("Starting FX Service...")

	caCert := os.Getenv("MTLS_CA_CERT")
	serverCert := os.Getenv("MTLS_SERVER_CERT")
	serverKey := os.Getenv("MTLS_SERVER_KEY")

	creds, err := grpc_auth.LoadServerTLSCredentials(caCert, serverCert, serverKey)
	if err != nil {
		log.Fatalf("failed to load TLS credentials: %v", err)
	}

	grpcServer := grpc.NewServer(
		grpc.Creds(creds),
		grpc.UnaryInterceptor(grpc_auth.AuthInterceptor(grpc_auth.GlobalPolicy)),
	)

	healthCheck := health.NewServer()
	grpc_health_v1.RegisterHealthServer(grpcServer, healthCheck)

	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		log.Fatal("DATABASE_URL is required but not set")
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	if err != nil {
		log.Fatalf("failed to connect to database: %v", err)
	}
	if err := observability.LimitDB(db); err != nil {
		log.Fatalf("database connections: %v", err)
	}
	if err := engine.Migrate(db); err != nil {
		log.Fatalf("failed to migrate fx tables: %v", err)
	}
	cfg, err := engine.ConfigFromEnv(os.Getenv)
	if err != nil {
		log.Fatalf("invalid FX configuration: %v", err)
	}
	log.Printf("FX max rate age %s, lock TTL %s; spreads are per corridor", cfg.MaxRateAge, cfg.LockTTL)

	log.Printf("FX needs %d fresh sources within %d bps of their median", cfg.MinSources, cfg.BandBps)
	fxEngine := engine.NewFXEngine(db, cfg)
	ledgerAddr := os.Getenv("LEDGER_SERVICE_ADDR")
	if ledgerAddr == "" {
		log.Fatal("LEDGER_SERVICE_ADDR is required: conversions are limited by the currency positions in the ledger")
	}
	ledgerClient, err := ledger.NewClient(ledgerAddr)
	if err != nil {
		log.Fatalf("failed to connect to ledger service: %v", err)
	}
	fxEngine.SetPositions(ledgerClient)

	sources, err := ingest.Load(os.Getenv("FX_SOURCES_FILE"))
	if err != nil {
		log.Fatalf("invalid FX_SOURCES_FILE: %v", err)
	}
	log.Printf("FX pulls rates from %d configured sources", len(sources))
	ingestCtx, stopIngest := context.WithCancel(context.Background())
	defer stopIngest()
	ingest.New(sources, fxEngine).Start(ingestCtx)

	fxServer := fx_grpc.NewFxGrpcServer(fxEngine)
	pb.RegisterFxServiceServer(grpcServer, fxServer)

	port := os.Getenv("SERVICE_PORT")
	if port == "" {
		port = "50067"
	}

	lis, err := net.Listen("tcp", ":"+port)
	if err != nil {
		log.Fatalf("Failed to listen: %v", err)
	}

	go func() {
		log.Printf("FX Service listening on port %s", port)
		if err := grpcServer.Serve(lis); err != nil {
			log.Fatalf("Failed to serve: %v", err)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	log.Println("FX Service shutting down...")
	healthCheck.Shutdown()
	grpcServer.GracefulStop()
}

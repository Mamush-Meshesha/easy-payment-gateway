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

	grpc_auth "payment-gateway/go-grpc-auth"
	"payment-gateway/go-observability"
	"payment-gateway/liquidity-service/internal/clients"
	"payment-gateway/liquidity-service/internal/engine"
	handler "payment-gateway/liquidity-service/internal/handler/grpc"
	pb "payment-gateway/liquidity-service/proto"
	rpb "payment-gateway/reconciliation-service/proto"
)

// required reads a setting the service cannot run without.
func required(key string) string {
	v := os.Getenv(key)
	if v == "" {
		log.Fatalf("%s is required but not set", key)
	}
	return v
}

// must stops the service when a client cannot be set up.
func must[T any](v T, err error) T {
	if err != nil {
		log.Fatalf("failed to connect: %v", err)
	}
	return v
}

func main() {
	log.Println("Starting Liquidity Service...")

	creds, err := grpc_auth.LoadServerTLSCredentials(os.Getenv("MTLS_CA_CERT"), os.Getenv("MTLS_SERVER_CERT"), os.Getenv("MTLS_SERVER_KEY"))
	if err != nil {
		log.Fatalf("failed to load TLS credentials: %v", err)
	}
	grpcServer := grpc.NewServer(grpc.Creds(creds), grpc.UnaryInterceptor(grpc_auth.AuthInterceptor(grpc_auth.GlobalPolicy)))
	healthCheck := health.NewServer()
	grpc_health_v1.RegisterHealthServer(grpcServer, healthCheck)

	db, err := gorm.Open(postgres.Open(required("DATABASE_URL")), &gorm.Config{})
	if err != nil {
		log.Fatalf("failed to connect to database: %v", err)
	}
	if err := observability.LimitDB(db); err != nil {
		log.Fatalf("database connections: %v", err)
	}
	if err := engine.Migrate(db); err != nil {
		log.Fatalf("failed to migrate the liquidity tables: %v", err)
	}
	cfg, err := engine.ConfigFromEnv(os.Getenv)
	if err != nil {
		log.Fatalf("invalid configuration: %v", err)
	}

	e := engine.New(db, cfg,
		must(clients.NewPayments(required("PAYMENT_SERVICE_ADDR"))),
		must(clients.NewNetwork(required("ROUTING_SERVICE_ADDR"))),
		must(clients.NewPartners(required("PROVIDER_SERVICE_ADDR"))),
		must(clients.NewLedger(required("LEDGER_SERVICE_ADDR"))),
	)
	if err := connectBanks(e, os.Getenv); err != nil {
		log.Fatalf("invalid bank configuration: %v", err)
	}
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	e.Start(ctx)
	pb.RegisterLiquidityServiceServer(grpcServer, handler.NewServer(e))
	rpb.RegisterMovementSourceServer(grpcServer, handler.NewMovements(e))

	port := os.Getenv("SERVICE_PORT")
	if port == "" {
		port = "50069"
	}
	lis, err := net.Listen("tcp", ":"+port)
	if err != nil {
		log.Fatalf("Failed to listen: %v", err)
	}
	go func() {
		log.Printf("Liquidity Service listening on port %s", port)
		if err := grpcServer.Serve(lis); err != nil {
			log.Fatalf("Failed to serve: %v", err)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	log.Println("Liquidity Service shutting down...")
	stop()
	healthCheck.Shutdown()
	grpcServer.GracefulStop()
}

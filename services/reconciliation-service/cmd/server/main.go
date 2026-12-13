package main

import (
	"context"
	"log"
	"net"
	"os"
	"os/signal"
	"syscall"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/health"
	"google.golang.org/grpc/health/grpc_health_v1"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	grpc_auth "payment-gateway/go-grpc-auth"
	"payment-gateway/go-observability"
	"payment-gateway/reconciliation-service/internal/clients"
	"payment-gateway/reconciliation-service/internal/engine"
	handler "payment-gateway/reconciliation-service/internal/handler/grpc"
	pb "payment-gateway/reconciliation-service/proto"
)

// maxUpload is the largest statement that can be sent.
const maxUpload = 64 << 20

// required reads a setting the service cannot run without.
func required(key string) string {
	v := os.Getenv(key)
	if v == "" {
		log.Fatalf("%s is required but not set", key)
	}
	return v
}

// duration reads an optional setting above zero.
func duration(key string, fallback time.Duration) time.Duration {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	d, err := time.ParseDuration(v)
	if err != nil || d <= 0 {
		log.Fatalf("%s must be a duration above zero", key)
	}
	return d
}

// must stops the service when a client cannot be set up.
func must[T any](v T, err error) T {
	if err != nil {
		log.Fatalf("failed to connect: %v", err)
	}
	return v
}

func main() {
	log.Println("Starting Reconciliation Service...")

	creds, err := grpc_auth.LoadServerTLSCredentials(os.Getenv("MTLS_CA_CERT"), os.Getenv("MTLS_SERVER_CERT"), os.Getenv("MTLS_SERVER_KEY"))
	if err != nil {
		log.Fatalf("failed to load TLS credentials: %v", err)
	}
	grpcServer := grpc.NewServer(grpc.Creds(creds), grpc.MaxRecvMsgSize(maxUpload), grpc.UnaryInterceptor(grpc_auth.AuthInterceptor(grpc_auth.GlobalPolicy)))
	healthCheck := health.NewServer()
	grpc_health_v1.RegisterHealthServer(grpcServer, healthCheck)

	db, err := gorm.Open(postgres.Open(required("DATABASE_URL")), &gorm.Config{Logger: logger.New(log.New(os.Stdout, "", log.LstdFlags),
		logger.Config{SlowThreshold: time.Second, LogLevel: logger.Warn, IgnoreRecordNotFoundError: true, ParameterizedQueries: true})})
	if err != nil {
		log.Fatalf("failed to connect to database: %v", err)
	}
	if err := observability.LimitDB(db); err != nil {
		log.Fatalf("database connections: %v", err)
	}
	if err := engine.Migrate(db); err != nil {
		log.Fatalf("failed to migrate the reconciliation tables: %v", err)
	}

	cfg := engine.Config{Every: duration("RECONCILIATION_EVERY", time.Minute), LateAfter: duration("RECONCILIATION_LATE_AFTER", 24*time.Hour)}
	paymentAddr := required("PAYMENT_SERVICE_ADDR")
	e := engine.New(db, cfg, []engine.Source{
		must(clients.NewSource("payments", paymentAddr)),
		must(clients.NewSource("payouts", required("SETTLEMENT_SERVICE_ADDR"))),
		must(clients.NewSource("liquidity", required("LIQUIDITY_SERVICE_ADDR"))),
	},
		must(clients.NewLedger(required("LEDGER_SERVICE_ADDR"))),
		must(clients.NewPartners(required("PROVIDER_SERVICE_ADDR"))),
		must(clients.NewPayments(paymentAddr)),
	)
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	e.Start(ctx)
	pb.RegisterReconciliationServiceServer(grpcServer, handler.NewServer(e))

	port := os.Getenv("SERVICE_PORT")
	if port == "" {
		port = "50071"
	}
	lis, err := net.Listen("tcp", ":"+port)
	if err != nil {
		log.Fatalf("Failed to listen: %v", err)
	}
	go func() {
		log.Printf("Reconciliation Service listening on port %s", port)
		if err := grpcServer.Serve(lis); err != nil {
			log.Fatalf("Failed to serve: %v", err)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	log.Println("Reconciliation Service shutting down...")
	stop()
	healthCheck.Shutdown()
	grpcServer.GracefulStop()
}

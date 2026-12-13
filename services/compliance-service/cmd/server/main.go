package main

import (
	"context"
	"log"
	"net"
	"net/http"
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

	"payment-gateway/compliance-service/internal/clients"
	"payment-gateway/compliance-service/internal/engine"
	handler "payment-gateway/compliance-service/internal/handler/grpc"
	pb "payment-gateway/compliance-service/proto"
	grpc_auth "payment-gateway/go-grpc-auth"
	"payment-gateway/go-observability"
	pii "payment-gateway/go-pii"
)

// maxUpload is the largest list that can be uploaded by hand.
const maxUpload = 64 << 20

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

// sqlLog never shows the values of a query: they may say who somebody is.
var sqlLog = logger.New(log.New(os.Stdout, "", log.LstdFlags), logger.Config{
	SlowThreshold: time.Second, LogLevel: logger.Warn, IgnoreRecordNotFoundError: true, ParameterizedQueries: true,
})

func main() {
	log.Println("Starting Compliance Service...")

	creds, err := grpc_auth.LoadServerTLSCredentials(os.Getenv("MTLS_CA_CERT"), os.Getenv("MTLS_SERVER_CERT"), os.Getenv("MTLS_SERVER_KEY"))
	if err != nil {
		log.Fatalf("failed to load TLS credentials: %v", err)
	}
	grpcServer := grpc.NewServer(grpc.Creds(creds), grpc.MaxRecvMsgSize(maxUpload), grpc.UnaryInterceptor(grpc_auth.AuthInterceptor(grpc_auth.GlobalPolicy)))
	healthCheck := health.NewServer()
	grpc_health_v1.RegisterHealthServer(grpcServer, healthCheck)

	db, err := gorm.Open(postgres.Open(required("DATABASE_URL")), &gorm.Config{Logger: sqlLog})
	if err != nil {
		log.Fatalf("failed to connect to database: %v", err)
	}
	if err := observability.LimitDB(db); err != nil {
		log.Fatalf("database connections: %v", err)
	}
	if err := engine.Migrate(db); err != nil {
		log.Fatalf("failed to migrate the compliance tables: %v", err)
	}
	cfg, err := engine.ConfigFromEnv(os.Getenv)
	if err != nil {
		log.Fatalf("invalid configuration: %v", err)
	}

	box, err := pii.New(required("PII_ENCRYPTION_KEY"), "compliance")
	if err != nil {
		log.Fatalf("PII_ENCRYPTION_KEY: %v", err)
	}

	regions, err := pii.OpenRegions(context.Background(), os.Environ(), "pgx")
	if err != nil {
		log.Fatalf("personal data regions: %v", err)
	}
	box.UseRegions(regions)

	e := engine.New(db, cfg, box,
		must(clients.NewMerchants(required("MERCHANT_SERVICE_ADDR"))),
		must(clients.NewPayments(required("PAYMENT_SERVICE_ADDR"))),
		must(clients.NewCountries(required("ROUTING_SERVICE_ADDR"))),
		clients.Web{Client: &http.Client{Timeout: 10 * time.Minute}},
	)
	// Payments are checked against the lists, so they come first.
	if err := e.Load(context.Background()); err != nil {
		log.Fatalf("failed to load the lists: %v", err)
	}
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	e.Start(ctx)
	pb.RegisterComplianceServiceServer(grpcServer, handler.NewServer(e))

	port := os.Getenv("SERVICE_PORT")
	if port == "" {
		port = "50070"
	}
	lis, err := net.Listen("tcp", ":"+port)
	if err != nil {
		log.Fatalf("Failed to listen: %v", err)
	}
	go func() {
		log.Printf("Compliance Service listening on port %s", port)
		if err := grpcServer.Serve(lis); err != nil {
			log.Fatalf("Failed to serve: %v", err)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	log.Println("Compliance Service shutting down...")
	stop()
	healthCheck.Shutdown()
	grpcServer.GracefulStop()
}

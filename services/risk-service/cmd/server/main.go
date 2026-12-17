package main

import (
	"context"
	"log"
	"net"
	"os"
	grpcauth "payment-gateway/go-grpc-auth"
	gomigrate "payment-gateway/go-migrate"
	"payment-gateway/go-observability"
	"payment-gateway/risk-service/internal/cache"
	grpchandler "payment-gateway/risk-service/internal/handler/grpc"
	"payment-gateway/risk-service/internal/handler/http"
	"payment-gateway/risk-service/internal/infrastructure/router"
	"payment-gateway/risk-service/internal/repository"
	"payment-gateway/risk-service/internal/service"
	"payment-gateway/risk-service/migrations"
	pb "payment-gateway/risk-service/proto"
	mlpb "payment-gateway/risk-service/proto/ml"

	"github.com/redis/go-redis/v9"
	"google.golang.org/grpc"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func main() {

	// Initialize Observability
	tp, err := observability.InitTracing("risk-service")
	if err != nil {
		log.Fatalf("failed to initialize tracing: %v", err)
	}
	defer func() {
		if err := tp.Shutdown(context.Background()); err != nil {
			log.Printf("Error shutting down tracer provider: %v", err)
		}
	}()

	// Database Setup
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		dsn = "host=localhost user=postgres password=postgres dbname=risk_db port=5433 sslmode=disable"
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
	if err := gomigrate.Apply(context.Background(), sqlDB, "risk-service", migrations.FS); err != nil {
		log.Fatalf("failed to run migrations: %v", err)
	}

	// Redis Setup
	redisURL := os.Getenv("REDIS_URL")
	if redisURL == "" {
		redisURL = "redis://localhost:6379"
	}
	opt, err := redis.ParseURL(redisURL)
	if err != nil {
		log.Fatalf("failed to parse redis url: %v", err)
	}
	redisClient := redis.NewClient(opt)

	// Dependency Injection
	riskRepo := repository.NewRiskRepository(db)
	velocityCache := cache.NewRedisVelocityCache(redisClient)
	ruleEvaluator := service.NewRuleEvaluator()
	riskService := service.NewRiskService(riskRepo, velocityCache, ruleEvaluator)

	riskHttpHandler := http.NewRiskHandler(riskService)
	// The ML worker is a heuristic stub (services/risk-ml-worker): off unless
	// RISK_ML_ADDR is set explicitly.
	var mlClient mlpb.RiskMLServiceClient
	if addr := os.Getenv("RISK_ML_ADDR"); addr != "" {
		mlCreds, err := grpcauth.LoadTLSCredentials(os.Getenv("MTLS_CA_CERT"), os.Getenv("MTLS_SERVER_CERT"), os.Getenv("MTLS_SERVER_KEY"))
		if err != nil {
			log.Fatalf("ML risk client credentials: %v", err)
		}
		conn, err := grpc.NewClient(addr, grpc.WithTransportCredentials(mlCreds))
		if err != nil {
			log.Fatalf("invalid RISK_ML_ADDR %q: %v", addr, err)
		}
		mlClient = mlpb.NewRiskMLServiceClient(conn)
		log.Printf("ML risk scoring enabled at %s", addr)
	} else {
		log.Println("ML risk scoring disabled (RISK_ML_ADDR not set): rules engine only")
	}
	riskGrpcHandler := grpchandler.NewRiskGrpcServer(riskService, mlClient)

	grpcPort := os.Getenv("GRPC_PORT")
	if grpcPort == "" {
		grpcPort = "50054"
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

	pb.RegisterRiskServiceServer(grpcServer, riskGrpcHandler)

	go func() {
		log.Printf("gRPC server listening on port %s", grpcPort)
		if err := grpcServer.Serve(lis); err != nil {
			log.Fatalf("failed to serve gRPC: %v", err)
		}
	}()

	// HTTP Router Setup
	r := router.SetupRouter(riskHttpHandler)
	port := os.Getenv("SERVICE_PORT")
	if port == "" {
		port = os.Getenv("PORT")
	}
	if port == "" {
		port = "8086"
	}

	log.Printf("HTTP server listening on port %s", port)
	if err := r.Run(":" + port); err != nil {
		log.Fatalf("failed to run server: %v", err)
	}
}

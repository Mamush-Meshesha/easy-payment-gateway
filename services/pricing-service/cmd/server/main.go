package main

import (
	"log"
	"net"
	"os"

	"google.golang.org/grpc/reflection"
	grpcauth "payment-gateway/go-grpc-auth"
	grpc_handler "payment-gateway/pricing-service/internal/handler/grpc"
	"payment-gateway/pricing-service/internal/infrastructure/db"
	"payment-gateway/pricing-service/internal/service"
	pb "payment-gateway/pricing-service/pb"
)

func main() {
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		dbURL = "host=localhost user=postgres password=postgres dbname=pricing_db port=5433 sslmode=disable"
	}

	repo, err := db.NewPricingRepository(dbURL)
	if err != nil {
		log.Fatalf("Failed to connect to database: %v", err)
	}

	settings := service.NewSettings(repo)
	engine := service.NewPricingEngine(repo, settings)
	handler := grpc_handler.NewPricingGrpcHandler(engine, service.NewPriceAdmin(repo), settings)

	server, err := grpcauth.NewServerFromEnv(grpcauth.GlobalPolicy)
	if err != nil {
		log.Fatalf("gRPC server: %v", err)
	}
	pb.RegisterPricingServiceServer(server, handler)
	reflection.Register(server)

	port := os.Getenv("GRPC_PORT")
	if port == "" {
		port = "50058"
	}

	listener, err := net.Listen("tcp", ":"+port)
	if err != nil {
		log.Fatalf("Failed to listen: %v", err)
	}

	log.Printf("Pricing Service gRPC listening on %s (mTLS)", port)
	if err := server.Serve(listener); err != nil {
		log.Fatalf("Failed to serve: %v", err)
	}
}

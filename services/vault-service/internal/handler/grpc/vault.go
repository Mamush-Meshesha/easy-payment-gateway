package grpc

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	authcontext "payment-gateway/go-grpc-auth"
	"payment-gateway/vault-service/internal/kms"
	pb "payment-gateway/vault-service/proto"
)

type VaultGrpcServer struct {
	pb.UnimplementedVaultServiceServer
}

func NewVaultGrpcServer() *VaultGrpcServer {
	return &VaultGrpcServer{}
}

// TokenizeCard accepts raw card data and returns a safe token
func (s *VaultGrpcServer) TokenizeCard(ctx context.Context, req *pb.TokenizeCardRequest) (*pb.TokenizeCardResponse, error) {
	rc, _ := authcontext.GetRequestContext(ctx)
	if rc == nil {
		rc, _ = authcontext.ExtractRequestContext(ctx)
	}

	if req.Pan == "" {
		return nil, status.Error(codes.InvalidArgument, "PAN is required")
	}

	// Clean PAN
	pan := strings.ReplaceAll(req.Pan, " ", "")
	pan = strings.ReplaceAll(pan, "-", "")

	if len(pan) < 13 || len(pan) > 19 {
		return nil, status.Error(codes.InvalidArgument, "invalid PAN length")
	}

	// Luhn Algorithm Validation
	if !ValidateLuhn(pan) {
		return nil, status.Error(codes.InvalidArgument, "invalid card number checksum (Luhn check failed)")
	}

	// Validate Expiry Month & Year if provided
	if req.ExpMonth != "" {
		monthVal := 0
		fmt.Sscanf(req.ExpMonth, "%d", &monthVal)
		if monthVal < 1 || monthVal > 12 {
			return nil, status.Error(codes.InvalidArgument, "invalid expiration month")
		}
	}

	// Create JSON payload to vault
	payload := map[string]string{
		"pan":       pan,
		"exp_month": req.ExpMonth,
		"exp_year":  req.ExpYear,
		"cvv":       req.Cvv,
	}
	payloadBytes, _ := json.Marshal(payload)

	// Encrypt using KMS Envelope Encryption
	encrypted, err := kms.Encrypt(string(payloadBytes))
	if err != nil {
		return nil, status.Error(codes.Internal, "failed to encrypt card data")
	}

	statelessToken := fmt.Sprintf("tok_%s.%s", uuid.New().String()[:12], encrypted)

	last4 := pan[len(pan)-4:]
	brand := determineBrand(pan)

	return &pb.TokenizeCardResponse{
		Token: statelessToken,
		Last4: last4,
		Brand: brand,
	}, nil
}

// DetokenizeCard accepts a token and returns the raw PAN.
func (s *VaultGrpcServer) DetokenizeCard(ctx context.Context, req *pb.DetokenizeCardRequest) (*pb.DetokenizeCardResponse, error) {
	rc, _ := authcontext.GetRequestContext(ctx)
	if rc == nil {
		rc, _ = authcontext.ExtractRequestContext(ctx)
	}

	if rc == nil {
		return nil, status.Error(codes.Unauthenticated, "unauthenticated or missing request context")
	}

	// STRICT AUTHORIZATION: ONLY provider-service can detokenize!
	if rc.CallerService != "provider-service" {
		return nil, status.Error(codes.PermissionDenied, "only provider-service can detokenize cards")
	}

	if req.Token == "" {
		return nil, status.Error(codes.InvalidArgument, "token is required")
	}

	parts := strings.Split(req.Token, ".")
	if len(parts) != 2 || !strings.HasPrefix(parts[0], "tok_") {
		return nil, status.Error(codes.InvalidArgument, "invalid token format")
	}

	encrypted := parts[1]
	decrypted, err := kms.Decrypt(encrypted)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, "invalid or corrupted token")
	}

	var payload map[string]string
	if err := json.Unmarshal([]byte(decrypted), &payload); err != nil {
		return nil, status.Error(codes.Internal, "failed to parse detokenized payload")
	}

	return &pb.DetokenizeCardResponse{
		Pan:      payload["pan"],
		ExpMonth: payload["exp_month"],
		ExpYear:  payload["exp_year"],
		Cvv:      payload["cvv"],
	}, nil
}

// ValidateLuhn verifies the Luhn checksum (MOD 10) of a card number
func ValidateLuhn(number string) bool {
	sum := 0
	alternate := false
	for i := len(number) - 1; i >= 0; i-- {
		n := int(number[i] - '0')
		if n < 0 || n > 9 {
			return false
		}
		if alternate {
			n *= 2
			if n > 9 {
				n -= 9
			}
		}
		sum += n
		alternate = !alternate
	}
	return (sum % 10) == 0
}

// MaskPAN returns a safe masked representation (e.g. ****-****-****-4242)
func MaskPAN(pan string) string {
	clean := strings.ReplaceAll(strings.ReplaceAll(pan, " ", ""), "-", "")
	if len(clean) < 4 {
		return "****"
	}
	return strings.Repeat("*", len(clean)-4) + clean[len(clean)-4:]
}

func determineBrand(pan string) string {
	if strings.HasPrefix(pan, "4") {
		return "visa"
	} else if strings.HasPrefix(pan, "51") || strings.HasPrefix(pan, "52") ||
		strings.HasPrefix(pan, "53") || strings.HasPrefix(pan, "54") || strings.HasPrefix(pan, "55") {
		return "mastercard"
	} else if strings.HasPrefix(pan, "34") || strings.HasPrefix(pan, "37") {
		return "amex"
	} else if strings.HasPrefix(pan, "6011") || strings.HasPrefix(pan, "65") {
		return "discover"
	} else if strings.HasPrefix(pan, "6049") || strings.HasPrefix(pan, "9") {
		return "ethswitch"
	}
	return "unknown"
}

package grpc

import (
	"context"
	"payment-gateway/risk-service/internal/domain"
	pb "payment-gateway/risk-service/proto"
	mlpb "payment-gateway/risk-service/proto/ml"
	"testing"

	"github.com/google/uuid"
	"google.golang.org/grpc"
)

// Mock RiskService. action is what the rules engine decides (default ALLOW).
type MockRiskService struct{ action domain.RiskAction }

func (m *MockRiskService) CheckRisk(ctx context.Context, req *domain.CheckRiskRequest) (*domain.CheckRiskResponse, error) {
	action := m.action
	if action == "" {
		action = domain.ActionAllow
	}
	return &domain.CheckRiskResponse{
		DecisionID: uuid.New(),
		Action:     action,
		Reason:     "rules decision",
	}, nil
}
func (m *MockRiskService) CreateRule(ctx context.Context, rule *domain.RiskRule) error { return nil }
func (m *MockRiskService) GetActiveRules(ctx context.Context) ([]domain.RiskRule, error) {
	return nil, nil
}
func (m *MockRiskService) ListRules(ctx context.Context) ([]domain.RiskRule, error) { return nil, nil }
func (m *MockRiskService) SetRuleActive(ctx context.Context, id uuid.UUID, active bool, actor string) (*domain.RiskRule, error) {
	return nil, nil
}
func (m *MockRiskService) ListDecisions(ctx context.Context, q domain.DecisionQuery) (*domain.DecisionPage, error) {
	return nil, nil
}
func (m *MockRiskService) RecordDecision(ctx context.Context, decision *domain.RiskDecision) error {
	return nil
}

// Mock ML Client
type MockMLClient struct {
	score float32
	err   error
}

func (m *MockMLClient) EvaluateFraudProbability(ctx context.Context, in *mlpb.EvaluateFraudRequest, opts ...grpc.CallOption) (*mlpb.EvaluateFraudResponse, error) {
	if m.err != nil {
		return nil, m.err
	}
	return &mlpb.EvaluateFraudResponse{
		ProbabilityScore: m.score,
	}, nil
}

func TestRiskGrpcServer_CheckRisk_MLIntegration(t *testing.T) {
	validPaymentID := uuid.New().String()
	validMerchantID := uuid.New().String()

	tests := []struct {
		name        string
		mlScore     float32
		expectedAct string
		expected3DS bool
	}{
		{"Low Risk - Allow", 0.1, "ALLOW", false},
		{"Medium Risk - Challenge 3DS2", 0.5, "CHALLENGE", true},
		{"High Risk - Block", 0.9, "BLOCK", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := &MockRiskService{}
			ml := &MockMLClient{score: tt.mlScore}
			server := &RiskGrpcServer{
				service:  svc,
				mlClient: ml,
			}

			req := &pb.CheckRiskRequest{
				PaymentId:  validPaymentID,
				MerchantId: validMerchantID,
				Amount:     50000,
				Currency:   "ETB",
			}

			res, err := server.CheckRisk(context.Background(), req)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if res.Action != tt.expectedAct {
				t.Errorf("expected action %s, got %s", tt.expectedAct, res.Action)
			}

			if res.Requires_3Ds != tt.expected3DS {
				t.Errorf("expected requires3DS=%v, got %v", tt.expected3DS, res.Requires_3Ds)
			}
		})
	}
}

// The ML score may escalate a decision but never soften one the rules made.
func TestRiskGrpcServer_MLNeverSoftensRules(t *testing.T) {
	req := &pb.CheckRiskRequest{PaymentId: uuid.New().String(), MerchantId: uuid.New().String(), Amount: 50000, Currency: "ETB"}
	for _, rules := range []domain.RiskAction{domain.ActionBlock, domain.ActionReview} {
		server := NewRiskGrpcServer(&MockRiskService{action: rules}, &MockMLClient{score: 0.5})
		res, err := server.CheckRisk(context.Background(), req)
		if err != nil {
			t.Fatal(err)
		}
		if res.Action != string(rules) {
			t.Errorf("rules said %s, ML 0.5 turned it into %s", rules, res.Action)
		}
	}

	// No ML client configured: the rules decision stands.
	res, err := NewRiskGrpcServer(&MockRiskService{}, nil).CheckRisk(context.Background(), req)
	if err != nil || res.Action != "ALLOW" {
		t.Errorf("without ML: action=%s err=%v, want ALLOW", res.Action, err)
	}
}

package grpcclient

import (
	"context"
	"fmt"
	"time"

	"google.golang.org/grpc"

	pb "payment-gateway/compliance-service/proto"
	grpcauth "payment-gateway/go-grpc-auth"
	"payment-gateway/payment-service/internal/domain"
)

type ComplianceClientImpl struct {
	client pb.ComplianceServiceClient
}

func NewComplianceClient(target string) (domain.ComplianceClient, error) {
	creds, err := grpcauth.LoadTLSCredentials(caCert, clientCert, clientKey)
	if err != nil {
		return nil, fmt.Errorf("failed to load client credentials: %w", err)
	}
	conn, err := grpc.NewClient(target, grpc.WithTransportCredentials(creds))
	if err != nil {
		return nil, err
	}
	return &ComplianceClientImpl{client: pb.NewComplianceServiceClient(conn)}, nil
}

const complianceTimeout = 5 * time.Second

func (c *ComplianceClientImpl) CheckPayment(ctx context.Context, p *domain.Payment, payer domain.PayerDetails, reviewReason string) (*domain.ComplianceAnswer, error) {
	ctx, cancel := context.WithTimeout(ctx, complianceTimeout)
	defer cancel()
	phone, err := p.PayerMsisdn.Number(ctx)
	if err != nil {
		return nil, err
	}
	req := &pb.CheckPaymentRequest{
		PaymentId: p.ID.String(), Environment: p.Environment, MerchantId: p.MerchantID.String(),
		Payer:        &pb.Person{Name: payer.Name, BirthDate: payer.BirthDate, Address: payer.Address, IdNumber: payer.IDNumber, Phone: phone},
		PayerCountry: p.PayerCountry, Amount: p.Amount, Currency: p.Currency, CrossBorder: p.IsCrossBorder,
		MerchantAmount: p.Amount, MerchantCurrency: p.Currency, ReviewReason: reviewReason,
	}
	if p.IsCrossBorder {
		req.MerchantAmount, req.MerchantCurrency = p.SettlementAmount, p.SettlementCurrency
	}
	res, err := c.client.CheckPayment(ctx, req)
	if err != nil {
		return nil, err
	}
	return &domain.ComplianceAnswer{Action: res.Action, Code: res.Code, Message: res.Message, Missing: res.Missing}, nil
}

func (c *ComplianceClientImpl) CheckLimit(ctx context.Context, r domain.LimitRequest) (*domain.LimitAnswer, error) {
	ctx, cancel := context.WithTimeout(ctx, complianceTimeout)
	defer cancel()
	res, err := c.client.CheckLimit(ctx, &pb.CheckLimitRequest{Environment: r.Environment, MerchantId: r.MerchantID.String(), MerchantAmount: r.MerchantAmount, MerchantCurrency: r.MerchantCurrency,
		PayerCountry: r.PayerCountry, Amount: r.Amount, Currency: r.Currency})
	if err != nil {
		return nil, err
	}
	if !res.Allowed && res.Message == "" {
		return nil, fmt.Errorf("compliance-service refused without a reason")
	}
	return &domain.LimitAnswer{Refused: res.Message, PayerDetails: res.PayerDetails}, nil
}

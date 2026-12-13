package service

import (
	"context"
	"errors"
	"testing"

	"payment-gateway/pricing-service/internal/domain"
)

// adminRepo records what reaches the repository; validation must stop bad
// input before it does.
type adminRepo struct {
	domain.PricingRepository
	created *domain.Price
	updates int
}

func (r *adminRepo) CreatePrice(_ context.Context, p *domain.Price, _ string) error {
	c := *p
	r.created = &c
	return nil
}

func (r *adminRepo) UpdatePrice(_ context.Context, id string, c domain.Charges, actor, _ string) (*domain.Price, error) {
	r.updates++
	return &domain.Price{ID: id, RateBps: c.RateBps, FixedFee: c.FixedFee, UpdatedBy: actor}, nil
}

const merchant = "0b5e4c5e-2a49-4c7e-9a52-6f2e2b8e1d11"

func TestCreateNormalisesScope(t *testing.T) {
	repo := &adminRepo{}
	_, err := NewPriceAdmin(repo).Create(context.Background(), domain.Price{
		MerchantID: " 0B5E4C5E-2A49-4C7E-9A52-6F2E2B8E1D11 ", Currency: "kes", PaymentMethod: "mpesa",
		RateBps: 250, FixedFee: 0, UpdatedBy: "admin-1",
	}, "launch")
	if err != nil {
		t.Fatal(err)
	}
	got := repo.created
	if got.Currency != "KES" || got.PaymentMethod != "MPESA" || got.MerchantID != merchant {
		t.Fatalf("scope not normalised: %+v", got)
	}
}

func TestCreateRejectsBadInput(t *testing.T) {
	ok := domain.Price{Currency: "ETB", RateBps: 290, FixedFee: 30, UpdatedBy: "admin-1"}
	cases := map[string]func(p *domain.Price){
		"currency":       func(p *domain.Price) { p.Currency = "BIRR" },
		"merchant":       func(p *domain.Price) { p.MerchantID = "not-a-merchant" },
		"method":         func(p *domain.Price) { p.PaymentMethod = "tele birr" },
		"negative tier":  func(p *domain.Price) { p.MinVolume = -1 },
		"rate too high":  func(p *domain.Price) { p.RateBps = 10001 },
		"negative rate":  func(p *domain.Price) { p.RateBps = -1 },
		"negative fixed": func(p *domain.Price) { p.FixedFee = -1 },
		"no admin":       func(p *domain.Price) { p.UpdatedBy = "" },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			repo := &adminRepo{}
			p := ok
			mutate(&p)
			_, err := NewPriceAdmin(repo).Create(context.Background(), p, "")
			if !errors.Is(err, domain.ErrInvalidRequest) {
				t.Fatalf("want invalid request, got %v", err)
			}
			if repo.created != nil {
				t.Fatal("invalid price reached the repository")
			}
		})
	}
}

func TestUpdateNeedsAdminAndValidCharges(t *testing.T) {
	repo := &adminRepo{}
	admin := NewPriceAdmin(repo)
	ctx := context.Background()
	if _, err := admin.Update(ctx, merchant, domain.Charges{RateBps: 300, FixedFee: 0}, "", ""); !errors.Is(err, domain.ErrInvalidRequest) {
		t.Fatalf("no actor: %v", err)
	}
	if _, err := admin.Update(ctx, merchant, domain.Charges{RateBps: 20000, FixedFee: 0}, "admin-1", ""); !errors.Is(err, domain.ErrInvalidRequest) {
		t.Fatalf("rate over 100%%: %v", err)
	}
	if _, err := admin.Update(ctx, "x", domain.Charges{RateBps: 300, FixedFee: 0}, "admin-1", ""); !errors.Is(err, domain.ErrPriceNotFound) {
		t.Fatalf("bad id: %v", err)
	}
	if repo.updates != 0 {
		t.Fatal("invalid update reached the repository")
	}
	if _, err := admin.Update(ctx, merchant, domain.Charges{RateBps: 300, FixedFee: 10}, "admin-1", "review"); err != nil || repo.updates != 1 {
		t.Fatalf("valid update: %v", err)
	}
}

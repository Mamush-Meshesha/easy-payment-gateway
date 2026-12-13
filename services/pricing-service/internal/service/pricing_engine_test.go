package service

import (
	"context"
	"errors"
	"testing"

	"payment-gateway/pricing-service/internal/domain"
)

type fakeRepo struct {
	price *domain.Price
	err   error
	got   struct {
		merchant, corridor, currency, method string
		volume                               int64
	}
}

func (f *fakeRepo) FindPrice(_ context.Context, merchantID, corridorID, currency, method string, volume int64) (*domain.Price, error) {
	f.got.merchant, f.got.corridor, f.got.currency, f.got.method, f.got.volume = merchantID, corridorID, currency, method, volume
	return f.price, f.err
}

func TestCalculateFee_IntegerMath(t *testing.T) {
	cases := []struct {
		name          string
		amount        int64
		bps, fixed    int64
		fee, merchant int64
	}{
		{"2.9% + 30 of 10000", 10000, 290, 30, 320, 9680},
		{"half rounds up: 1.5% of 100 = 1.5", 100, 150, 0, 2, 98},
		{"below half rounds down: 1.5% of 99 = 1.485", 99, 150, 0, 1, 98},
		{"fixed only", 5000, 0, 250, 250, 4750},
		{"fee capped at amount", 20, 290, 30, 20, 0},
		{"large amount, no overflow", 900_000_000_000_000, 290, 0, 26_100_000_000_000, 873_900_000_000_000},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := NewPricingEngine(&fakeRepo{price: &domain.Price{ID: "p1", RateBps: tc.bps, FixedFee: tc.fixed}}, NewSettings(&memSettings{}))
			r, err := e.CalculateFee(context.Background(), domain.CalculateFeeRequest{MerchantID: "m", Amount: tc.amount, Currency: "ETB"})
			if err != nil {
				t.Fatal(err)
			}
			if r.TotalFee != tc.fee || r.PlatformCut != tc.fee || r.MerchantCut != tc.merchant {
				t.Fatalf("fee=%d platform=%d merchant=%d, want %d/%d", r.TotalFee, r.PlatformCut, r.MerchantCut, tc.fee, tc.merchant)
			}
		})
	}
}

func TestCalculateFee_NoPriceRefuses(t *testing.T) {
	e := NewPricingEngine(&fakeRepo{}, NewSettings(&memSettings{}))
	_, err := e.CalculateFee(context.Background(), domain.CalculateFeeRequest{MerchantID: "m", Amount: 1000, Currency: "XOF"})
	if !errors.Is(err, domain.ErrNoPrice) {
		t.Fatalf("err = %v, want ErrNoPrice (no default fee)", err)
	}
}

func TestCalculateFee_PassesScopeAndVolume(t *testing.T) {
	repo := &fakeRepo{price: &domain.Price{ID: "p1", RateBps: 100}}
	e := NewPricingEngine(repo, NewSettings(&memSettings{}))
	_, err := e.CalculateFee(context.Background(), domain.CalculateFeeRequest{
		MerchantID: "m1", Amount: 1000, Currency: " kes ", PaymentMethod: "mpesa", RollingVolume: 5_000_000,
	})
	if err != nil {
		t.Fatal(err)
	}
	if repo.got.merchant != "m1" || repo.got.currency != "KES" || repo.got.method != "MPESA" || repo.got.volume != 5_000_000 {
		t.Fatalf("lookup = %+v", repo.got)
	}
}

func TestCalculateFee_InvalidRequests(t *testing.T) {
	e := NewPricingEngine(&fakeRepo{price: &domain.Price{}}, NewSettings(&memSettings{}))
	for _, req := range []domain.CalculateFeeRequest{
		{Amount: 0, Currency: "ETB"},
		{Amount: -5, Currency: "ETB"},
		{Amount: 100, Currency: "ET"},
		{Amount: 100, Currency: "ETB", RollingVolume: -1},
	} {
		if _, err := e.CalculateFee(context.Background(), req); !errors.Is(err, domain.ErrInvalidRequest) {
			t.Errorf("%+v: err = %v, want ErrInvalidRequest", req, err)
		}
	}
}

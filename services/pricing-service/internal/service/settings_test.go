package service

import (
	"context"
	"errors"
	"testing"

	"payment-gateway/pricing-service/internal/domain"
)

type memSettings struct{ rows []domain.Setting }

func (m *memSettings) Current(_ context.Context, kind string) ([]domain.Setting, error) {
	newest := map[string]int{}
	for i, r := range m.rows {
		if r.Kind == kind {
			newest[r.Key] = i
		}
	}
	var out []domain.Setting
	for i, r := range m.rows {
		if n, ok := newest[r.Key]; ok && n == i && r.Kind == kind && !r.Removed {
			out = append(out, r)
		}
	}
	return out, nil
}

func (m *memSettings) Save(_ context.Context, s *domain.Setting) error {
	m.rows = append(m.rows, *s)
	return nil
}

func (m *memSettings) History(context.Context, string, int) ([]domain.Setting, error) {
	return m.rows, nil
}

const corridor = "1b5e4c5e-2a49-4c7e-9a52-6f2e2b8e1d22"

func settingsWith(t *testing.T, values ...domain.SettingValue) *Settings {
	t.Helper()
	s := NewSettings(&memSettings{})
	for _, v := range values {
		if _, err := s.Save(context.Background(), domain.Setting{Value: v, ActorID: "admin", Reason: "contract"}); err != nil {
			t.Fatal(err)
		}
	}
	return s
}

func TestCalculateFee_MinMaxAndTax(t *testing.T) {
	settings := settingsWith(t,
		domain.SettingValue{Tax: &domain.Tax{Country: "et", Name: "VAT", RateBps: 1500}},
		domain.SettingValue{Tax: &domain.Tax{Country: "ET", Name: "Levy", RateBps: 100}},
		domain.SettingValue{Tax: &domain.Tax{Country: "KE", Name: "VAT", RateBps: 1600}},
	)
	e := NewPricingEngine(&fakeRepo{price: &domain.Price{RateBps: 200, MinFee: 500, MaxFee: 2000}}, settings)
	for _, tc := range []struct {
		amount          int64
		country         string
		fee, tax, total int64
	}{
		{10_000, "", 500, 0, 500},       // 2% is 200, below the least fee
		{50_000, "", 1000, 0, 1000},     // between
		{500_000, "", 2000, 0, 2000},    // above the highest fee
		{50_000, "ET", 1000, 160, 1160}, // both taxes of the country, on top
		{50_000, "GH", 1000, 0, 1000},   // no tax set
		{520, "ET", 500, 20, 520},       // never more than the amount
	} {
		r, err := e.CalculateFee(context.Background(), domain.CalculateFeeRequest{Amount: tc.amount, Currency: "ETB", TaxCountry: tc.country})
		if err != nil || r.PlatformCut != tc.fee || r.Tax != tc.tax || r.TotalFee != tc.total || r.MerchantCut != tc.amount-tc.total {
			t.Errorf("%d %s: %+v %v, want fee %d tax %d", tc.amount, tc.country, r, err, tc.fee, tc.tax)
		}
	}
}

func TestEstimateCosts(t *testing.T) {
	s := settingsWith(t,
		domain.SettingValue{Cost: &domain.Cost{Leg: "collection", Partner: "telebirr", Currency: "etb", RateBps: 100, FixedFee: 5}},
		domain.SettingValue{Cost: &domain.Cost{Leg: "SETTLEMENT", Partner: "PAPSS", Currency: "ETB", MessageFee: 1000, PaymentsPerMessage: 300}},
		domain.SettingValue{Cost: &domain.Cost{Leg: "SETTLEMENT", Partner: "BANK", Currency: "ETB", MessageFee: 9000}},
	)
	got, err := s.EstimateCosts(context.Background(), []domain.CostItem{
		{Leg: "COLLECTION", Partner: "TELEBIRR", Currency: "ETB", Amount: 10_000},
		{Leg: "SETTLEMENT", Partner: "papss", Currency: "ETB", Amount: 10_000},
		{Leg: "SETTLEMENT", Currency: "ETB", Amount: 10_000},
		{Leg: "PAYOUT", Partner: "MPESA", Currency: "KES", Amount: 10_000},
	})
	want := []domain.ItemCost{{Known: true, Amount: 105, Partner: "TELEBIRR"}, {Known: true, Amount: 4, Partner: "PAPSS"}, {Known: true, Amount: 9000, Partner: "BANK"}, {}}
	if err != nil || len(got) != len(want) {
		t.Fatalf("%+v %v", got, err)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("item %d: got %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestSplitRevenue_CorridorOverDefaultAndRemoval(t *testing.T) {
	line := func(party string, bps int64) domain.ShareLine { return domain.ShareLine{Party: party, Bps: bps} }
	own := domain.RevenueShare{CorridorID: corridor, Lines: []domain.ShareLine{line("et", 3333), line("LICENSEE", 1000)}}
	s := settingsWith(t,
		domain.SettingValue{Share: &own},
		domain.SettingValue{Share: &domain.RevenueShare{Lines: []domain.ShareLine{line("LICENSEE", 2000)}}},
	)
	ctx := context.Background()
	parts, err := s.SplitRevenue(ctx, corridor, 1001)
	if err != nil || len(parts) != 2 || parts[0] != (domain.PartyAmount{Party: "ET", Amount: 333}) || parts[1].Amount != 100 {
		t.Fatalf("corridor split = %+v %v", parts, err)
	}
	if parts, _ := s.SplitRevenue(ctx, "other", 1001); len(parts) != 1 || parts[0].Amount != 200 {
		t.Fatalf("default split = %+v", parts)
	}
	if _, err := s.Save(ctx, domain.Setting{Value: domain.SettingValue{Share: &own}, Removed: true, ActorID: "a", Reason: "ended"}); err != nil {
		t.Fatal(err)
	}
	if parts, _ := s.SplitRevenue(ctx, corridor, 1001); len(parts) != 1 || parts[0].Amount != 200 {
		t.Fatalf("after the end of the corridor's share = %+v, want the default", parts)
	}
}

func TestSaveSetting_Refuses(t *testing.T) {
	s := NewSettings(&memSettings{})
	for name, in := range map[string]domain.Setting{
		"no value":      {ActorID: "a", Reason: "r"},
		"no actor":      {Reason: "r", Value: domain.SettingValue{Tax: &domain.Tax{Country: "ET", Name: "VAT", RateBps: 1}}},
		"no reason":     {ActorID: "a", Value: domain.SettingValue{Tax: &domain.Tax{Country: "ET", Name: "VAT", RateBps: 1}}},
		"bad leg":       {ActorID: "a", Reason: "r", Value: domain.SettingValue{Cost: &domain.Cost{Leg: "FX", Partner: "X", Currency: "ETB"}}},
		"negative cost": {ActorID: "a", Reason: "r", Value: domain.SettingValue{Cost: &domain.Cost{Leg: "PAYOUT", Partner: "X", Currency: "ETB", FixedFee: -1}}},
		"over 100%": {ActorID: "a", Reason: "r", Value: domain.SettingValue{Share: &domain.RevenueShare{
			Lines: []domain.ShareLine{{Party: "ET", Bps: 6000}, {Party: "LICENSEE", Bps: 4001}}}}},
		"party twice": {ActorID: "a", Reason: "r", Value: domain.SettingValue{Share: &domain.RevenueShare{
			Lines: []domain.ShareLine{{Party: "ET", Bps: 60}, {Party: "et", Bps: 40}}}}},
	} {
		if _, err := s.Save(context.Background(), in); !errors.Is(err, domain.ErrInvalidRequest) {
			t.Errorf("%s: err = %v, want ErrInvalidRequest", name, err)
		}
	}
}

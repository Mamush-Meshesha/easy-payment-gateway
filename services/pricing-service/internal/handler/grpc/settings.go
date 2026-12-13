package grpc

import (
	"context"

	"payment-gateway/pricing-service/internal/domain"
	pb "payment-gateway/pricing-service/pb"
)

func settingToPB(s *domain.Setting) *pb.Setting {
	out := &pb.Setting{Id: s.ID, Removed: s.Removed, ChangedAt: s.ChangedAt.UnixMilli(), ActorId: s.ActorID, Reason: s.Reason}
	switch v := s.Value; {
	case v.Cost != nil:
		out.Value = &pb.Setting_Cost{Cost: &pb.Cost{
			Leg: v.Cost.Leg, Partner: v.Cost.Partner, Currency: v.Cost.Currency, RateBps: v.Cost.RateBps,
			FixedFee: v.Cost.FixedFee, MessageFee: v.Cost.MessageFee, PaymentsPerMessage: v.Cost.PaymentsPerMessage,
		}}
	case v.Share != nil:
		share := &pb.RevenueShare{CorridorId: v.Share.CorridorID}
		for _, l := range v.Share.Lines {
			share.Lines = append(share.Lines, &pb.ShareLine{Party: l.Party, Bps: l.Bps})
		}
		out.Value = &pb.Setting_Share{Share: share}
	case v.Tax != nil:
		out.Value = &pb.Setting_Tax{Tax: &pb.Tax{Country: v.Tax.Country, Name: v.Tax.Name, RateBps: v.Tax.RateBps}}
	}
	return out
}

func settingFromPB(s *pb.Setting) domain.Setting {
	out := domain.Setting{Removed: s.GetRemoved(), ActorID: s.GetActorId(), Reason: s.GetReason()}
	if c := s.GetCost(); c != nil {
		out.Value.Cost = &domain.Cost{
			Leg: c.Leg, Partner: c.Partner, Currency: c.Currency, RateBps: c.RateBps,
			FixedFee: c.FixedFee, MessageFee: c.MessageFee, PaymentsPerMessage: c.PaymentsPerMessage,
		}
	}
	if r := s.GetShare(); r != nil {
		out.Value.Share = &domain.RevenueShare{CorridorID: r.CorridorId}
		for _, l := range r.Lines {
			out.Value.Share.Lines = append(out.Value.Share.Lines, domain.ShareLine{Party: l.Party, Bps: l.Bps})
		}
	}
	if t := s.GetTax(); t != nil {
		out.Value.Tax = &domain.Tax{Country: t.Country, Name: t.Name, RateBps: t.RateBps}
	}
	return out
}

func (h *PricingGrpcHandler) ListSettings(ctx context.Context, req *pb.ListSettingsRequest) (*pb.ListSettingsResponse, error) {
	list, err := h.settings.List(ctx, req.Kind, req.History, int(req.Limit))
	if err != nil {
		return nil, adminError(err)
	}
	out := &pb.ListSettingsResponse{}
	for i := range list {
		out.Settings = append(out.Settings, settingToPB(&list[i]))
	}
	return out, nil
}

func (h *PricingGrpcHandler) SaveSetting(ctx context.Context, req *pb.SaveSettingRequest) (*pb.Setting, error) {
	saved, err := h.settings.Save(ctx, settingFromPB(req.GetSetting()))
	if err != nil {
		return nil, adminError(err)
	}
	return settingToPB(saved), nil
}

func (h *PricingGrpcHandler) EstimateCosts(ctx context.Context, req *pb.EstimateCostsRequest) (*pb.EstimateCostsResponse, error) {
	items := make([]domain.CostItem, 0, len(req.Items))
	for _, i := range req.Items {
		items = append(items, domain.CostItem{Leg: i.Leg, Partner: i.Partner, Currency: i.Currency, Amount: i.Amount})
	}
	costs, err := h.settings.EstimateCosts(ctx, items)
	if err != nil {
		return nil, adminError(err)
	}
	out := &pb.EstimateCostsResponse{}
	for _, c := range costs {
		out.Costs = append(out.Costs, &pb.ItemCost{Known: c.Known, Amount: c.Amount, Partner: c.Partner})
	}
	return out, nil
}

func (h *PricingGrpcHandler) SplitRevenue(ctx context.Context, req *pb.SplitRevenueRequest) (*pb.SplitRevenueResponse, error) {
	parts, err := h.settings.SplitRevenue(ctx, req.CorridorId, req.Fee)
	if err != nil {
		return nil, adminError(err)
	}
	out := &pb.SplitRevenueResponse{}
	for _, p := range parts {
		out.Parts = append(out.Parts, &pb.PartyAmount{Party: p.Party, Amount: p.Amount})
	}
	return out, nil
}

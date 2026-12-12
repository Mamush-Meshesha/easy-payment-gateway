package grpc_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/protobuf/proto"

	pb "payment-gateway/routing-service/proto"
)

func TestKpiBaselines_ValidatedPerCorridorAndBand(t *testing.T) {
	srv, st := corridorServer(t)
	st.SetClock(func() time.Time { return time.Date(2026, 12, 11, 9, 0, 0, 0, time.UTC) })
	ctx := context.Background()
	c, err := srv.UpsertCorridor(ctx, clone(keToEt))
	require.NoError(t, err)

	wire := &pb.KpiBaseline{
		CorridorId: c.Id, MinAmount: 0, MaxAmount: 1_000_000, RouteName: "Bank wire via correspondent",
		SettlementTimeMinutes: 4320, TotalCostBps: 850, Source: "Immersion week 2 survey", MeasuredOn: "2026-12-01", UpdatedBy: "admin-1",
	}
	b, err := srv.UpsertKpiBaseline(ctx, wire)
	require.NoError(t, err)
	assert.NotEmpty(t, b.Id)
	assert.Equal(t, "2026-12-11T09:00:00Z", b.UpdatedAt)

	_, err = srv.UpsertKpiBaseline(ctx, wire)
	assert.Equal(t, codes.AlreadyExists, code(err), "same corridor, band and route")

	upd := proto.Clone(wire).(*pb.KpiBaseline)
	upd.Id, upd.TotalCostBps = b.Id, 900
	got, err := srv.UpsertKpiBaseline(ctx, upd)
	require.NoError(t, err)
	assert.Equal(t, int64(900), got.TotalCostBps)

	for name, mut := range map[string]func(*pb.KpiBaseline){
		"band upside down": func(x *pb.KpiBaseline) { x.MinAmount, x.MaxAmount = 500, 100 },
		"no time":          func(x *pb.KpiBaseline) { x.SettlementTimeMinutes = 0 },
		"cost over 100%":   func(x *pb.KpiBaseline) { x.TotalCostBps = 10_001 },
		"future date":      func(x *pb.KpiBaseline) { x.MeasuredOn = "2026-12-12" },
		"bad date":         func(x *pb.KpiBaseline) { x.MeasuredOn = "01/12/2026" },
		"no admin":         func(x *pb.KpiBaseline) { x.UpdatedBy = " " },
		"no source":        func(x *pb.KpiBaseline) { x.Source = "" },
	} {
		x := proto.Clone(wire).(*pb.KpiBaseline)
		x.RouteName = "Other route"
		mut(x)
		_, err := srv.UpsertKpiBaseline(ctx, x)
		assert.Equal(t, codes.InvalidArgument, code(err), name)
	}

	unknown := proto.Clone(wire).(*pb.KpiBaseline)
	unknown.CorridorId = "00000000-0000-0000-0000-000000000001"
	_, err = srv.UpsertKpiBaseline(ctx, unknown)
	assert.Equal(t, codes.NotFound, code(err))

	list, err := srv.ListKpiBaselines(ctx, &pb.ListKpiBaselinesRequest{})
	require.NoError(t, err)
	assert.Len(t, list.Baselines, 1)

	_, err = srv.DeleteKpiBaseline(ctx, &pb.DeleteKpiBaselineRequest{Id: b.Id})
	require.NoError(t, err)
	_, err = srv.DeleteKpiBaseline(ctx, &pb.DeleteKpiBaselineRequest{Id: b.Id})
	assert.Equal(t, codes.NotFound, code(err))
}

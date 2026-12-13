package engine

import (
	"context"
	"errors"
	"fmt"
	"log"
	"slices"
	"strings"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// end is one side of a route: a country and the currency used there.
type end struct{ country, currency string }

func (a end) compare(b end) int {
	if c := strings.Compare(a.country, b.country); c != 0 {
		return c
	}
	return strings.Compare(a.currency, b.currency)
}

// route is what is settled together: both directions between a and b, or with
// gross set only a→b.
type route struct {
	a, b  end
	gross bool
}

type tally struct {
	a, b     int64 // what is left over (+) or missing (-) at each end
	payments int64
	ids      []uuid.UUID // netted now
	back     []uuid.UUID // returned since they were netted: taken back now
}

// RunNetting makes one cycle of each environment.
func (e *Engine) RunNetting(ctx context.Context) {
	for _, env := range Environments {
		if err := e.net(ctx, env); err != nil {
			log.Printf("[LIQUIDITY] %s netting: %v", env, err)
		}
	}
}

// net takes every payment into exactly one cycle. Between two countries the
// payments in both directions are set off; what one end has left over and the
// other is missing becomes one instruction.
func (e *Engine) net(ctx context.Context, env string) error {
	countries, err := e.network.Countries(ctx)
	if err != nil {
		return err
	}
	return e.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var rows []Payment
		// Returned before it was netted: no money has to move for it.
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("environment = ? AND ((netted_at IS NULL AND NOT returned) OR (netted_at IS NOT NULL AND returned AND back_netted_at IS NULL))", env).
			Order("id").Find(&rows).Error; err != nil {
			return err
		}
		routes := map[route]*tally{}
		for _, p := range rows {
			src, dst := end{p.SrcCountry, p.SrcCurrency}, end{p.DstCountry, p.DstCurrency}
			r := route{a: src, b: dst, gross: !p.Netting}
			forward := true
			if p.Netting && src.compare(dst) > 0 {
				r.a, r.b, forward = dst, src, false
			}
			t := routes[r]
			if t == nil {
				t = &tally{}
				routes[r] = t
			}
			have, need := p.SrcAmount, p.DstAmount
			if p.NettedAt != nil { // taken back
				have, need = -have, -need
				t.back = append(t.back, p.ID)
			} else {
				t.ids = append(t.ids, p.ID)
			}
			if forward {
				t.a, t.b = t.a+have, t.b-need
			} else {
				t.b, t.a = t.b+have, t.a-need
			}
			t.payments++
		}

		now := e.now().UTC()
		keys := make([]route, 0, len(routes))
		for r := range routes {
			keys = append(keys, r)
		}
		slices.SortFunc(keys, func(x, y route) int {
			if c := x.a.compare(y.a); c != 0 {
				return c
			}
			return x.b.compare(y.b)
		})
		for _, r := range keys {
			t := routes[r]
			var instruction *uuid.UUID
			from, to, out, in := r.a, r.b, t.a, -t.b
			if t.a < 0 {
				from, to, out, in = r.b, r.a, t.b, -t.a
			}
			switch {
			case out > 0 && in > 0:
				i := Instruction{
					ID: uuid.Must(uuid.NewV7()), Environment: env, FromCountry: from.country, FromCurrency: from.currency, FromAmount: out,
					ToCountry: to.country, ToCurrency: to.currency, ToAmount: in, Route: e.route(env, countries, from.country, to.country),
					Status: StatusOpen, Payments: t.payments, CreatedAt: now,
				}
				if err := tx.Create(&i).Error; err != nil {
					return err
				}
				instruction = &i.ID
				log.Printf("[LIQUIDITY] %s instruction %s by %s: %d %s from %s, %d %s to %s, for %d payments",
					env, i.ID, i.Route, out, from.currency, from.country, in, to.currency, to.country, t.payments)
			case t.a < 0 && t.b < 0:
				// The rate moved between the two directions. The pools' own minimums ask for this money.
				log.Printf("[LIQUIDITY] ALERT %s: %d %s are missing in %s and %d %s in %s after netting", env, -t.a, r.a.currency, r.a.country, -t.b, r.b.currency, r.b.country)
			}
			if err := mark(tx, t.ids, map[string]any{"netted_at": now, "instruction_id": instruction}); err != nil {
				return err
			}
			if err := mark(tx, t.back, map[string]any{"back_netted_at": now, "back_instruction_id": instruction}); err != nil {
				return err
			}
		}
		return nil
	})
}

func mark(tx *gorm.DB, ids []uuid.UUID, set map[string]any) error {
	for chunk := range slices.Chunk(ids, 500) {
		if err := tx.Model(&Payment{}).Where("id IN ?", chunk).Updates(set).Error; err != nil {
			return err
		}
	}
	return nil
}

// route picks how the money moves: PAPSS when its bank is set up and both
// countries are live on it, else the correspondent bank, else it waits for
// treasury. TEST money goes to the simulated bank, whatever the countries are.
func (e *Engine) route(env string, countries map[string]Country, from, to string) string {
	banks := e.banks[env]
	if _, ok := banks[RoutePapss]; ok && (env == Test || (countries[from].PapssLive && countries[to].PapssLive)) {
		return RoutePapss
	}
	if _, ok := banks[RouteBank]; ok {
		return RouteBank
	}
	return RouteHold
}

func (e *Engine) ListInstructions(ctx context.Context, environment, status string, limit int) ([]Instruction, error) {
	if err := validEnvironment(environment); err != nil {
		return nil, err
	}
	if limit < 1 || limit > 100 {
		return nil, fmt.Errorf("%w: limit must be 1 to 100", ErrInvalid)
	}
	q := e.db.WithContext(ctx).Where("environment = ?", environment)
	if status != "" {
		q = q.Where("status = ?", status)
	}
	var out []Instruction
	err := q.Order("id DESC").Limit(limit).Find(&out).Error
	return out, err
}

// Resolution is how an instruction ended.
type Resolution struct {
	ID           uuid.UUID
	Confirmed    bool
	Reference    string
	SoldAmount   int64
	BoughtAmount int64
	Actor        string
}

// Resolve ends an instruction on treasury's word. Confirmed, the exchange is
// booked in the ledger, which brings the platform's currency positions back.
// Rejected, its payments go into the next cycle: only for one the bank does not
// have, or has refused, because else the money could move twice.
func (e *Engine) Resolve(ctx context.Context, r Resolution) (*Instruction, error) {
	r.Reference = strings.TrimSpace(r.Reference)
	switch {
	case r.Reference == "" || len(r.Reference) > 200:
		return nil, fmt.Errorf("%w: a reference of at most 200 characters is required", ErrInvalid)
	case r.Confirmed && (r.SoldAmount <= 0 || r.BoughtAmount <= 0):
		return nil, fmt.Errorf("%w: the executed amounts are required", ErrInvalid)
	}
	var i Instruction
	err := e.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := lockInstruction(tx, &i, "id = ?", r.ID); err != nil {
			return err
		}
		switch {
		case i.Status != StatusOpen && i.Status != StatusSent:
			return ErrAlreadyResolved
		case r.Confirmed:
			return e.confirm(ctx, tx, &i, r)
		case i.Status == StatusSent:
			return ErrWithBank
		}
		now := e.now().UTC()
		i.Status, i.Reference, i.ResolvedBy, i.ResolvedAt = StatusRejected, r.Reference, r.Actor, &now
		if err := tx.Model(&Payment{}).Where("instruction_id = ?", i.ID).Updates(map[string]any{"netted_at": nil, "instruction_id": nil}).Error; err != nil {
			return err
		}
		if err := tx.Model(&Payment{}).Where("back_instruction_id = ?", i.ID).Updates(map[string]any{"back_netted_at": nil, "back_instruction_id": nil}).Error; err != nil {
			return err
		}
		return tx.Save(&i).Error
	})
	if err != nil {
		return nil, err
	}
	return &i, nil
}

func lockInstruction(tx *gorm.DB, i *Instruction, where string, arg any) error {
	err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where(where, arg).Take(i).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return ErrNotFound
	}
	return err
}

// confirm ends an instruction that was carried out, with what was really exchanged.
func (e *Engine) confirm(ctx context.Context, tx *gorm.DB, i *Instruction, r Resolution) error {
	if i.FromCurrency != i.ToCurrency { // between countries of one currency nothing is exchanged
		// Booked first, once by the instruction's ID: if saving fails, it is confirmed again.
		if err := e.ledger.RecordTrade(ctx, Trade{
			ID: i.ID, Environment: i.Environment, SoldCurrency: i.FromCurrency, SoldAmount: r.SoldAmount,
			BoughtCurrency: i.ToCurrency, BoughtAmount: r.BoughtAmount, BankReference: r.Reference,
		}); err != nil {
			return fmt.Errorf("book the exchange: %w", err)
		}
	}
	now := e.now().UTC()
	i.Status, i.SoldAmount, i.BoughtAmount = StatusConfirmed, r.SoldAmount, r.BoughtAmount
	i.Reference, i.ResolvedBy, i.ResolvedAt = r.Reference, r.Actor, &now
	return tx.Save(i).Error
}

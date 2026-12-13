package engine

import (
	"context"
	"errors"
	"fmt"
	"log"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"payment-gateway/go-iso20022"
	"payment-gateway/go-money"
)

// bankActor is who resolved an instruction that its bank's messages ended.
const bankActor = "bank"

// RunBanks sends the instructions that have a bank, and works in what the banks
// say. Every step can be repeated: a message is stored before it is sent, and
// an incoming one before it is taken away.
func (e *Engine) RunBanks(ctx context.Context) {
	for _, env := range Environments {
		if len(e.banks[env]) == 0 {
			continue
		}
		if err := e.adopt(ctx, env); err != nil {
			log.Printf("[LIQUIDITY] %s: instructions without a bank: %v", env, err)
		}
		for route, bank := range e.banks[env] {
			if err := e.write(ctx, env, route, bank); err != nil {
				log.Printf("[LIQUIDITY] %s %s: messages: %v", env, route, err)
			}
			if err := e.deliver(ctx, env, route, bank); err != nil {
				log.Printf("[LIQUIDITY] %s %s: send: %v", env, route, err)
			}
			if err := e.receive(ctx, env, route, bank); err != nil {
				log.Printf("[LIQUIDITY] %s %s: receive: %v", env, route, err)
			}
		}
	}
	e.alertLate(ctx)
}

// adopt gives instructions from before a bank was set up their route. One that a
// bank refused stays with treasury.
func (e *Engine) adopt(ctx context.Context, env string) error {
	var held []Instruction
	if err := e.db.WithContext(ctx).Where("environment = ? AND route = ? AND status = ? AND bank_status = ''", env, RouteHold, StatusOpen).Find(&held).Error; err != nil || len(held) == 0 {
		return err
	}
	countries, err := e.network.Countries(ctx)
	if err != nil {
		return err
	}
	for _, i := range held {
		route := e.route(env, countries, i.FromCountry, i.ToCountry)
		if route == RouteHold {
			continue
		}
		if err := e.db.WithContext(ctx).Model(&Instruction{}).Where("id = ? AND route = ? AND status = ? AND bank_status = ''", i.ID, RouteHold, StatusOpen).
			Update("route", route).Error; err != nil {
			return err
		}
	}
	return nil
}

// write turns the open instructions of a route into messages. From then on the
// instruction counts as sent.
func (e *Engine) write(ctx context.Context, env, route string, bank Bank) error {
	var open []Instruction
	if err := e.db.WithContext(ctx).Where("environment = ? AND route = ? AND status = ?", env, route, StatusOpen).Order("id").Find(&open).Error; err != nil || len(open) == 0 {
		return err
	}
	countries, err := e.network.Countries(ctx)
	if err != nil {
		return err
	}
	for _, i := range open {
		err := e.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			if err := lockInstruction(tx, &i, "id = ?", i.ID); err != nil {
				return err
			}
			if i.Status != StatusOpen || i.Route != route {
				return nil
			}
			from, err := e.bankAccount(tx, env, i.FromCountry, i.FromCurrency)
			if err != nil {
				return err
			}
			to, err := e.bankAccount(tx, env, i.ToCountry, i.ToCurrency)
			if err != nil {
				return err
			}
			now := e.now().UTC()
			at, err := e.next(tx, now, env, countries, end{i.FromCountry, i.FromCurrency}, end{i.ToCountry, i.ToCurrency})
			if err != nil {
				return err
			}
			if at.After(now) {
				if i.SettleAt == nil || !i.SettleAt.Equal(at) {
					log.Printf("[LIQUIDITY] %s instruction %s waits for the bank's next opening: %s", env, i.ID, at.Format(time.RFC3339))
				}
				i.SettleAt, i.SendProblem = &at, ""
				return tx.Save(&i).Error
			}
			id := uuid.Must(uuid.NewV7())
			t := iso20022.Transfer{
				// 32 characters: banks allow 35 and no dashes everywhere.
				Kind: bank.Kind, MessageID: plain(id), EndToEndID: plain(i.ID), UETR: uuid.NewString(),
				CreatedAt: now, SettleOn: bankDay(now, countries[i.FromCountry]), Amount: i.ToAmount, Currency: i.ToCurrency, // what has to arrive
				Debtor:         iso20022.Party{Name: from.Name, BIC: from.BIC, Account: from.Account, Country: i.FromCountry},
				Creditor:       iso20022.Party{Name: to.Name, BIC: to.BIC, Account: to.Account, Country: i.ToCountry},
				ClearingSystem: bank.ClearingSystem, Text: "Net settlement " + plain(i.ID),
			}
			payload, err := t.Build()
			if err != nil {
				return err
			}
			if err := tx.Create(&Message{
				ID: id, Environment: env, Route: route, Direction: Out, Name: t.MessageID + ".xml", Kind: bank.Kind,
				InstructionID: &i.ID, Payload: string(payload), CreatedAt: now,
			}).Error; err != nil {
				return err
			}
			i.Status, i.MessageID, i.SentAt, i.BankStatus, i.SendProblem, i.SettleAt = StatusSent, t.MessageID, &now, "", "", nil
			return tx.Save(&i).Error
		})
		if err != nil {
			// It stays open, for treasury or the next try. Said once per reason.
			if why := short(err.Error()); why != i.SendProblem {
				log.Printf("[LIQUIDITY] ALERT %s instruction %s cannot be sent by %s: %s", env, i.ID, route, why)
				if err := e.db.WithContext(ctx).Model(&Instruction{}).Where("id = ?", i.ID).Update("send_problem", why).Error; err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// bankDay is the date at the sending bank.
func bankDay(now time.Time, c Country) time.Time {
	if c.Zone != nil {
		now = now.In(c.Zone)
	}
	return time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
}

func plain(id uuid.UUID) string { return strings.ReplaceAll(id.String(), "-", "") }

// deliver hands over the messages that did not get through yet.
func (e *Engine) deliver(ctx context.Context, env, route string, bank Bank) error {
	var waiting []Message
	if err := e.db.WithContext(ctx).Where("environment = ? AND route = ? AND direction = ? AND done_at IS NULL", env, route, Out).
		Order("id").Find(&waiting).Error; err != nil {
		return err
	}
	for _, m := range waiting {
		if err := bank.Channel.Send(ctx, File{Name: m.Name, Data: []byte(m.Payload)}); err != nil {
			return fmt.Errorf("%s: %w", m.Name, err)
		}
		if err := e.done(e.db.WithContext(ctx), m.ID, ""); err != nil {
			return err
		}
		log.Printf("[LIQUIDITY] %s instruction %s sent by %s as %s", env, m.InstructionID, route, m.Name)
	}
	return nil
}

func (e *Engine) done(tx *gorm.DB, id uuid.UUID, note string) error {
	if len(note) > 500 {
		note = note[:500]
	}
	return tx.Model(&Message{}).Where("id = ?", id).Updates(map[string]any{"done_at": e.now().UTC(), "note": note}).Error
}

// receive stores what the bank left for us, then works it in. One that cannot be
// worked in now, e.g. because the ledger is down, is tried again; one that can
// never be is kept with the reason.
func (e *Engine) receive(ctx context.Context, env, route string, bank Bank) error {
	files, err := bank.Channel.Receive(ctx)
	if err != nil {
		return err
	}
	for _, f := range files {
		kind, _ := iso20022.Kind(f.Data)
		m := Message{
			ID: uuid.Must(uuid.NewV7()), Environment: env, Route: route, Direction: In, Name: f.Name, Kind: kind,
			Payload: strings.ToValidUTF8(string(f.Data), "?"), CreatedAt: e.now().UTC(),
		}
		if err := e.db.WithContext(ctx).Clauses(clause.OnConflict{DoNothing: true}).Create(&m).Error; err != nil {
			return err
		}
		if err := bank.Channel.Done(ctx, f.Name); err != nil {
			return err
		}
	}
	var waiting []Message
	if err := e.db.WithContext(ctx).Where("environment = ? AND route = ? AND direction = ? AND done_at IS NULL", env, route, In).
		Order("id").Find(&waiting).Error; err != nil {
		return err
	}
	for _, m := range waiting {
		err := e.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			note, err := e.workIn(ctx, tx, m)
			if err != nil {
				return err
			}
			return e.done(tx, m.ID, note)
		})
		if errors.Is(err, iso20022.ErrInvalid) {
			log.Printf("[LIQUIDITY] ALERT %s %s: message %s is not readable: %v", env, route, m.Name, err)
			err = e.done(e.db.WithContext(ctx), m.ID, err.Error())
		}
		if err != nil {
			log.Printf("[LIQUIDITY] %s %s: message %s waits: %v", env, route, m.Name, err)
		}
	}
	return nil
}

// workIn applies one message to the instructions it is about, and says why when
// it changed nothing.
func (e *Engine) workIn(ctx context.Context, tx *gorm.DB, m Message) (string, error) {
	switch m.Kind {
	case iso20022.StatusReport:
		list, err := iso20022.ParseStatus([]byte(m.Payload))
		if err != nil {
			return "", err
		}
		var notes []string
		for _, s := range list {
			note, err := e.applyStatus(ctx, tx, m, s)
			if err != nil {
				return "", err
			}
			if note != "" {
				notes = append(notes, note)
			}
		}
		return strings.Join(notes, "; "), nil
	case iso20022.Notification, iso20022.Statement:
		list, err := iso20022.ParseEntries([]byte(m.Payload))
		if err != nil {
			return "", err
		}
		matched := 0
		for _, entry := range list {
			ok, err := e.applyEntry(ctx, tx, m, entry)
			if err != nil {
				return "", err
			}
			if ok {
				matched++
			}
		}
		return fmt.Sprintf("%d of %d entries are instructions", matched, len(list)), nil
	}
	return "", fmt.Errorf("%w: kind %q", iso20022.ErrInvalid, m.Kind)
}

// find returns the instruction a message is about, locked; nil when there is
// none with the bank. A message counts only for what went through its own route.
func (e *Engine) find(tx *gorm.DB, m Message, messageID, endToEndID string) (*Instruction, error) {
	var i Instruction
	id, err := uuid.Parse(endToEndID) // also without dashes
	if err == nil {
		err = lockInstruction(tx, &i, "id = ?", id)
	} else if messageID != "" {
		err = lockInstruction(tx, &i, "message_id = ?", messageID)
	} else {
		return nil, nil
	}
	if errors.Is(err, ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if i.Environment != m.Environment || i.Route != m.Route || i.Status != StatusSent || (messageID != "" && i.MessageID != messageID) {
		return nil, nil
	}
	return &i, nil
}

func (e *Engine) applyStatus(ctx context.Context, tx *gorm.DB, m Message, s iso20022.TransferStatus) (string, error) {
	i, err := e.find(tx, m, s.MessageID, s.EndToEndID)
	if err != nil {
		return "", err
	}
	if i == nil {
		return fmt.Sprintf("%s is about nothing that is with the bank: %s %s", s.Code, s.MessageID, s.EndToEndID), nil
	}
	if i.BankStatus == iso20022.Completed && s.Code != iso20022.Rejected {
		return s.Code + " came after the end", nil // messages can arrive out of order
	}
	i.BankStatus, i.BankReason = s.Code, short(s.Reason)
	switch {
	case s.Code == iso20022.Rejected:
		return "", e.reroute(tx, i)
	case s.Done():
		i.BankStatus = iso20022.Completed
	}
	return "", e.finish(ctx, tx, i)
}

func short(s string) string {
	if len(s) > 500 {
		return s[:500]
	}
	return s
}

// applyEntry takes the executed amounts from our accounts' bookings.
func (e *Engine) applyEntry(ctx context.Context, tx *gorm.DB, m Message, entry iso20022.Entry) (bool, error) {
	if !entry.Booked || entry.EndToEndID == "" {
		return false, nil
	}
	i, err := e.find(tx, m, "", entry.EndToEndID)
	if i == nil || err != nil {
		return false, err
	}
	switch {
	case !entry.Credit && entry.Currency == i.FromCurrency:
		i.SoldAmount = entry.Amount
	case entry.Credit && entry.Currency == i.ToCurrency:
		i.BoughtAmount = entry.Amount
		i.BankStatus = iso20022.Completed // it is on our account
	default:
		log.Printf("[LIQUIDITY] ALERT instruction %s: the bank booked %d %s (credit %v), which does not fit it", i.ID, entry.Amount, entry.Currency, entry.Credit)
		return true, nil
	}
	if i.Reference == "" {
		i.Reference = entry.Reference
	}
	return true, e.finish(ctx, tx, i)
}

// finish confirms an instruction once the bank completed it and it is known what
// it cost. Until then it stays with the bank; treasury can enter what is missing.
func (e *Engine) finish(ctx context.Context, tx *gorm.DB, i *Instruction) error {
	bought := i.BoughtAmount
	if bought == 0 {
		bought = i.ToAmount // the message asked for exactly this to arrive
	}
	sold := i.SoldAmount
	if sold == 0 && i.FromCurrency == i.ToCurrency {
		sold = bought
	}
	if i.BankStatus != iso20022.Completed || sold == 0 {
		return tx.Save(i).Error
	}
	reference := i.Reference
	if reference == "" {
		reference = i.MessageID
	}
	if err := e.confirm(ctx, tx, i, Resolution{SoldAmount: sold, BoughtAmount: bought, Reference: reference, Actor: bankActor}); err != nil {
		return err
	}
	log.Printf("[LIQUIDITY] instruction %s confirmed by the bank: %d %s for %d %s", i.ID, sold, i.FromCurrency, bought, i.ToCurrency)
	return nil
}

// reroute opens an instruction the bank refused for the next route: after PAPSS
// the correspondent bank, after that treasury. It never goes back to the same
// bank by itself.
func (e *Engine) reroute(tx *gorm.DB, i *Instruction) error {
	refusedBy := i.Route
	_, hasBank := e.banks[i.Environment][RouteBank]
	if i.Route == RoutePapss && hasBank {
		i.Route = RouteBank
	} else {
		i.Route = RouteHold
	}
	log.Printf("[LIQUIDITY] ALERT %s instruction %s was refused by %s (%s): now %s", i.Environment, i.ID, refusedBy, i.BankReason, i.Route)
	i.Status, i.MessageID, i.SentAt, i.SoldAmount, i.BoughtAmount, i.Reference = StatusOpen, "", nil, 0, 0, ""
	return tx.Save(i).Error
}

// alertLate reports, once, the instructions whose bank does not come to an end.
func (e *Engine) alertLate(ctx context.Context) {
	var late []Instruction
	if err := e.db.WithContext(ctx).Where("status = ? AND sent_at < ?", StatusSent, e.now().UTC().Add(-e.cfg.AnswerWithin)).Find(&late).Error; err != nil {
		log.Printf("[LIQUIDITY] late instructions: %v", err)
		return
	}
	late = slices.DeleteFunc(late, func(i Instruction) bool { return e.late[i.ID.String()] })
	if len(late) == 0 {
		return
	}
	countries, err := e.network.Countries(ctx)
	if err != nil {
		log.Printf("[LIQUIDITY] late instructions: %v", err)
		return
	}
	now := e.now().UTC()
	for _, i := range late {
		// A closed bank is not late: the alert waits until it works again.
		at, err := e.next(e.db.WithContext(ctx), now, i.Environment, countries, end{i.FromCountry, i.FromCurrency}, end{i.ToCountry, i.ToCurrency})
		if err != nil || !at.After(now) {
			e.late[i.ID.String()] = true
			log.Printf("[LIQUIDITY] ALERT %s instruction %s is with the bank since %s without an end (last status %q)", i.Environment, i.ID, i.SentAt.Format("2006-01-02 15:04"), i.BankStatus)
		}
	}
}

// Cost is what an instruction takes from its source, for the simulated bank.
func (e *Engine) Cost(ctx context.Context, endToEndID string) (amount, currency string, err error) {
	id, err := uuid.Parse(endToEndID)
	if err != nil {
		return "", "", err
	}
	var i Instruction
	if err := e.db.WithContext(ctx).Take(&i, "id = ?", id).Error; err != nil {
		return "", "", err
	}
	amount, err = money.FormatMajor(i.FromAmount, i.FromCurrency)
	return amount, i.FromCurrency, err
}

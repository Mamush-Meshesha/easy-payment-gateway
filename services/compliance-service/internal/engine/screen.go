package engine

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"slices"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"

	"payment-gateway/compliance-service/internal/lists"
	"payment-gateway/compliance-service/internal/names"
)

// book is all enabled lists in memory, ready to search.
type book struct {
	versions map[string]int64 // list → version of its entries
	key      string           // of versions and thresholds: changes when an answer could
	lists    map[string]*List
	entries  []bookEntry
	index    *names.Index
	lowest   int // of the lists' thresholds
}

type bookEntry struct {
	list string
	hash string
	lists.Entry
}

// Load reads the lists from the database when they changed.
func (e *Engine) Load(ctx context.Context) error {
	var all []List
	if err := e.db.WithContext(ctx).Where("enabled").Order("code").Find(&all).Error; err != nil {
		return err
	}
	b := &book{versions: map[string]int64{}, lists: map[string]*List{}, index: names.NewIndex(), lowest: 100}
	var key strings.Builder
	for i := range all {
		l := &all[i]
		b.versions[l.Code], b.lists[l.Code], b.lowest = l.Version, l, min(b.lowest, l.Threshold)
		fmt.Fprintf(&key, "%s:%d:%d ", l.Code, l.Version, l.Threshold)
	}
	b.key = key.String()
	if old := e.book.Load(); old != nil && old.key == b.key {
		// The same entries; only when they were last read may differ.
		b.entries, b.index = old.entries, old.index
		e.book.Store(b)
		return nil
	}
	for _, l := range all {
		var rows []ListEntry
		if err := e.db.WithContext(ctx).Where("list_code = ? AND removed_version IS NULL", l.Code).Find(&rows).Error; err != nil {
			return err
		}
		if len(rows) != l.Entries {
			return fmt.Errorf("list %s has %d entries stored, want %d", l.Code, len(rows), l.Entries)
		}
		for _, r := range rows {
			for _, n := range r.Data.Names {
				b.index.Add(n, len(b.entries))
			}
			b.entries = append(b.entries, bookEntry{list: l.Code, hash: r.Hash, Entry: r.Data})
		}
	}
	e.book.Store(b)
	log.Printf("Compliance: %d entries of %d lists loaded", len(b.entries), len(all))
	return nil
}

// stale are the lists a LIVE payment touching the countries needs that are
// missing or too old.
func (b *book) stale(now time.Time, countries ...string) []string {
	if b == nil || len(b.lists) == 0 {
		return []string{"no list is loaded"}
	}
	var out []string
	for _, l := range b.lists {
		if l.Stale(now) && (len(l.Countries) == 0 || slices.ContainsFunc(countries, func(c string) bool { return slices.Contains(l.Countries, c) })) {
			out = append(out, l.Code)
		}
	}
	slices.Sort(out)
	return out
}

// find compares a person with every list. A birth date that differs by more
// than a year from all listed ones rules a match out.
func (b *book) find(p Person) []Match {
	if b == nil {
		return nil
	}
	born, _ := strconv.Atoi(strings.SplitN(p.BirthDate, "-", 2)[0])
	var out []Match
	for i, score := range b.index.Find(p.Name, b.lowest) {
		n := &b.entries[i]
		l := b.lists[n.list]
		if score < l.Threshold {
			continue
		}
		if born > 0 && len(n.BirthYears) > 0 && !slices.ContainsFunc(n.BirthYears, func(y int) bool { return y >= born-1 && y <= born+1 }) {
			continue
		}
		out = append(out, Match{ListCode: n.list, Kind: l.Kind, Ref: n.Ref, Hash: n.hash, Name: shownName(p.Name, n.Names), Programme: n.Programme, Score: score, BirthYears: n.BirthYears})
	}
	slices.SortFunc(out, func(a, z Match) int {
		return cmp.Or(cmp.Compare(z.Score, a.Score), cmp.Compare(a.ListCode, z.ListCode), cmp.Compare(a.Ref, z.Ref))
	})
	return out
}

// shownName is the main name of an entry, with the other name that matched.
func shownName(asked string, all []string) string {
	query, best, at := names.Tokens(asked), -1, 0
	for i, n := range all {
		if score := names.Score(query, names.Tokens(n)); score > best {
			best, at = score, i
		}
	}
	if at == 0 {
		return all[0]
	}
	return all[0] + ", also known as " + all[at]
}

// Search is for a person at the console: no case, nothing stored.
func (e *Engine) Search(p Person) []Match { return e.book.Load().find(p) }

// identity is the keyed hash of who was screened.
func (e *Engine) identity(p Person) string {
	words := names.Tokens(p.Name)
	if len(words) == 0 {
		return ""
	}
	slices.Sort(words)
	return e.box.Hash(strings.Join(words, " ") + "|" + p.BirthDate)
}

// clearedAs is whom a clearance is for: a merchant's people for that merchant
// only; a payer for the same name and birth date in the same environment. A
// name alone clears nobody: the listed person could use it too.
func (e *Engine) clearedAs(subject, environment, merchantID string, p Person) string {
	who := e.identity(p)
	switch {
	case who == "":
		return ""
	case subject == SubjectMerchant:
		return e.box.Hash("merchant|" + merchantID + "|" + who)
	case p.BirthDate == "":
		return ""
	}
	return e.box.Hash("payer|" + environment + "|" + who)
}

// screen returns the matches nobody has ruled out yet for clearedAs.
func (e *Engine) screen(db *gorm.DB, p Person, clearedAs string) ([]Match, error) {
	found := e.book.Load().find(p)
	if len(found) == 0 || clearedAs == "" {
		return found, nil
	}
	var cleared []Clearance
	if err := db.Where("person_hash = ?", clearedAs).Find(&cleared).Error; err != nil {
		return nil, err
	}
	return slices.DeleteFunc(found, func(m Match) bool {
		return slices.ContainsFunc(cleared, func(c Clearance) bool { return c.ListCode == m.ListCode && c.EntryHash == m.Hash })
	}), nil
}

// kindOf: one sanctions match makes it a sanctions case.
func kindOf(matches []Match) string {
	if slices.ContainsFunc(matches, func(m Match) bool { return m.Kind == KindSanctions }) {
		return KindSanctions
	}
	return KindPEP
}

// seal keeps v for a person in country, where that country wants it.
func (e *Engine) seal(ctx context.Context, country string, v any) (string, error) {
	raw, err := json.Marshal(v)
	if err != nil {
		return "", err
	}
	return e.box.Keep(ctx, country, string(raw))
}

func (e *Engine) open(ctx context.Context, sealed string, v any) error {
	if sealed == "" {
		return nil // deleted at the end of its retention
	}
	raw, err := e.box.Read(ctx, sealed)
	if err != nil || raw == "" { // empty: deleted in its country
		return err
	}
	return json.Unmarshal([]byte(raw), v)
}

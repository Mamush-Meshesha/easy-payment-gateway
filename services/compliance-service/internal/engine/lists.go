package engine

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/url"
	"slices"
	"strings"
	"time"

	"gorm.io/gorm"

	"payment-gateway/compliance-service/internal/lists"
)

// maxLoss is how much smaller a list may get in one read, in percent. More
// looks like a broken file; a person has to say that it is right.
const maxLoss = 10

func (e *Engine) Lists(ctx context.Context) ([]List, error) {
	var all []List
	err := e.db.WithContext(ctx).Order("kind DESC, code").Find(&all).Error
	return all, err
}

// SaveList adds a list or changes its settings, not its entries.
func (e *Engine) SaveList(ctx context.Context, l List, actor string) (*List, error) {
	l.Name, l.URL = strings.TrimSpace(l.Name), strings.TrimSpace(l.URL)
	switch {
	case l.Code == "" || len(l.Code) > 20 || strings.ContainsFunc(l.Code, func(r rune) bool { return !(r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_') }):
		return nil, fmt.Errorf("%w: the code is 1 to 20 capital letters, digits or _", ErrInvalid)
	case l.Name == "":
		return nil, fmt.Errorf("%w: the list needs a name", ErrInvalid)
	case !oneOf(l.Kind, KindSanctions, KindPEP):
		return nil, fmt.Errorf("%w: the kind is SANCTIONS or PEP", ErrInvalid)
	case !slices.Contains(lists.Formats, l.Format):
		return nil, fmt.Errorf("%w: the format is one of %s", ErrInvalid, strings.Join(lists.Formats, ", "))
	case l.MaxAgeHours < 1:
		return nil, fmt.Errorf("%w: the highest age is at least one hour", ErrInvalid)
	case l.Threshold < 70 || l.Threshold > 100:
		return nil, fmt.Errorf("%w: the threshold is 70 to 100", ErrInvalid)
	case slices.ContainsFunc(l.Countries, func(c string) bool { return !code(c, 2) }):
		return nil, fmt.Errorf("%w: countries are two-letter codes", ErrInvalid)
	}
	if l.URL != "" {
		if u, err := url.Parse(l.URL); err != nil || u.Scheme != "https" || u.Host == "" {
			return nil, fmt.Errorf("%w: the address must start with https://", ErrInvalid)
		}
	}
	if l.Countries == nil {
		l.Countries = []string{}
	}
	err := e.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var old List
		err := tx.First(&old, "code = ?", l.Code).Error
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		l.Version, l.Entries, l.CheckedAt, l.LastError = old.Version, old.Entries, old.CheckedAt, old.LastError
		l.UpdatedBy, l.UpdatedAt = actor, e.now()
		if err := tx.Save(&l).Error; err != nil {
			return err
		}
		return logChange(tx, "list "+l.Code, l, actor, e.now())
	})
	if err != nil {
		return nil, err
	}
	return &l, e.Load(ctx)
}

// Refresh reads a list again: from its publisher, or from content. A list that
// cannot be read completely keeps its old entries and the error is shown.
func (e *Engine) Refresh(ctx context.Context, listCode, content string, acceptSmaller bool, actor string) (*List, error) {
	e.refreshMu.Lock()
	defer e.refreshMu.Unlock()
	var l List
	if err := e.db.WithContext(ctx).First(&l, "code = ?", listCode).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, fmt.Errorf("%w: list %s", ErrNotFound, listCode)
		}
		return nil, err
	}
	err := e.read(ctx, &l, content, acceptSmaller, actor)
	if err != nil {
		log.Printf("[ALERT] compliance list %s could not be read: %v", l.Code, err)
		if dbErr := e.db.WithContext(ctx).Model(&List{}).Where("code = ?", l.Code).Update("last_error", err.Error()).Error; dbErr != nil {
			return nil, dbErr
		}
		return nil, err
	}
	return &l, e.Load(ctx)
}

func (e *Engine) read(ctx context.Context, l *List, content string, acceptSmaller bool, actor string) error {
	var in io.ReadCloser = io.NopCloser(strings.NewReader(content))
	if content == "" {
		if l.URL == "" {
			return fmt.Errorf("%w: the list has no address; upload its file", ErrInvalid)
		}
		var err error
		if in, err = e.fetcher.Fetch(ctx, l.URL); err != nil {
			return err
		}
	}
	defer in.Close()
	entries, err := lists.Parse(l.Format, in)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	if !acceptSmaller && len(entries) < l.Entries*(100-maxLoss)/100 {
		return fmt.Errorf("%w: %d instead of %d", ErrShrunk, len(entries), l.Entries)
	}

	now := e.now()
	return e.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var stored []ListEntry
		if err := tx.Select("id", "hash").Where("list_code = ? AND removed_version IS NULL", l.Code).Find(&stored).Error; err != nil {
			return err
		}
		gone := make(map[string]int64, len(stored)) // hash → id, what is left is no longer listed
		for _, s := range stored {
			gone[s.Hash] = s.ID
		}
		version := l.Version + 1
		var added []ListEntry
		seen := make(map[string]bool, len(entries))
		for _, n := range entries {
			raw, err := json.Marshal(n)
			if err != nil {
				return err
			}
			sum := sha256.Sum256(raw)
			hash := hex.EncodeToString(sum[:])
			if seen[hash] {
				continue
			}
			seen[hash] = true
			if _, known := gone[hash]; known {
				delete(gone, hash)
				continue
			}
			added = append(added, ListEntry{ListCode: l.Code, Ref: n.Ref, Hash: hash, Data: n, AddedVersion: version})
		}
		if len(added)+len(gone) > 0 {
			removed := make([]int64, 0, len(gone))
			for _, id := range gone {
				removed = append(removed, id)
			}
			for part := range slices.Chunk(removed, 1000) {
				if err := tx.Model(&ListEntry{}).Where("id IN ?", part).Update("removed_version", version).Error; err != nil {
					return err
				}
			}
			if len(added) > 0 {
				if err := tx.CreateInBatches(added, 500).Error; err != nil {
					return err
				}
			}
			if err := tx.Create(&ListVersion{ListCode: l.Code, Version: version, Entries: len(seen), Added: len(added), Removed: len(removed), ActorID: actor, ReadAt: now}).Error; err != nil {
				return err
			}
			l.Version = version
			log.Printf("Compliance: list %s version %d: %d entries, %d new, %d gone", l.Code, version, len(seen), len(added), len(removed))
		}
		l.Entries, l.CheckedAt, l.LastError = len(seen), &now, ""
		return tx.Model(&List{}).Where("code = ?", l.Code).Updates(map[string]any{
			"version": l.Version, "entries": l.Entries, "checked_at": now, "last_error": "",
		}).Error
	})
}

// RefreshDue reads every list whose last read is too long ago. One that failed
// is tried again on the next run.
func (e *Engine) RefreshDue(ctx context.Context) {
	var due []List
	if err := e.db.WithContext(ctx).Where("enabled AND url <> '' AND (checked_at IS NULL OR checked_at < ?)", e.now().Add(-e.cfg.RefreshEvery)).Order("code").Find(&due).Error; err != nil {
		log.Printf("[ERROR] compliance lists: %v", err)
		return
	}
	for _, l := range due {
		ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
		_, _ = e.Refresh(ctx, l.Code, "", false, "") // kept and logged there
		cancel()
	}
}

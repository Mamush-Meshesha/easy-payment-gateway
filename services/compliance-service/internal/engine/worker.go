package engine

import (
	"context"
	"log"
	"time"
)

// Start keeps the lists fresh, screens merchants against them, applies
// decisions and deletes what is kept long enough, until ctx ends.
func (e *Engine) Start(ctx context.Context) {
	go every(ctx, time.Hour, func(ctx context.Context) {
		e.RefreshDue(ctx)
		e.CheckMerchants(ctx)
		e.Forget(ctx)
	})
	// Another instance may have read a list, or a person changed one.
	go every(ctx, time.Minute, func(ctx context.Context) {
		if err := e.Load(ctx); err != nil {
			log.Printf("[ERROR] compliance lists: %v", err)
		}
		e.LearnOutcomes(ctx)
	})
	go every(ctx, e.cfg.ApplyEvery, e.Apply)
}

func every(ctx context.Context, interval time.Duration, run func(context.Context)) {
	run(ctx)
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			run(ctx)
		}
	}
}

// Forget deletes personal data at the end of its retention. Cases and checks
// stay, without who it was about.
func (e *Engine) Forget(ctx context.Context) {
	db := e.db.WithContext(ctx)
	var rules []CountryRule
	if err := db.Find(&rules).Error; err != nil {
		log.Printf("[ERROR] compliance retention: %v", err)
		return
	}
	days := map[string]int{}
	for _, r := range rules {
		days[r.Country] = r.RetentionDays
	}
	own := []string{""} // never empty, for NOT IN
	forget := func(days int, countries string, args ...any) {
		before := e.now().AddDate(0, 0, -days)
		of := func(column string) string { return column + " " + countries }
		for _, err := range []error{
			db.Where("created_at < ?", before).Where(of("payer_country"), args...).Delete(&TravelRecord{}).Error,
			db.Model(&Case{}).Where("closed_at < ? AND sealed <> ''", before).Where(of("country"), args...).Update("sealed", "").Error,
			db.Model(&Check{}).Where("created_at < ? AND (payer <> '' OR beneficiary <> '')", before).Where(of("payer_country"), args...).
				Updates(map[string]any{"payer": "", "beneficiary": ""}).Error,
		} {
			if err != nil {
				log.Printf("[ERROR] compliance retention: %v", err)
			}
		}
	}
	for _, r := range rules {
		own = append(own, r.Country)
		forget(r.RetentionDays, "= ?", r.Country)
	}
	forget(e.cfg.RetentionDays, "NOT IN ?", own)

	for _, country := range e.box.Countries() {
		n, ok := days[country]
		if !ok {
			n = e.cfg.RetentionDays
		}
		if err := e.forgetElsewhere(ctx, country, e.now().AddDate(0, 0, -n)); err != nil {
			log.Printf("[ERROR] compliance retention: %v", err)
		}
	}
}

// forgetElsewhere deletes what a country keeps itself. A case counts from when it was
// closed, so nothing newer than the oldest case still kept is deleted.
func (e *Engine) forgetElsewhere(ctx context.Context, country string, before time.Time) error {
	var kept []Case
	if err := e.db.WithContext(ctx).Select("created_at").Where("country = ? AND sealed <> '' AND created_at < ?", country, before).
		Order("created_at").Limit(1).Find(&kept).Error; err != nil {
		return err
	}
	if len(kept) > 0 {
		before = kept[0].CreatedAt
	}
	return e.box.Forget(ctx, country, before)
}

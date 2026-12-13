package workers

import (
	"github.com/google/uuid"
	"golang.org/x/sync/errgroup"
	"gorm.io/gorm"
)

const pageSize = 50

// eachPage calls do for every row fetch finds, page by page in the order of
// their IDs. A run goes through all that wait: if it only took the oldest, those
// that cannot end yet would keep the newer ones from ever being looked at.
func eachPage(fetch func(after uuid.UUID, limit int) ([]uuid.UUID, error), do func(id uuid.UUID)) error {
	return eachPageAtOnce(1, fetch, do)
}

// eachPageAtOnce does up to atOnce rows of a page at the same time.
func eachPageAtOnce(atOnce int, fetch func(after uuid.UUID, limit int) ([]uuid.UUID, error), do func(id uuid.UUID)) error {
	after := uuid.Nil
	for {
		ids, err := fetch(after, pageSize)
		if err != nil {
			return err
		}
		var page errgroup.Group
		page.SetLimit(atOnce)
		for _, id := range ids {
			page.Go(func() error { do(id); return nil })
		}
		_ = page.Wait() // do never returns an error
		if len(ids) < pageSize || ids[len(ids)-1] == after {
			return nil // the last page, or the same page again
		}
		after = ids[len(ids)-1]
	}
}

// idsAfter is the page of a query that eachPage asks for.
func idsAfter(q *gorm.DB, after uuid.UUID, limit int) (ids []uuid.UUID, err error) {
	err = q.Where("id > ?", after).Order("id").Limit(limit).Pluck("id", &ids).Error
	return ids, err
}

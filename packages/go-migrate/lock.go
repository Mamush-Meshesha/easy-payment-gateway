package gomigrate

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
)

// TryWithAdvisoryLock acquires a non-blocking PostgreSQL session advisory lock
// on a dedicated pooled connection, runs fn while holding the lock, and releases
// the lock before returning the connection to the pool.
//
// If another replica already holds the lock for lockKey, TryWithAdvisoryLock
// returns (false, nil) without executing fn. If the holding process dies,
// PostgreSQL releases the lock automatically when the TCP session closes.
func TryWithAdvisoryLock(ctx context.Context, db *sql.DB, lockKey string, fn func(context.Context) error) (bool, error) {
	if db == nil {
		return false, errors.New("gomigrate: sql.DB is nil")
	}
	lockKey = strings.TrimSpace(lockKey)
	if lockKey == "" {
		return false, errors.New("gomigrate: advisory lock key is required")
	}

	conn, err := db.Conn(ctx)
	if err != nil {
		return false, fmt.Errorf("gomigrate: acquire conn for lock %s: %w", lockKey, err)
	}
	defer func() {
		_ = conn.Close()
	}()

	var acquired bool
	if err := conn.QueryRowContext(ctx, `SELECT pg_try_advisory_lock(hashtext($1))`, lockKey).Scan(&acquired); err != nil {
		return false, fmt.Errorf("gomigrate: try advisory lock %s: %w", lockKey, err)
	}
	if !acquired {
		return false, nil
	}

	defer func() {
		// Use a background context so unlocking still runs if ctx was cancelled mid-job.
		_, _ = conn.ExecContext(context.Background(), `SELECT pg_advisory_unlock(hashtext($1))`, lockKey)
	}()

	return true, fn(ctx)
}


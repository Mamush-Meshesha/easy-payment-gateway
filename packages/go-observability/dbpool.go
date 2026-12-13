package observability

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"strconv"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
)

// defaultDBConns is per copy of a service. Every service shares one PostgreSQL:
// copies × this must stay below its max_connections (docs/operations/capacity.md).
const defaultDBConns = 5

// LimitDB bounds the connections a service opens (DB_MAX_CONNS) and shows their
// use at /metrics. Without a limit Go opens one for every request at once, and a
// busy minute in one service locks all the others out of the database.
func LimitDB(db interface{ DB() (*sql.DB, error) }) error {
	limit := defaultDBConns
	if v := os.Getenv("DB_MAX_CONNS"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 {
			return fmt.Errorf("DB_MAX_CONNS %q must be a whole number above 0", v)
		}
		limit = n
	}
	pool, err := db.DB()
	if err != nil {
		return err
	}
	pool.SetMaxOpenConns(limit)
	pool.SetMaxIdleConns(limit) // the default of 2 closes and opens them all the time
	pool.SetConnMaxIdleTime(time.Minute)
	pool.SetConnMaxLifetime(30 * time.Minute) // so that a failover is noticed
	err = prometheus.Register(collectors.NewDBStatsCollector(pool, "postgres"))
	if errors.As(err, new(prometheus.AlreadyRegisteredError)) {
		return nil
	}
	return err
}

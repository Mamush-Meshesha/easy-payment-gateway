package observability

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"testing"
)

type noDatabase struct{ db *sql.DB }

func (noDatabase) Connect(context.Context) (driver.Conn, error) { return nil, errors.New("no database") }
func (noDatabase) Driver() driver.Driver                        { return nil }
func (n noDatabase) DB() (*sql.DB, error)                       { return n.db, nil }

func TestLimitDB(t *testing.T) {
	for value, want := range map[string]int{"": defaultDBConns, "15": 15, "0": -1, "many": -1} {
		t.Setenv("DB_MAX_CONNS", value)
		db := noDatabase{sql.OpenDB(noDatabase{})}
		err := LimitDB(db) // also the second time in one process, as in the monolith
		if got := db.db.Stats().MaxOpenConnections; (want < 0) != (err != nil) || (want > 0 && got != want) {
			t.Errorf("DB_MAX_CONNS=%q: limit %d, error %v", value, got, err)
		}
	}
}

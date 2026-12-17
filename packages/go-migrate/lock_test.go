package gomigrate

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"io"
	"strings"
	"sync"
	"testing"
)

type lockFakeState struct {
	mu    sync.Mutex
	locks map[string]bool
}

type lockFakeDriver struct{ state *lockFakeState }

func (d *lockFakeDriver) Open(string) (driver.Conn, error) {
	return &lockFakeConn{state: d.state}, nil
}

type lockFakeConn struct{ state *lockFakeState }

func (c *lockFakeConn) Prepare(string) (driver.Stmt, error) { return nil, errors.New("unused") }
func (c *lockFakeConn) Close() error                        { return nil }
func (c *lockFakeConn) Begin() (driver.Tx, error)           { return nil, errors.New("unused") }

func (c *lockFakeConn) QueryContext(_ context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	c.state.mu.Lock()
	defer c.state.mu.Unlock()
	if strings.Contains(query, "pg_try_advisory_lock") {
		key := args[0].Value.(string)
		if c.state.locks[key] {
			return &boolRows{val: false}, nil
		}
		c.state.locks[key] = true
		return &boolRows{val: true}, nil
	}
	return nil, errors.New("unexpected query")
}

func (c *lockFakeConn) ExecContext(_ context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	c.state.mu.Lock()
	defer c.state.mu.Unlock()
	if strings.Contains(query, "pg_advisory_unlock") {
		key := args[0].Value.(string)
		delete(c.state.locks, key)
		return driver.RowsAffected(1), nil
	}
	return driver.RowsAffected(0), nil
}

type boolRows struct {
	val  bool
	done bool
}

func (r *boolRows) Columns() []string { return []string{"pg_try_advisory_lock"} }
func (r *boolRows) Close() error      { return nil }
func (r *boolRows) Next(dest []driver.Value) error {
	if r.done {
		return io.EOF
	}
	dest[0] = r.val
	r.done = true
	return nil
}

func TestTryWithAdvisoryLock_PreventsConcurrentDoubleRun(t *testing.T) {
	st := &lockFakeState{locks: map[string]bool{}}
	name := "gomigrate_lock_fake"
	sql.Register(name, &lockFakeDriver{state: st})
	db, err := sql.Open(name, "")
	if err != nil {
		t.Fatalf("sql.Open: %v", err)
	}
	defer db.Close()

	entered := make(chan struct{})
	release := make(chan struct{})
	var runs int
	var mu sync.Mutex

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		ok, err := TryWithAdvisoryLock(context.Background(), db, "job:billing:cycle", func(context.Context) error {
			mu.Lock()
			runs++
			mu.Unlock()
			close(entered)
			<-release
			return nil
		})
		if err != nil || !ok {
			t.Errorf("first replica expected ok=true err=nil, got ok=%v err=%v", ok, err)
		}
	}()

	<-entered
	// Second concurrent replica must skip immediately while first holds lock.
	ok2, err := TryWithAdvisoryLock(context.Background(), db, "job:billing:cycle", func(context.Context) error {
		mu.Lock()
		runs++
		mu.Unlock()
		return nil
	})
	if err != nil || ok2 {
		t.Fatalf("second replica expected ok=false err=nil, got ok=%v err=%v", ok2, err)
	}

	close(release)
	wg.Wait()

	// After release, next tick succeeds cleanly.
	ok3, err := TryWithAdvisoryLock(context.Background(), db, "job:billing:cycle", func(context.Context) error {
		mu.Lock()
		runs++
		mu.Unlock()
		return nil
	})
	if err != nil || !ok3 {
		t.Fatalf("third run after unlock expected ok=true err=nil, got ok=%v err=%v", ok3, err)
	}
	if runs != 2 {
		t.Fatalf("expected exactly 2 executions (1st + 3rd), got %d", runs)
	}
}


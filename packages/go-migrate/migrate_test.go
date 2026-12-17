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
	"testing/fstest"
)

func TestModeFromEnv(t *testing.T) {
	t.Setenv("DB_MIGRATE_MODE", "")
	mode, err := ModeFromEnv()
	if err != nil || mode != ModeUp {
		t.Fatalf("expected default up, got %q err=%v", mode, err)
	}

	t.Setenv("DB_MIGRATE_MODE", "VERIFY")
	mode, err = ModeFromEnv()
	if err != nil || mode != ModeVerify {
		t.Fatalf("expected verify, got %q err=%v", mode, err)
	}

	t.Setenv("DB_MIGRATE_MODE", "auto")
	if _, err := ModeFromEnv(); !errors.Is(err, ErrInvalidMode) {
		t.Fatalf("expected ErrInvalidMode for unknown mode, got %v", err)
	}
}

func TestLoadMigrations_OrderAndValidation(t *testing.T) {
	fsys := fstest.MapFS{
		"0002_add_idx.sql": &fstest.MapFile{Data: []byte("CREATE INDEX IF NOT EXISTS idx_a ON a(id);")},
		"0001_init.sql":    &fstest.MapFile{Data: []byte("CREATE TABLE IF NOT EXISTS a (id TEXT PRIMARY KEY);")},
		"README.md":        &fstest.MapFile{Data: []byte("ignored")},
	}
	migs, err := LoadMigrations(fsys)
	if err != nil {
		t.Fatalf("LoadMigrations failed: %v", err)
	}
	if len(migs) != 2 || migs[0].Version != "0001_init" || migs[1].Version != "0002_add_idx" {
		t.Fatalf("unexpected migration order: %+v", migs)
	}
	if len(migs[0].Checksum) != 64 {
		t.Fatalf("expected 64-char sha256 checksum, got %q", migs[0].Checksum)
	}

	badName := fstest.MapFS{
		"manual_fix.sql": &fstest.MapFile{Data: []byte("SELECT 1;")},
	}
	if _, err := LoadMigrations(badName); err == nil {
		t.Fatal("expected error for invalid filename")
	}

	emptyFile := fstest.MapFS{
		"0001_empty.sql": &fstest.MapFile{Data: []byte("   \n")},
	}
	if _, err := LoadMigrations(emptyFile); err == nil {
		t.Fatal("expected error for empty migration file")
	}
}

// --- Lightweight fake SQL driver for offline Up / Verify / Checksum tests ---

type fakeState struct {
	mu      sync.Mutex
	applied map[string]map[string]string // service -> version -> checksum
	execs   []string
}

type fakeDriver struct{ state *fakeState }

func (d *fakeDriver) Open(string) (driver.Conn, error) { return &fakeConn{state: d.state}, nil }

type fakeConn struct{ state *fakeState }

func (c *fakeConn) Prepare(string) (driver.Stmt, error) { return nil, errors.New("not implemented") }
func (c *fakeConn) Close() error                        { return nil }
func (c *fakeConn) Begin() (driver.Tx, error)           { return &fakeTx{}, nil }

func (c *fakeConn) ExecContext(_ context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	c.state.mu.Lock()
	defer c.state.mu.Unlock()
	q := strings.TrimSpace(query)
	if strings.HasPrefix(q, "INSERT INTO") && strings.Contains(q, "schema_migrations") {
		svc := args[0].Value.(string)
		ver := args[1].Value.(string)
		sum := args[2].Value.(string)
		if c.state.applied[svc] == nil {
			c.state.applied[svc] = map[string]string{}
		}
		c.state.applied[svc][ver] = sum
		return driver.RowsAffected(1), nil
	}
	c.state.execs = append(c.state.execs, q)
	return driver.RowsAffected(0), nil
}

func (c *fakeConn) QueryContext(_ context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	c.state.mu.Lock()
	defer c.state.mu.Unlock()
	if strings.Contains(query, "FROM") && strings.Contains(query, "schema_migrations") {
		svc := args[0].Value.(string)
		var rows [][]driver.Value
		for ver, sum := range c.state.applied[svc] {
			rows = append(rows, []driver.Value{ver, sum})
		}
		return &fakeRows{rows: rows}, nil
	}
	return &fakeRows{}, nil
}

type fakeTx struct{}

func (t *fakeTx) Commit() error   { return nil }
func (t *fakeTx) Rollback() error { return nil }

type fakeRows struct {
	rows [][]driver.Value
	idx  int
}

func (r *fakeRows) Columns() []string { return []string{"version", "checksum"} }
func (r *fakeRows) Close() error      { return nil }
func (r *fakeRows) Next(dest []driver.Value) error {
	if r.idx >= len(r.rows) {
		return io.EOF
	}
	copy(dest, r.rows[r.idx])
	r.idx++
	return nil
}

func openFakeDB(t *testing.T) (*sql.DB, *fakeState) {
	t.Helper()
	st := &fakeState{applied: map[string]map[string]string{}}
	name := "gomigrate_fake_" + strings.ReplaceAll(t.Name(), "/", "_")
	sql.Register(name, &fakeDriver{state: st})
	db, err := sql.Open(name, "")
	if err != nil {
		t.Fatalf("sql.Open: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db, st
}

func TestUpVerifyAndChecksumEnforcement(t *testing.T) {
	db, st := openFakeDB(t)
	ctx := context.Background()

	fsys := fstest.MapFS{
		"0001_initial.sql": &fstest.MapFile{Data: []byte("CREATE TABLE IF NOT EXISTS demo (id TEXT PRIMARY KEY);")},
	}

	// Verify must fail closed before Up runs.
	if err := Verify(ctx, db, "demo-service", fsys); !errors.Is(err, ErrPendingMigrations) {
		t.Fatalf("expected ErrPendingMigrations before Up, got %v", err)
	}

	// Up applies migration once.
	if err := Up(ctx, db, "demo-service", fsys); err != nil {
		t.Fatalf("Up failed: %v", err)
	}
	execsAfterFirst := len(st.execs)

	// Re-running Up is idempotent (no DDL executed again).
	if err := Up(ctx, db, "demo-service", fsys); err != nil {
		t.Fatalf("idempotent Up failed: %v", err)
	}
	// Advisory lock + CREATE TABLE IF NOT EXISTS schema_migrations run, but migration SQL does not re-run.
	for _, q := range st.execs[execsAfterFirst:] {
		if strings.Contains(q, "CREATE TABLE IF NOT EXISTS demo") {
			t.Fatalf("migration SQL unexpectedly re-executed: %s", q)
		}
	}

	// Verify now succeeds.
	if err := Verify(ctx, db, "demo-service", fsys); err != nil {
		t.Fatalf("Verify failed after Up: %v", err)
	}

	// Tampering with an already-applied migration must fail closed in both Up and Verify.
	tampered := fstest.MapFS{
		"0001_initial.sql": &fstest.MapFile{Data: []byte("CREATE TABLE IF NOT EXISTS demo (id TEXT PRIMARY KEY, extra INT);")},
	}
	if err := Up(ctx, db, "demo-service", tampered); !errors.Is(err, ErrChecksumMismatch) {
		t.Fatalf("expected ErrChecksumMismatch in Up, got %v", err)
	}
	if err := Verify(ctx, db, "demo-service", tampered); !errors.Is(err, ErrChecksumMismatch) {
		t.Fatalf("expected ErrChecksumMismatch in Verify, got %v", err)
	}
}


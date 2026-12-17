package gomigrate

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"regexp"
	"sort"
	"strings"
)

const (
	// ModeUp applies any pending versioned SQL migrations atomically under a
	// per-service PostgreSQL advisory lock.
	ModeUp = "up"
	// ModeVerify executes zero DDL and fails closed unless every embedded
	// versioned migration is already recorded in schema_migrations with a
	// matching SHA-256 checksum. Use this for multi-replica production tasks
	// after a release migration job has run ModeUp.
	ModeVerify = "verify"
)

var (
	// ErrInvalidMode is returned when DB_MIGRATE_MODE is set to an unknown value.
	ErrInvalidMode = errors.New("gomigrate: invalid DB_MIGRATE_MODE (must be 'up' or 'verify')")
	// ErrChecksumMismatch is returned when an already-applied migration file has changed.
	ErrChecksumMismatch = errors.New("gomigrate: migration checksum mismatch")
	// ErrPendingMigrations is returned in verify mode when migrations have not been applied.
	ErrPendingMigrations = errors.New("gomigrate: pending migrations require 'up' before starting")

	versionFileRe = regexp.MustCompile(`^\d{4}_[a-z0-9_]+\.sql$`)
	schemaIdentRe = regexp.MustCompile(`^[a-z_][a-z0-9_]*$`)
)

// Migration represents a single immutable versioned SQL migration file.
type Migration struct {
	Version  string
	SQL      string
	Checksum string
}

// ModeFromEnv returns the configured migration mode from DB_MIGRATE_MODE.
// When unset, it defaults to ModeUp; any unrecognized value fails closed.
func ModeFromEnv() (string, error) {
	raw := strings.TrimSpace(strings.ToLower(os.Getenv("DB_MIGRATE_MODE")))
	switch raw {
	case "", ModeUp:
		return ModeUp, nil
	case ModeVerify:
		return ModeVerify, nil
	default:
		return "", fmt.Errorf("%w: %q", ErrInvalidMode, raw)
	}
}

// LoadMigrations reads and validates all top-level *.sql files from fsys in
// ascending version order.
func LoadMigrations(fsys fs.FS) ([]Migration, error) {
	if fsys == nil {
		return nil, errors.New("gomigrate: migration filesystem is nil")
	}
	entries, err := fs.ReadDir(fsys, ".")
	if err != nil {
		return nil, fmt.Errorf("gomigrate: read migration dir: %w", err)
	}

	var names []string
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if !strings.HasSuffix(name, ".sql") {
			continue
		}
		if !versionFileRe.MatchString(name) {
			return nil, fmt.Errorf("gomigrate: invalid migration filename %q (expected NNNN_description.sql)", name)
		}
		names = append(names, name)
	}
	sort.Strings(names)
	if len(names) == 0 {
		return nil, errors.New("gomigrate: no .sql migration files found")
	}

	migrations := make([]Migration, 0, len(names))
	for _, name := range names {
		data, err := fs.ReadFile(fsys, path.Clean(name))
		if err != nil {
			return nil, fmt.Errorf("gomigrate: read %s: %w", name, err)
		}
		content := strings.TrimSpace(string(data))
		if content == "" {
			return nil, fmt.Errorf("gomigrate: migration %s is empty", name)
		}
		sum := sha256.Sum256(data)
		migrations = append(migrations, Migration{
			Version:  strings.TrimSuffix(name, ".sql"),
			SQL:      content,
			Checksum: hex.EncodeToString(sum[:]),
		})
	}
	return migrations, nil
}

// Apply runs Up or Verify according to DB_MIGRATE_MODE.
func Apply(ctx context.Context, db *sql.DB, service string, fsys fs.FS) error {
	mode, err := ModeFromEnv()
	if err != nil {
		return err
	}
	if mode == ModeVerify {
		return Verify(ctx, db, service, fsys)
	}
	return Up(ctx, db, service, fsys)
}

// ApplyInSchema ensures schema exists (in ModeUp) and runs migrations with
// search_path scoped to schema (plus public) on a single pinned connection.
func ApplyInSchema(ctx context.Context, db *sql.DB, schema, service string, fsys fs.FS) error {
	if !schemaIdentRe.MatchString(schema) {
		return fmt.Errorf("gomigrate: invalid schema name %q", schema)
	}
	mode, err := ModeFromEnv()
	if err != nil {
		return err
	}
	if mode == ModeUp {
		if _, err := db.ExecContext(ctx, fmt.Sprintf(`CREATE SCHEMA IF NOT EXISTS "%s"`, schema)); err != nil {
			return fmt.Errorf("gomigrate: create schema %s: %w", schema, err)
		}
	}
	if mode == ModeVerify {
		return VerifyWithSchema(ctx, db, schema, service, fsys)
	}
	return UpWithSchema(ctx, db, schema, service, fsys)
}

// Up applies all pending migrations for service inside a transaction guarded
// by a per-service PostgreSQL advisory lock.
func Up(ctx context.Context, db *sql.DB, service string, fsys fs.FS) error {
	return UpWithSchema(ctx, db, "", service, fsys)
}

// UpWithSchema applies pending migrations optionally scoped to a PostgreSQL schema.
func UpWithSchema(ctx context.Context, db *sql.DB, schema, service string, fsys fs.FS) error {
	if db == nil {
		return errors.New("gomigrate: sql.DB is nil")
	}
	service = strings.TrimSpace(service)
	if service == "" {
		return errors.New("gomigrate: service name is required")
	}
	if schema != "" && !schemaIdentRe.MatchString(schema) {
		return fmt.Errorf("gomigrate: invalid schema name %q", schema)
	}

	migrations, err := LoadMigrations(fsys)
	if err != nil {
		return err
	}

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("gomigrate: begin tx for %s: %w", service, err)
	}
	defer func() {
		_ = tx.Rollback()
	}()

	if schema != "" {
		if _, err := tx.ExecContext(ctx, fmt.Sprintf(`SET LOCAL search_path TO "%s", public`, schema)); err != nil {
			return fmt.Errorf("gomigrate: set search_path %s: %w", schema, err)
		}
	}

	// Serialize concurrent replicas migrating the same service.
	lockKey := "pg_migrate:" + service
	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`, lockKey); err != nil {
		return fmt.Errorf("gomigrate: acquire advisory lock for %s: %w", service, err)
	}

	tableRef := migrationTableRef(schema)
	createTableSQL := fmt.Sprintf(`
		CREATE TABLE IF NOT EXISTS %s (
			service TEXT NOT NULL,
			version TEXT NOT NULL,
			checksum TEXT NOT NULL,
			applied_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			PRIMARY KEY (service, version)
		)
	`, tableRef)
	if _, err := tx.ExecContext(ctx, createTableSQL); err != nil {
		return fmt.Errorf("gomigrate: ensure schema_migrations for %s: %w", service, err)
	}

	applied, err := loadAppliedTx(ctx, tx, tableRef, service)
	if err != nil {
		return err
	}

	for _, m := range migrations {
		if existingChecksum, ok := applied[m.Version]; ok {
			if existingChecksum != m.Checksum {
				return fmt.Errorf("%w: service=%s version=%s expected=%s got=%s",
					ErrChecksumMismatch, service, m.Version, existingChecksum, m.Checksum)
			}
			continue
		}

		if _, err := tx.ExecContext(ctx, m.SQL); err != nil {
			return fmt.Errorf("gomigrate: execute %s/%s: %w", service, m.Version, err)
		}
		insertSQL := fmt.Sprintf(`INSERT INTO %s (service, version, checksum) VALUES ($1, $2, $3)`, tableRef)
		if _, err := tx.ExecContext(ctx, insertSQL, service, m.Version, m.Checksum); err != nil {
			return fmt.Errorf("gomigrate: record %s/%s: %w", service, m.Version, err)
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("gomigrate: commit for %s: %w", service, err)
	}
	return nil
}

// Verify checks read-only that all embedded migrations for service are applied
// with matching checksums.
func Verify(ctx context.Context, db *sql.DB, service string, fsys fs.FS) error {
	return VerifyWithSchema(ctx, db, "", service, fsys)
}

// VerifyWithSchema checks read-only against an optional PostgreSQL schema.
func VerifyWithSchema(ctx context.Context, db *sql.DB, schema, service string, fsys fs.FS) error {
	if db == nil {
		return errors.New("gomigrate: sql.DB is nil")
	}
	service = strings.TrimSpace(service)
	if service == "" {
		return errors.New("gomigrate: service name is required")
	}
	if schema != "" && !schemaIdentRe.MatchString(schema) {
		return fmt.Errorf("gomigrate: invalid schema name %q", schema)
	}

	migrations, err := LoadMigrations(fsys)
	if err != nil {
		return err
	}

	tableRef := migrationTableRef(schema)
	rows, err := db.QueryContext(ctx, fmt.Sprintf(`SELECT version, checksum FROM %s WHERE service = $1`, tableRef), service)
	if err != nil {
		return fmt.Errorf("%w: service=%s query schema_migrations: %v", ErrPendingMigrations, service, err)
	}
	defer rows.Close()

	applied := make(map[string]string)
	for rows.Next() {
		var version, checksum string
		if err := rows.Scan(&version, &checksum); err != nil {
			return fmt.Errorf("gomigrate: scan schema_migrations for %s: %w", service, err)
		}
		applied[version] = checksum
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("gomigrate: iterate schema_migrations for %s: %w", service, err)
	}

	var pending []string
	for _, m := range migrations {
		existingChecksum, ok := applied[m.Version]
		if !ok {
			pending = append(pending, m.Version)
			continue
		}
		if existingChecksum != m.Checksum {
			return fmt.Errorf("%w: service=%s version=%s expected=%s got=%s",
				ErrChecksumMismatch, service, m.Version, existingChecksum, m.Checksum)
		}
	}
	if len(pending) > 0 {
		return fmt.Errorf("%w: service=%s missing=%s", ErrPendingMigrations, service, strings.Join(pending, ","))
	}
	return nil
}

func migrationTableRef(schema string) string {
	if schema == "" {
		return "schema_migrations"
	}
	return fmt.Sprintf(`"%s".schema_migrations`, schema)
}

func loadAppliedTx(ctx context.Context, tx *sql.Tx, tableRef, service string) (map[string]string, error) {
	rows, err := tx.QueryContext(ctx, fmt.Sprintf(`SELECT version, checksum FROM %s WHERE service = $1`, tableRef), service)
	if err != nil {
		return nil, fmt.Errorf("gomigrate: query applied migrations for %s: %w", service, err)
	}
	defer rows.Close()

	applied := make(map[string]string)
	for rows.Next() {
		var version, checksum string
		if err := rows.Scan(&version, &checksum); err != nil {
			return nil, fmt.Errorf("gomigrate: scan applied migrations for %s: %w", service, err)
		}
		applied[version] = checksum
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("gomigrate: rows err for %s: %w", service, err)
	}
	return applied, nil
}


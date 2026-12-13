package pii

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Some countries want personal data to stay on their soil. Their sealed values
// go to a database in the country; here only a reference is kept, which says
// nothing about the person.

// regionPrefix marks a reference: reg:v1:<country>:<id>.
const regionPrefix = "reg:v1:"

// regionEnv names the databases: PII_REGION_KE=postgresql://...
const regionEnv = "PII_REGION_"

// regionTimeout bounds a call to another country.
const regionTimeout = 10 * time.Second

const regionTable = `CREATE TABLE IF NOT EXISTS pii_values (
	id varchar(64) PRIMARY KEY, purpose varchar(40) NOT NULL, sealed text NOT NULL, kept_at timestamp NOT NULL)`

// Regions are the databases of the countries that have one.
type Regions map[string]*sql.DB

// OpenRegions opens the databases named in environ (os.Environ()) and makes
// their table.
func OpenRegions(ctx context.Context, environ []string, driver string) (Regions, error) {
	out := Regions{}
	for _, v := range environ {
		name, dsn, _ := strings.Cut(v, "=")
		country, ok := strings.CutPrefix(name, regionEnv)
		if !ok || dsn == "" {
			continue
		}
		if len(country) != 2 || strings.ToUpper(country) != country {
			return nil, fmt.Errorf("%s: name a country, e.g. %sKE", name, regionEnv)
		}
		db, err := sql.Open(driver, dsn)
		if err != nil {
			return nil, fmt.Errorf("%s cannot be opened", name) // the cause may repeat the password
		}
		ctx, cancel := context.WithTimeout(ctx, regionTimeout)
		_, err = db.ExecContext(ctx, regionTable)
		cancel()
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		out[country] = db
	}
	return out, nil
}

// UseRegions keeps the values of these countries there.
func (b *Box) UseRegions(r Regions) { b.regions = r }

// Elsewhere says whether the country's values are kept in its own database.
func (b *Box) Elsewhere(country string) bool { return b.regions[country] != nil }

// Reference says whether v points to a value in another database.
func Reference(v string) bool { return strings.HasPrefix(v, regionPrefix) }

// Keep seals v for a person in country and returns what to store: the sealed
// value, or a reference when the country has a database of its own. Keeping a value
// again gives the same reference and starts its time anew.
func (b *Box) Keep(ctx context.Context, country, v string) (string, error) {
	sealed, err := b.Seal(v)
	db := b.regions[country]
	if err != nil || v == "" || db == nil {
		return sealed, err
	}
	ctx, cancel := context.WithTimeout(ctx, regionTimeout)
	defer cancel()
	id := b.Hash(country + ":" + v)
	if _, err := db.ExecContext(ctx, `INSERT INTO pii_values (id, purpose, sealed, kept_at) VALUES ($1, $2, $3, $4)
		ON CONFLICT (id) DO UPDATE SET kept_at = excluded.kept_at`, id, b.purpose, sealed, time.Now().UTC()); err != nil {
		return "", fmt.Errorf("personal data of %s cannot be stored: %w", country, err)
	}
	return regionPrefix + country + ":" + id, nil
}

// Read opens what Keep returned. A value that was deleted in its country is empty.
func (b *Box) Read(ctx context.Context, stored string) (string, error) {
	if !Reference(stored) {
		return b.Open(stored)
	}
	country, id, _ := strings.Cut(strings.TrimPrefix(stored, regionPrefix), ":")
	db := b.regions[country]
	if db == nil {
		return "", fmt.Errorf("%w: the database of %s is not configured", ErrSealed, country)
	}
	ctx, cancel := context.WithTimeout(ctx, regionTimeout)
	defer cancel()
	var sealed string
	err := db.QueryRowContext(ctx, "SELECT sealed FROM pii_values WHERE id = $1", id).Scan(&sealed)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("personal data of %s cannot be read: %w", country, err)
	}
	return b.Open(sealed)
}

// Forget deletes the values of a country that were last kept before then.
func (b *Box) Forget(ctx context.Context, country string, before time.Time) error {
	db := b.regions[country]
	if db == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, regionTimeout)
	defer cancel()
	_, err := db.ExecContext(ctx, "DELETE FROM pii_values WHERE purpose = $1 AND kept_at < $2", b.purpose, before.UTC())
	return err
}

// Countries are those with a database of their own.
func (b *Box) Countries() []string {
	out := make([]string, 0, len(b.regions))
	for c := range b.regions {
		out = append(out, c)
	}
	return out
}

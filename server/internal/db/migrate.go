// Package db holds the database migrations and the code that applies them.
package db

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"embed"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"regexp"
	"sort"
	"strings"
)

// Migrations are the schema changes, applied in file-name order.
//
//go:embed migrations/*.sql
var embedded embed.FS

// Migrations is the real migration set, rooted at the migrations folder.
var Migrations = mustSub(embedded, "migrations")

func mustSub(f embed.FS, dir string) fs.FS {
	s, err := fs.Sub(f, dir)
	if err != nil {
		panic(err) // the folder is embedded at build time; failure is a build fault
	}
	return s
}

var migrationName = regexp.MustCompile(`^[0-9]{4}_[a-z0-9_]+\.sql$`)

type migration struct {
	version, sql, sha string
}

func load(fsys fs.FS) ([]migration, error) {
	entries, err := fs.ReadDir(fsys, ".")
	if err != nil {
		return nil, fmt.Errorf("read migrations: %w", err)
	}
	var ms []migration
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".sql") {
			continue
		}
		if !migrationName.MatchString(name) {
			return nil, fmt.Errorf("migration %q: name must be NNNN_lower_case.sql", name)
		}
		body, err := fs.ReadFile(fsys, name)
		if err != nil {
			return nil, fmt.Errorf("read migration %s: %w", name, err)
		}
		// fs.ReadDir sorts by name, so a repeated number is always next to its twin.
		if len(ms) > 0 && ms[len(ms)-1].version[:4] == name[:4] {
			return nil, fmt.Errorf("migration %q: number %s is used twice", name, name[:4])
		}
		sum := sha256.Sum256(body)
		ms = append(ms, migration{strings.TrimSuffix(name, ".sql"), string(body), hex.EncodeToString(sum[:])})
	}
	sort.Slice(ms, func(i, j int) bool { return ms[i].version < ms[j].version })
	return ms, nil
}

// Migrate applies every migration in fsys that the database has not yet had,
// each in its own transaction. It refuses to run when an applied migration has
// been changed or removed, because the schema would then differ from the code.
//
// Every change is made as cms_owner, so cms_owner owns every table. The caller
// signs in as the emergency account (or, at installation, the superuser), which
// may SET ROLE cms_owner (SDS §2.7). Bootstrap must have run first: it creates
// the accounts and the schema_migrations table.
func Migrate(ctx context.Context, pool *sql.DB, fsys fs.FS) (err error) {
	ms, err := load(fsys)
	if err != nil {
		return err
	}
	conn, err := pool.Conn(ctx)
	if err != nil {
		return fmt.Errorf("migrate: %w", err)
	}
	// The session acts as the owner; it is closed at the end, never pooled.
	defer func() { err = errors.Join(err, discard(conn)) }()
	if _, err := conn.ExecContext(ctx, `SET ROLE cms_owner`); err != nil {
		return fmt.Errorf("migrate: act as table owner: %w", err)
	}

	applied, err := appliedMigrations(ctx, conn, ms)
	if err != nil {
		return err
	}

	for _, m := range ms {
		if _, ok := applied[m.version]; ok {
			continue
		}
		if err := apply(ctx, conn, m); err != nil {
			return err
		}
	}
	return nil
}

// Current is nil only when the database has had exactly the migrations in fsys.
// It changes nothing, so the application account may run it.
func Current(ctx context.Context, pool *sql.DB, fsys fs.FS) error {
	ms, err := load(fsys)
	if err != nil {
		return err
	}
	applied, err := appliedMigrations(ctx, pool, ms)
	if err != nil {
		return err
	}
	for _, m := range ms {
		if _, ok := applied[m.version]; !ok {
			return fmt.Errorf("migration %s has not been applied to the database", m.version)
		}
	}
	return nil
}

// appliedMigrations reads what the database has had, by version, and refuses it
// when one of those is missing from ms or differs from it.
func appliedMigrations(ctx context.Context, q interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}, ms []migration) (map[string]string, error) {
	rows, err := q.QueryContext(ctx, `SELECT version, sha256 FROM schema_migrations`)
	if err != nil {
		return nil, fmt.Errorf("read schema_migrations: %w", err)
	}
	defer rows.Close()
	applied := map[string]string{}
	for rows.Next() {
		var v, h string
		if err := rows.Scan(&v, &h); err != nil {
			return nil, fmt.Errorf("read schema_migrations: %w", err)
		}
		applied[v] = h
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read schema_migrations: %w", err)
	}

	have := map[string]string{}
	for _, m := range ms {
		have[m.version] = m.sha
	}
	for v, h := range applied {
		got, ok := have[v]
		if !ok {
			return nil, fmt.Errorf("migration %s was applied but is missing from the code", v)
		}
		if got != h {
			return nil, fmt.Errorf("migration %s was changed after it was applied (SHA-256 %s, applied %s)", v, got, h)
		}
	}
	return applied, nil
}

func apply(ctx context.Context, conn *sql.Conn, m migration) error {
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("migration %s: %w", m.version, err)
	}
	defer tx.Rollback() // no effect after Commit

	// Two runners at once: the second waits here, then sees the row and stops.
	if _, err := tx.ExecContext(ctx, `LOCK TABLE schema_migrations IN SHARE ROW EXCLUSIVE MODE`); err != nil {
		return fmt.Errorf("migration %s: lock: %w", m.version, err)
	}
	var done bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM schema_migrations WHERE version = $1)`, m.version).Scan(&done); err != nil {
		return fmt.Errorf("migration %s: %w", m.version, err)
	}
	if done {
		return nil
	}
	if _, err := tx.ExecContext(ctx, m.sql); err != nil {
		return fmt.Errorf("migration %s: %w", m.version, err)
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO schema_migrations (version, alg, sha256, applied_at) VALUES ($1, 'SHA-256', $2, now())`, m.version, m.sha); err != nil {
		return fmt.Errorf("migration %s: record: %w", m.version, err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("migration %s: commit: %w", m.version, err)
	}
	return nil
}

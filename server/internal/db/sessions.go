package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// A backup leaves out the table of the open sign-ins: its account may not read it. A restored database gets it
// here, empty, from the migrations of this release, so that no file of SQL is run at a restore.

var (
	lineComment    = regexp.MustCompile(`--[^\n]*`)
	namesOfSession = regexp.MustCompile(`\bsessions\b`)
)

// sessionStatements are the statements of one migration that are about the table sessions.
//
// limit: the file is cut at every ";", so a statement about sessions must hold none inside it. TestBootstrap_
// MakesTheTableOfOpenSignIns compares the table with that of a new installation and fails otherwise.
func sessionStatements(migration string) (out []string) {
	for s := range strings.SplitSeq(lineComment.ReplaceAllString(migration, ""), ";") {
		if namesOfSession.MatchString(s) {
			out = append(out, s)
		}
	}
	return out
}

// makeSessions makes the table sessions when the database has had the migration that makes it and the table is not
// there, by the statements of the migrations it has had, as cms_owner.
func makeSessions(ctx context.Context, c *sql.Conn) error {
	ms, err := load(Migrations)
	if err != nil {
		return err
	}
	tx, err := c.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("bootstrap: the table of open sign-ins: %w", err)
	}
	defer tx.Rollback() // no effect after Commit
	var missing bool
	err = tx.QueryRowContext(ctx, `SELECT to_regclass('public.sessions') IS NULL
		AND EXISTS (SELECT 1 FROM public.schema_migrations WHERE version = '0004_sessions')`).Scan(&missing)
	if err != nil || !missing {
		return errors.Join(err, tx.Rollback())
	}
	if _, err := tx.ExecContext(ctx, `SET LOCAL ROLE cms_owner`); err != nil {
		return fmt.Errorf("bootstrap: the table of open sign-ins: %w", err)
	}
	applied, err := appliedMigrations(ctx, tx, ms)
	if err != nil {
		return err
	}
	for _, m := range ms {
		if _, ok := applied[m.version]; !ok {
			continue
		}
		for _, s := range sessionStatements(m.sql) {
			if _, err := tx.ExecContext(ctx, s); err != nil {
				return fmt.Errorf("bootstrap: the table of open sign-ins, from %s: %w", m.version, err)
			}
		}
	}
	return tx.Commit()
}

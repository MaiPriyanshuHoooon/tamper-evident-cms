package auditor

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

// CompareRestored compares the case, item and user rows of a restored copy of the main database with what the
// blocks of that copy give, for the restore drill. The rows are written and compared as the comparison of the
// running Auditor does it (writeCase, writeUsers, compareRows), into a schema that is rolled back.
//
// limit: the signatures are not checked here, and the blocks of the copy are the measure: the drill has checked
// their chain and their receipts before.
func CompareRestored(ctx context.Context, conn *sql.DB) (string, error) {
	fail := func(err error) (string, error) { return "", fmt.Errorf("the rows against the ledger: %w", err) }
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return fail(err)
	}
	defer tx.Rollback() // nothing of the comparison is kept
	const schema = "drill_expected"
	if _, err := tx.ExecContext(ctx, `CREATE SCHEMA `+schema); err != nil {
		return fail(err)
	}
	for _, t := range workingTables {
		if _, err := tx.ExecContext(ctx, `CREATE TABLE `+schema+`.`+t.name+` (LIKE public.`+t.name+` INCLUDING ALL)`); err != nil {
			return fail(err)
		}
	}
	if _, err := tx.ExecContext(ctx, `SELECT set_config('search_path', $1, true)`, schema); err != nil {
		return fail(err)
	}

	var one []ledger.Block // the blocks of one case, or those of no case
	var bad []ledger.Block
	var last int64
	write := func() error {
		if len(one) == 0 {
			return nil
		}
		var first []ledger.Block
		var err error
		if one[0].CaseRef == "" {
			first, err = writeUsers(ctx, tx, one)
		} else {
			first, err = writeCase(ctx, tx, one, 0)
		}
		bad, one = append(bad, first...), nil
		return err
	}
	// Read on another connection than the one that writes.
	err = each(ctx, conn, func(rows *sql.Rows) error {
		var b ledger.Block
		if err := rows.Scan(&b.N, &b.CaseRef, &b.Envelope); err != nil {
			return err
		}
		if len(one) > 0 && one[0].CaseRef != b.CaseRef {
			if err := write(); err != nil {
				return err
			}
		}
		one, last = append(one, b), max(last, b.N)
		return nil
	}, `SELECT n, coalesce(case_ref, ''), envelope FROM public.ledger_blocks ORDER BY case_ref NULLS FIRST, case_seq, n`)
	if err == nil {
		err = write()
	}
	if err != nil {
		return fail(err)
	}

	if err := fixSettings(ctx, tx); err != nil {
		return fail(err)
	}
	diffs := unworkable(bad, last)
	compared := 0
	for _, t := range workingTables {
		want, err := readRows(ctx, tx, schema, t.name, t.caseColumn, t.keyColumn)
		if err != nil {
			return fail(err)
		}
		found, err := readRows(ctx, tx, "public", t.name, t.caseColumn, t.keyColumn)
		if err != nil {
			return fail(err)
		}
		compared += len(found.rows)
		diffs = append(diffs, compareRows(t.name, want, found)...)
	}
	if len(diffs) > 0 {
		sortDifferences(diffs)
		d := diffs[0]
		return "compared: a difference was found", fmt.Errorf("the rows do not match the ledger: %d differences, the first in table %s, block %d, case %q, row %q, field %q (%s)",
			len(diffs), d.Table, d.Block, d.Case, d.Key, d.Field, d.What)
	}
	return fmt.Sprintf("compared: %d rows of cases, files, items and users", compared), nil
}

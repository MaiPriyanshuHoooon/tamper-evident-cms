package workflow

// Before an action is saved, the working rows it relies on are compared with what the blocks give (SDS §3.3
// step 4, audit S13 and T7). A row changed by hand refuses the action and stays as it is.

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/cases"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/secrets"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/users"
)

// compareRows compares, under the ledger lock and before block n is written, the rows of the case with those that
// its blocks give, and the row of each user the action relies on with the record as of block n. The rows of the
// case are compared by the rules of an opening (checkRows), in temporary tables that are undone at once.
//
// The temporary tables must never outlive the savepoint: a prepared statement of this connection would then keep
// writing to the public tables behind a temporary one of the same name.
//
// limit: the blocks of the case are written again for each action, under the lock. If a case grows to many
// thousands of blocks, keep its expected rows between actions.
func compareRows(ctx context.Context, tx *sql.Tx, caseRef string, blocks []ledger.Block, relied []string, n int64) error {
	if err := compareUsers(ctx, tx, caseRef, relied, n); err != nil {
		return err
	}
	if len(blocks) == 0 {
		return nil
	}
	if _, err := tx.ExecContext(ctx, `SAVEPOINT expected_rows`); err != nil {
		return fmt.Errorf("workflow: compare rows: %w", err)
	}
	err := checkRows(ctx, tx, caseRef, blocks)
	if _, undo := tx.ExecContext(ctx, `ROLLBACK TO SAVEPOINT expected_rows`); undo != nil {
		return errors.Join(err, fmt.Errorf("workflow: compare rows: %w", undo))
	}
	var failed failedCheck
	if errors.As(err, &failed) {
		failed.caseRef = caseRef
		return failed
	}
	return err
}

// compareUsers compares the users table with the ledger for the users named.
func compareUsers(ctx context.Context, tx *sql.Tx, caseRef string, ids []string, n int64) error {
	h, err := userHistory(ctx, tx)
	if err != nil {
		return err
	}
	for _, id := range ids {
		want, known := h.At(n, id)
		got := users.User{UserID: id}
		var role, alg string
		var cert []byte
		err := tx.QueryRowContext(ctx,
			`SELECT name, role, cert_sha256, cert_alg, active, last_block FROM users WHERE user_id = $1`, id).
			Scan(&got.Name, &role, &cert, &alg, &got.Active, &got.LastBlock)
		found := err == nil
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("workflow: compare user %s: %w", id, err)
		}
		if found {
			got.Role = auth.Role(role)
			copy(got.CertSHA256[:], cert)
		}
		if found != known || found && (got != want || alg != ledger.Alg) {
			return failedCheck{what: "the row of a user", caseRef: caseRef}
		}
	}
	return nil
}

// userHistory reads the record of users from the blocks of no case, which were checked when they were stored.
func userHistory(ctx context.Context, tx *sql.Tx) (users.History, error) {
	rows, err := tx.QueryContext(ctx, `SELECT n, envelope FROM ledger_blocks WHERE case_ref IS NULL ORDER BY n`)
	if err != nil {
		return users.History{}, err
	}
	defer rows.Close()
	var noCase []ledger.Block
	for rows.Next() {
		var b ledger.Block
		if err := rows.Scan(&b.N, &b.Envelope); err != nil {
			return users.History{}, err
		}
		noCase = append(noCase, b)
	}
	if err := rows.Err(); err != nil {
		return users.History{}, err
	}
	h, err := users.HistoryOf(noCase)
	if err != nil {
		return users.History{}, failedCheck{what: "the record of users"}
	}
	return h, nil
}

// recordingUsers is who, and the list of the users it was asked about: those an action relies on.
func recordingUsers(who userLookup) (userLookup, func() []string) {
	asked := map[string]bool{}
	return func(ctx context.Context, id string) (user, error) {
		asked[id] = true
		return who(ctx, id)
	}, func() []string { return slices.Sorted(maps.Keys(asked)) }
}

// The methods below save as the functions of the same name do, and record a row found changed as an opening
// does: the Auditor is told and an audit event is queued.

// ApplyAll is ApplyAll.
func (g Guard) ApplyAll(ctx context.Context, blocks []ledger.Signed, savedAt time.Time, also ...ledger.CheckFunc) ([]ledger.Block, error) {
	if g.Files != nil {
		also = append(also[:len(also):len(also)], g.stored)
	}
	out, err := ApplyAll(ctx, g.DB, blocks, savedAt, g.Roots, g.Lists, also...)
	return out, g.rowsRefused(ctx, err)
}

// RevealSecret is RevealSecret.
func (g Guard) RevealSecret(ctx context.Context, s ledger.Signed, savedAt time.Time, key secrets.Key, also ...ledger.CheckFunc) ([]byte, ledger.Block, error) {
	secret, b, err := RevealSecret(ctx, g.DB, s, savedAt, g.Roots, g.Lists, key, also...)
	return secret, b, g.rowsRefused(ctx, err)
}

// Register is cases.Register, which also compares the row of the officer who registers.
func (g Guard) Register(ctx context.Context, s ledger.Signed, savedAt time.Time, also ...ledger.CheckFunc) (ledger.Block, error) {
	officer := func(ctx context.Context, tx *sql.Tx, next ledger.Block) error {
		b, err := cases.ReadBlock(next)
		if err != nil {
			return fmt.Errorf("workflow: %w", err)
		}
		return compareUsers(ctx, tx, next.CaseRef, []string{b.Content.Actor}, next.N)
	}
	if g.Files != nil {
		also = append(also[:len(also):len(also)], g.stored)
	}
	b, err := cases.Register(ctx, g.DB, s, savedAt, g.Roots, g.Lists, ledger.Then(officer, also...))
	return b, g.rowsRefused(ctx, err)
}

// rowsRefused is refused for an error that names its case.
func (g Guard) rowsRefused(ctx context.Context, err error) error {
	var failed failedCheck
	if !errors.As(err, &failed) {
		return err
	}
	return g.refused(ctx, failed.caseRef, err)
}

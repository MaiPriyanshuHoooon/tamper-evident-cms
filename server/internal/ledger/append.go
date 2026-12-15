package ledger

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
)

// ErrIDUsed means the content's one-time ID is already in the ledger (FR-LED-06).
var ErrIDUsed = errors.New("ledger: one-time id already used")

// Signed is a finished action: the canonical content bytes plus either the
// officer's DSC signatures or a sign-in session number (exactly one).
type Signed struct {
	Content    json.RawMessage
	Signatures []Signature
	Session    int64
}

// checkedPrefixes are the action name prefixes that only a package with its own check may write.
var checkedPrefixes = []string{"user.", "case.", "items.", "item.", "report.", "review.", "final.", "secret.", "record.", "comment."}

// Append saves s as the next block (SDS 3.3, commit steps 2-6) and returns it.
// Any failure rolls back, so nothing is saved.
//
// limit: one advisory lock means one block is saved at a time. That is enough
// for about 50 users (SDS 3.3); the upgrade path is one lock per case.
//
// limit: savedAt is fixed by the caller before the lock is taken, so under
// contention saved_at can be a second or so out of block order. Block order
// (n) is the custody order; saved_at is only the time the caller made it.
func Append(ctx context.Context, conn *sql.DB, s Signed, savedAt time.Time) (Block, error) {
	return AppendChecked(ctx, conn, s, savedAt, nil)
}

// AppendChecked is Append with a check (SDS 3.4). After the lock, the head
// read, the ID check and the case number, check gets the block about to be
// inserted and the open transaction. It may read and write working-copy rows
// there; they commit with the block. If check returns an error, nothing is
// saved and that error is returned (wrapped, so errors.Is finds it).
func AppendChecked(ctx context.Context, conn *sql.DB, s Signed, savedAt time.Time,
	check func(ctx context.Context, tx *sql.Tx, next Block) error) (Block, error) {
	// N6, S5, N1: user.* blocks change who may act and case.* blocks change the case tables, so only
	// users.Save and cases.Register write them, through AppendChecked with their rules as the check.
	// The other case actions are written only by workflow.Apply, which checks the order of steps.
	if check == nil {
		var c struct {
			Action string `json:"action"`
		}
		if err := json.Unmarshal(s.Content, &c); err == nil {
			for _, p := range checkedPrefixes {
				if strings.HasPrefix(c.Action, p) {
					return Block{}, fmt.Errorf("ledger: append: %q is written only by its own package", c.Action)
				}
			}
		}
	}
	caseRef, id, err := readContent(s.Content)
	if err != nil {
		return Block{}, fmt.Errorf("ledger: append: %w", err)
	}

	tx, err := conn.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return Block{}, fmt.Errorf("ledger: append: begin: %w", err)
	}
	defer tx.Rollback() // no-op after Commit

	// The lock is taken before the head is read, so the head cannot move
	// under us. It is released when the transaction ends.
	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(1)`); err != nil {
		return Block{}, fmt.Errorf("ledger: append: lock: %w", err)
	}

	var n int64
	var prev []byte
	err = tx.QueryRowContext(ctx, `SELECT n, code FROM ledger_blocks ORDER BY n DESC LIMIT 1`).Scan(&n, &prev)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return Block{}, fmt.Errorf("ledger: append: read head: %w", err)
	}

	var used bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM ledger_blocks WHERE action_id = $1)`, id).Scan(&used); err != nil {
		return Block{}, fmt.Errorf("ledger: append: check id: %w", err)
	}
	if used {
		return Block{}, fmt.Errorf("ledger: append: %w", ErrIDUsed)
	}

	e := Envelope{
		N: n + 1, Content: s.Content, SavedAt: savedAt.UTC(),
		Session: s.Session, Signatures: s.Signatures,
	}
	copy(e.Prev[:], prev) // stays all zeros for the first block
	if caseRef != "" {
		var last sql.NullInt64
		err := tx.QueryRowContext(ctx, `SELECT max(case_seq) FROM ledger_blocks WHERE case_ref = $1`, caseRef).Scan(&last)
		if err != nil {
			return Block{}, fmt.Errorf("ledger: append: read case_seq: %w", err)
		}
		e.CaseSeq = last.Int64 + 1
	}

	b, err := NewBlock(e)
	if err != nil {
		return Block{}, err
	}

	if check != nil {
		if err := check(ctx, tx, b); err != nil {
			return Block{}, fmt.Errorf("ledger: append: check: %w", err)
		}
	}

	var dbCaseRef sql.NullString
	var caseSeq sql.NullInt64
	if b.CaseRef != "" {
		dbCaseRef = sql.NullString{String: b.CaseRef, Valid: true}
		caseSeq = sql.NullInt64{Int64: b.CaseSeq, Valid: true}
	}
	_, err = tx.ExecContext(ctx,
		`INSERT INTO ledger_blocks (n, case_ref, case_seq, action_id, alg, code, envelope) VALUES ($1, $2, $3, $4, $5, $6, $7)`,
		b.N, dbCaseRef, caseSeq, b.ActionID, b.Alg, b.Code[:], b.Envelope)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "ledger_blocks_action_id_key" {
			return Block{}, fmt.Errorf("ledger: append: %w", ErrIDUsed)
		}
		return Block{}, fmt.Errorf("ledger: append: insert: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return Block{}, fmt.Errorf("ledger: append: commit: %w", err)
	}
	return b, nil
}

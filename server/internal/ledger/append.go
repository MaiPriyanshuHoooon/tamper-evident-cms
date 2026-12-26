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

// ErrDamagedBlock is in the error of an action that is refused because an earlier block of its case cannot be read.
// The error names that block.
var ErrDamagedBlock = errors.New("ledger: an earlier block of the case cannot be read")

// ErrIDUsed means the content's one-time ID is already in the ledger (FR-LED-06).
var ErrIDUsed = errors.New("ledger: one-time id already used")

// The signed time of an action may lie at most MaxClockSkew before the time it is saved, and at most
// maxClockAhead after it (SDS §3.6). Less room ahead: a signature dated ahead could be held back and used later.
const (
	MaxClockSkew  = 11 * time.Minute
	maxClockAhead = time.Minute
)

// maxContent is the largest content of one block: a larger one would hold the one ledger lock for too long.
const maxContent = 1 << 20

// MaxEnvelopeBytes is the largest whole block: the content with its certificates and signatures. The Auditor
// takes no more (SDS §11), so a larger block is never saved.
const MaxEnvelopeBytes = 2 << 20

// ErrTooLarge means a block is too large: its content is over 1 MiB, or the whole block over MaxEnvelopeBytes.
var ErrTooLarge = errors.New("ledger: the block is too large")

// ErrClockSkew is in the error of an action that is refused only because its signed time is too far from the time
// it was saved (CheckSignedTime). Every other check has passed.
var ErrClockSkew = errors.New("ledger: the signed time is too far from the time of saving")

// CheckSignedTime is the time rule of every signed action. A refusal wraps ErrClockSkew.
func CheckSignedTime(signed, savedAt time.Time) error {
	if savedAt.Sub(signed) > MaxClockSkew || signed.Sub(savedAt) > maxClockAhead {
		return fmt.Errorf("%w: signed %s, saved %s", ErrClockSkew, signed, savedAt)
	}
	return nil
}

// Signed is a finished action: the canonical content bytes plus either the
// officer's DSC signatures or a sign-in session number (exactly one).
type Signed struct {
	Content    json.RawMessage
	Signatures []Signature
	Session    int64
}

// checkedPrefixes are the action name prefixes that only a package with its own check may write.
var checkedPrefixes = []string{"user.", "acting.", "case.", "items.", "item.", "report.", "review.", "final.", "secret.", "record.", "comment.",
	"hold.", "incident.", "maintenance.", "clock.", "revocation.", "erasure.", "account.", "auditor."}

// InsertBlockSQL is the one statement that inserts a block. The Auditor knows this text: in the main database's
// command log, only this statement counts as the ledger record that a change of case or user data needs
// (FR-ALR-02, SDS §6). Another program that writes blocks, or a second form of this text, would raise alerts.
const InsertBlockSQL = `INSERT INTO ledger_blocks (n, case_ref, case_seq, action_id, alg, code, envelope) VALUES ($1, $2, $3, $4, $5, $6, $7)`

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

// CheckFunc is the check of AppendChecked: it gets the block about to be inserted and the open transaction.
type CheckFunc func(ctx context.Context, tx *sql.Tx, next Block) error

// Then is first followed by each of more, in one transaction: a later one runs only when those before it passed.
// A caller of a package that writes blocks uses it to write rows that must commit with the block.
func Then(first CheckFunc, more ...CheckFunc) CheckFunc {
	return func(ctx context.Context, tx *sql.Tx, next Block) error {
		for _, check := range append([]CheckFunc{first}, more...) {
			if err := check(ctx, tx, next); err != nil {
				return err
			}
		}
		return nil
	}
}

// AppendChecked is Append with a check (SDS 3.4). After the lock, the head
// read, the ID check and the case number, check gets the block about to be
// inserted and the open transaction. It may read and write working-copy rows
// there; they commit with the block. If check returns an error, nothing is
// saved and that error is returned (wrapped, so errors.Is finds it).
func AppendChecked(ctx context.Context, conn *sql.DB, s Signed, savedAt time.Time, check CheckFunc) (Block, error) {
	bs, err := AppendAllChecked(ctx, conn, []Signed{s}, savedAt, check)
	if err != nil {
		return Block{}, err
	}
	return bs[0], nil
}

// AppendAllChecked saves several blocks, in the order given, in one transaction under one
// lock: all are saved or none. Each block gets check as AppendChecked gives it, after the
// earlier blocks of the list are in the transaction, so the check of a block sees them.
// A nil check is refused for the same actions as in AppendChecked. limit: the whole list
// holds the one advisory lock, so a long list holds up every other writer.
func AppendAllChecked(ctx context.Context, conn *sql.DB, list []Signed, savedAt time.Time, check CheckFunc) ([]Block, error) {
	if len(list) == 0 {
		return nil, errors.New("ledger: append: no block")
	}
	for _, s := range list {
		if len(s.Content) > maxContent {
			return nil, fmt.Errorf("ledger: append: %w", ErrTooLarge)
		}
	}
	// N6, S5, N1: user.* blocks change who may act and case.* blocks change the case tables, so only
	// users.Save and cases.Register write them, through AppendChecked with their rules as the check.
	// The other case actions are written only by workflow.Apply, which checks the order of steps.
	// Hold, incident, maintenance, revocation and erasure blocks change what the system may do; their own
	// packages will write them with their checks.
	if check == nil {
		for _, s := range list {
			var c struct {
				Action string `json:"action"`
			}
			if err := json.Unmarshal(s.Content, &c); err == nil {
				for _, p := range checkedPrefixes {
					if strings.HasPrefix(c.Action, p) {
						return nil, fmt.Errorf("ledger: append: %q is written only by its own package", c.Action)
					}
				}
			}
		}
	}
	tx, err := conn.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return nil, fmt.Errorf("ledger: append: begin: %w", err)
	}
	defer tx.Rollback() // no-op after Commit

	// The lock is taken before the head is read, so the head cannot move
	// under us. It is released when the transaction ends.
	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(1)`); err != nil {
		return nil, fmt.Errorf("ledger: append: lock: %w", err)
	}
	out := make([]Block, 0, len(list))
	for _, s := range list {
		b, err := appendLocked(ctx, tx, s, savedAt, check)
		if err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("ledger: append: commit: %w", err)
	}
	return out, nil
}

// appendLocked inserts s as the next block inside tx, which holds the ledger lock.
func appendLocked(ctx context.Context, tx *sql.Tx, s Signed, savedAt time.Time, check CheckFunc) (Block, error) {
	caseRef, id, err := readContent(s.Content)
	if err != nil {
		return Block{}, fmt.Errorf("ledger: append: %w", err)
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
	if len(b.Envelope) > MaxEnvelopeBytes {
		return Block{}, fmt.Errorf("ledger: append: %w", ErrTooLarge)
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
	_, err = tx.ExecContext(ctx, InsertBlockSQL,
		b.N, dbCaseRef, caseSeq, b.ActionID, b.Alg, b.Code[:], b.Envelope)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "ledger_blocks_action_id_key" {
			return Block{}, fmt.Errorf("ledger: append: %w", ErrIDUsed)
		}
		return Block{}, fmt.Errorf("ledger: append: insert: %w", err)
	}
	return b, nil
}

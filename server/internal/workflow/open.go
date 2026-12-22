package workflow

// The check made every time a case is opened (FR-AUD-05, SDS §5.1), as far as this server can make it alone: the
// blocks and their codes, the Auditor's receipts, the signatures and rules of every block, and the working rows
// against what the blocks give. The Auditor's signed count and the alert to it are added by F6.8.

import (
	"context"
	"crypto/ecdsa"
	"crypto/x509"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditlog"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/cases"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/users"
)

// ErrCheckFailed means that a case did not pass its check: it must not be shown.
var ErrCheckFailed = errors.New("workflow: the case did not pass its check")

// Guard opens cases.
type Guard struct {
	DB    *sql.DB
	Roots *x509.CertPool
	Lists *auth.RevocationLists
	// AuditorKey checks the receipts.
	AuditorKey *ecdsa.PublicKey
	Now        func() time.Time
	// Who is put into the audit event of a refusal: the user, the role and the address.
	Who auditlog.Event
}

// Opened is a case that passed its check.
type Opened struct {
	AuditorReached bool // always false until F6.8 asks the Auditor
	Held           bool
	Awaiting       []int64        // the numbers of the blocks of the case without a receipt
	Blocks         []ledger.Block // the blocks that were checked, in case order
}

// failedCheck names the check that failed, for the log: it never holds anything of the record.
type failedCheck struct {
	what  string
	block int64
}

func (f failedCheck) Error() string { return fmt.Sprintf("%s (block %d)", f.what, f.block) }
func (f failedCheck) Unwrap() error { return ErrCheckFailed }

// Open reads the case at one moment and checks it. A case that fails is an error wrapping ErrCheckFailed, and the
// refusal is queued as an audit event.
func (g Guard) Open(ctx context.Context, caseRef string) (Opened, error) {
	// The lists are read before the transaction: after this, no judgment of a signature needs the database.
	lists, err := g.Lists.Loaded(ctx)
	if err != nil {
		return Opened{}, fmt.Errorf("workflow: open: %w", err)
	}
	opened, err := g.check(ctx, caseRef, lists)
	var failed failedCheck
	if !errors.As(err, &failed) {
		return opened, err
	}
	slog.Error("workflow: a case failed its check", "case", caseRef, "check", failed.what, "block", failed.block)
	e := g.Who
	e.Time, e.Action, e.Target, e.Result = g.Now(), "case.check", caseRef, "refused"
	if qerr := auditlog.Queue(context.WithoutCancel(ctx), g.DB, e); qerr != nil {
		return Opened{}, fmt.Errorf("%w; and the refusal was not recorded: %w", err, qerr)
	}
	return Opened{}, err
}

// check does the reading and the checks in one transaction, which is always rolled back: what it writes are only
// the expected rows, in temporary tables.
func (g Guard) check(ctx context.Context, caseRef string, lists *auth.RevocationLists) (Opened, error) {
	fail := func(err error) (Opened, error) { return Opened{}, fmt.Errorf("workflow: open: %w", err) }
	tx, err := g.DB.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return fail(err)
	}
	defer tx.Rollback()

	blocks, err := ledger.CaseBlocks(ctx, tx, caseRef)
	if err != nil {
		return fail(err)
	}
	if err := checkBytes(ctx, tx, blocks); err != nil {
		return fail(err)
	}
	opened := Opened{Blocks: blocks}
	if opened.Awaiting, err = g.checkReceipts(ctx, tx, blocks); err != nil {
		return fail(err)
	}
	if opened.Held, err = checkRules(ctx, tx, blocks, g.Roots, lists); err != nil {
		return fail(err)
	}
	if err := checkRows(ctx, tx, caseRef, blocks); err != nil {
		return fail(err)
	}
	return opened, nil
}

// checkBytes: the blocks of the case are 1 to k with no gap, each envelope gives the code and the search columns
// that are stored, and each names the code of the block before it in the ledger.
func checkBytes(ctx context.Context, tx *sql.Tx, blocks []ledger.Block) error {
	before := make([]int64, len(blocks))
	for i, b := range blocks {
		before[i] = b.N - 1
	}
	codes := map[int64][32]byte{0: {}} // the first block of the ledger names zeros
	rows, err := tx.QueryContext(ctx, `SELECT n, code FROM ledger_blocks WHERE n = ANY($1::bigint[])`, before)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var n int64
		var code []byte
		if err := rows.Scan(&n, &code); err != nil {
			return err
		}
		if len(code) == 32 {
			codes[n] = [32]byte(code)
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for i, b := range blocks {
		bad := failedCheck{"the chain of blocks", b.N}
		e, err := ledger.ParseEnvelope(b.Envelope)
		if err != nil {
			return bad
		}
		want, err := ledger.NewBlock(e)
		if err != nil {
			return bad
		}
		prev, ok := codes[b.N-1]
		if want.N != b.N || want.Code != b.Code || want.Alg != b.Alg || want.ActionID != b.ActionID ||
			want.CaseRef != b.CaseRef || want.CaseSeq != b.CaseSeq || b.CaseSeq != int64(i+1) || !ok || e.Prev != prev {
			return bad
		}
	}
	return nil
}

// checkReceipts verifies every receipt of the blocks and returns the blocks that have none.
func (g Guard) checkReceipts(ctx context.Context, tx *sql.Tx, blocks []ledger.Block) ([]int64, error) {
	numbers := make([]int64, len(blocks))
	for i, b := range blocks {
		numbers[i] = b.N
	}
	rows, err := tx.QueryContext(ctx, `SELECT n, alg, code, received_at, sig, late FROM receipts WHERE n = ANY($1::bigint[])`, numbers)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	receipts := map[int64]ledger.Receipt{}
	for rows.Next() {
		var r ledger.Receipt
		var code []byte
		if err := rows.Scan(&r.N, &r.Alg, &code, &r.Time, &r.Sig, &r.Late); err != nil {
			return nil, err
		}
		if len(code) != 32 {
			return nil, failedCheck{"a receipt", r.N}
		}
		r.Code, r.Time = [32]byte(code), r.Time.UTC()
		receipts[r.N] = r
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(receipts) > 0 && g.AuditorKey == nil {
		return nil, errors.New("no Auditor key is configured")
	}
	var awaiting []int64
	for _, b := range blocks {
		r, ok := receipts[b.N]
		if !ok {
			awaiting = append(awaiting, b.N)
			continue
		}
		r.CaseRef, r.CaseSeq = b.CaseRef, b.CaseSeq
		if r.Code != b.Code || r.Verify(g.AuditorKey) != nil {
			return nil, failedCheck{"a receipt", b.N}
		}
	}
	return awaiting, nil
}

// checkRules judges each block as it was judged when saved, signatures included, with the users as at that block,
// and returns whether the case is held.
//
// limit: every block of no case is read on each opening, and the user blocks among them are taken as checked when
// stored (users.HistoryOf); the Auditor's full check judges them. A hold block is checked by its bytes and
// receipt only, until the Auditor writes holds (F6.11).
func checkRules(ctx context.Context, tx *sql.Tx, blocks []ledger.Block, roots *x509.CertPool, lists *auth.RevocationLists) (bool, error) {
	rows, err := tx.QueryContext(ctx, `SELECT n, envelope FROM ledger_blocks WHERE case_ref IS NULL ORDER BY n`)
	if err != nil {
		return false, err
	}
	defer rows.Close()
	var noCase []ledger.Block
	for rows.Next() {
		var b ledger.Block
		if err := rows.Scan(&b.N, &b.Envelope); err != nil {
			return false, err
		}
		noCase = append(noCase, b)
	}
	if err := rows.Err(); err != nil {
		return false, err
	}
	h, err := users.HistoryOf(noCase)
	if err != nil {
		return false, failedCheck{"the record of users", 0}
	}
	var s State
	prior := &cases.Log{}
	for _, raw := range blocks {
		b, err := cases.ReadBlock(raw)
		if err != nil {
			return false, failedCheck{"the content of a block", raw.N}
		}
		after, hold := holdStep(s, b.Content, b.Envelope)
		if !hold {
			if after, err = checkStored(ctx, b, s, prior, h, roots, lists); err != nil {
				return false, failedCheck{"the rules and signatures of a block", b.N}
			}
		}
		s = after
		prior.Add(b)
	}
	return s.Held, nil
}

// checkRows builds the rows that the blocks give (WriteRows) in temporary tables and compares the working rows of
// the case with them, field by field.
//
// limit: three temporary tables are made for each opening. If that shows in the database's catalog, keep them for
// a connection and empty them.
func checkRows(ctx context.Context, tx *sql.Tx, caseRef string, blocks []ledger.Block) error {
	tables := []string{"cases", "case_files", "items"}
	for _, t := range tables {
		// A temporary table is found before the one of the same name in public.
		if _, err := tx.ExecContext(ctx, `CREATE TEMPORARY TABLE `+t+` (LIKE public.`+t+` INCLUDING ALL) ON COMMIT DROP`); err != nil {
			return err
		}
	}
	if err := WriteRows(ctx, tx, blocks, 0); err != nil {
		var pg *pgconn.PgError
		// A fault of the database is not a finding; rows that break its rules are one.
		if ctx.Err() != nil || errors.As(err, &pg) && pg.Code[:2] != "23" && pg.Code[:2] != "22" {
			return err
		}
		return failedCheck{"the working rows", 0}
	}
	for _, t := range tables {
		expected := `SELECT to_jsonb(r) FROM pg_temp.` + t + ` r WHERE case_ref = $1`
		found := `SELECT to_jsonb(r) FROM public.` + t + ` r WHERE case_ref = $1`
		var differ bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS ((`+found+` EXCEPT ALL `+expected+`) UNION ALL (`+
			expected+` EXCEPT ALL `+found+`))`, caseRef).Scan(&differ); err != nil {
			return err
		}
		if differ {
			return failedCheck{"the working rows", 0}
		}
	}
	return nil
}

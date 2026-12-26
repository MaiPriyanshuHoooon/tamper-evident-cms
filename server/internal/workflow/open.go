package workflow

// The check made every time a case is opened (FR-AUD-05, SDS §5.1): the Auditor's signed count, the blocks and
// their codes, the Auditor's receipts, the signatures and rules of every block, and the working rows against what
// the blocks give. A case that fails is reported to the Auditor.

import (
	"context"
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
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/feed"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/storage"
)

// ErrCheckFailed means that a case or one of its files did not pass its check: it must not be shown or released.
var ErrCheckFailed = errors.New("workflow: the case did not pass its check")

// Guard opens cases and saves actions. The web addresses use it for both.
type Guard struct {
	DB *sql.DB
	// Auditor asks the Auditor server and checks its receipts.
	Auditor *feed.Sender
	// Files is for what reads, looks for or removes a stored file: Apply, CheckDownload, NamesStored, FilesLeft
	// and Erase.
	Files *storage.Store
	Roots *x509.CertPool
	Lists *auth.RevocationLists
	Now   func() time.Time
	// Who is put into the audit event of a refusal: the user, the role and the address.
	Who auditlog.Event
}

// Opened is a case that passed its check.
type Opened struct {
	AuditorReached bool // the Auditor's signed count was compared
	Held           bool
	Awaiting       []int64        // the numbers of the blocks of the case without a receipt
	Blocks         []ledger.Block // the blocks that were checked, in case order
}

// failedCheck names the check that failed, for the log: what never holds anything of the record.
type failedCheck struct {
	what    string
	block   int64
	cause   error  // may be nil
	caseRef string // set when the caller may not know which case it was
}

func (f failedCheck) Error() string {
	s := fmt.Sprintf("%s: %s (block %d)", ErrCheckFailed, f.what, f.block)
	if f.cause != nil {
		s += ": " + f.cause.Error()
	}
	return s
}

func (f failedCheck) Unwrap() []error {
	if f.cause == nil {
		return []error{ErrCheckFailed}
	}
	return []error{ErrCheckFailed, f.cause}
}

// Open reads the case at one moment and checks it. A case that fails is an error wrapping ErrCheckFailed: the
// Auditor is told and the refusal is queued as an audit event. An Auditor that does not answer is no error.
func (g Guard) Open(ctx context.Context, caseRef string) (Opened, error) {
	c, err := g.check(ctx, caseRef, true, true)
	if err != nil {
		return Opened{}, g.refused(ctx, caseRef, err)
	}
	return c.Opened, nil
}

// refused reports a failed check; any other error is returned as it is. The report is made also when the caller has
// hung up. An Auditor that cannot be told does not turn the refusal into something else: it is logged.
func (g Guard) refused(ctx context.Context, caseRef string, err error) error {
	var failed failedCheck
	if !errors.As(err, &failed) {
		return err
	}
	ctx = context.WithoutCancel(ctx)
	slog.Error("workflow: a case failed its check", "case", caseRef, "check", failed.what, "block", failed.block)
	if rerr := g.Auditor.ReportCase(ctx, caseRef); rerr != nil {
		slog.Error("workflow: the Auditor was not told of a case that failed its check", "case", caseRef, "err", rerr)
		err = errors.Join(err, rerr)
	}
	e := g.Who
	e.Time, e.Action, e.Target, e.Result = g.Now(), "case.check", caseRef, "refused"
	if qerr := auditlog.Queue(ctx, g.DB, e); qerr != nil {
		return fmt.Errorf("%w; and the refusal was not recorded: %w", err, qerr)
	}
	return err
}

// checked is a case that passed, with what a release needs of it.
type checked struct {
	Opened
	count ledger.CaseCount // the Auditor's; zero when it was not reached
	state State
	log   *cases.Log
}

// check asks the Auditor, then reads and checks the case in one transaction, which is always rolled back: what it
// writes are only the expected rows, in temporary tables. No row is ever repaired.
// Without rows the working rows are not compared: the caller saves a block next, and compares them then, under the
// ledger lock. reading says that the caller saves nothing: it is then not refused inside a maintenance window,
// with the Auditor's answer as without it.
func (g Guard) check(ctx context.Context, caseRef string, rows, reading bool) (checked, error) {
	fail := func(err error) (checked, error) { return checked{}, fmt.Errorf("workflow: open: %w", err) }
	var c checked
	// The Auditor is asked first, so that a block saved in between is not taken for a removed one.
	count, err := g.Auditor.CaseCount(ctx, caseRef)
	switch {
	case ctx.Err() != nil:
		return fail(ctx.Err())
	case err == nil:
		c.AuditorReached, c.count = true, count
	case !errors.Is(err, feed.ErrNoAnswer):
		return fail(failedCheck{what: "the Auditor's answer", cause: err})
	}
	// A hold is stored as soon as it is heard of, so that it stays when the Auditor cannot be reached.
	var holds HoldSet
	if c.AuditorReached {
		holds, err = g.heard(ctx, c.count)
		if reading && errors.Is(err, ErrWindow) {
			err = nil
		}
	} else {
		holds, err = StoredHolds(ctx, g.DB, g.Auditor)
	}
	if err != nil {
		return fail(err)
	}
	// The lists are read before the transaction: after this, no judgment of a signature needs the database.
	lists, err := g.Lists.Loaded(ctx)
	if err != nil {
		return fail(err)
	}
	tx, err := g.DB.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return fail(err)
	}
	defer tx.Rollback()

	if c.Blocks, err = ledger.CaseBlocks(ctx, tx, caseRef); err != nil {
		return fail(err)
	}
	if err := checkBytes(ctx, tx, c.Blocks); err != nil {
		return fail(err)
	}
	// c.count.Count is 0 when the Auditor was not reached.
	if n := c.count.Count; n > int64(len(c.Blocks)) {
		return fail(failedCheck{what: "a block the Auditor holds is missing", block: n})
	} else if n > 0 && c.Blocks[n-1].Code != c.count.LastCode {
		return fail(failedCheck{what: "the Auditor's copy of a block", block: c.Blocks[n-1].N})
	}
	awaiting, bad, err := g.Auditor.CaseReceipts(ctx, tx, caseRef)
	if err != nil {
		return fail(err)
	}
	if len(bad) > 0 {
		return fail(failedCheck{what: "a receipt", block: bad[0]})
	}
	c.Awaiting = awaiting
	if c.state, c.log, err = checkRules(ctx, tx, c.Blocks, g.Roots, lists, g.Auditor, c.AuditorReached); err != nil {
		return fail(err)
	}
	c.Held = c.state.Held || holds.Has(caseRef)
	if rows {
		if err := checkRows(ctx, tx, caseRef, c.Blocks); err != nil {
			return fail(err)
		}
	}
	return c, nil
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
		bad := failedCheck{what: "the chain of blocks", block: b.N}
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

// checkRules judges each block as it was judged when saved, signatures included, with the users as at that block,
// and returns the state of the case and its blocks as read.
//
// limit: every block of no case is read on each opening, and the user blocks among them are taken as checked when
// stored (users.HistoryOf); the Auditor's full check judges them. A hold block is judged by checkHold. auditor
// verifies the Auditor server's signature: of hold.placed when the Auditor was reached (when it was not, the stored
// list of holds decides), and of hold.ended always, as that one lifts a hold.
func checkRules(ctx context.Context, tx *sql.Tx, blocks []ledger.Block, roots *x509.CertPool, lists *auth.RevocationLists,
	auditor *feed.Sender, reached bool) (State, *cases.Log, error) {
	fail := func(err error) (State, *cases.Log, error) { return State{}, nil, err }
	lists = lists.ForSavedBlocks()
	h, err := userHistory(ctx, tx)
	if err != nil {
		return fail(err)
	}
	var s State
	prior := &cases.Log{}
	for _, raw := range blocks {
		b, err := cases.ReadBlock(raw)
		if err != nil {
			return fail(failedCheck{what: "the content of a block", block: raw.N})
		}
		after, hold := holdStep(s, b.Content, b.Envelope)
		if hold {
			err := checkHold(ctx, b.Content.Action, b.Content.Actor, b.Envelope, h, b.N, roots, lists)
			if err == nil && (reached && b.Content.Action == actionHoldPlaced || b.Content.Action == actionHoldEnded) {
				signed := false
				if len(b.Envelope.Signatures) == 1 {
					signed, err = auditor.SignedByAuditor(ctx, b.Envelope.Content, b.Envelope.Signatures[0], b.N)
				}
				if err == nil && !signed {
					err = errors.New("not signed by the Auditor server")
				}
			}
			if err != nil {
				return fail(failedCheck{what: "a hold block", block: b.N, cause: err})
			}
		} else {
			if after, err = checkStored(ctx, dataRules(fileStore{}), b, s, prior, h, roots, lists); err != nil {
				return fail(failedCheck{what: "the rules and signatures of a block", block: b.N})
			}
		}
		s = after
		prior.Add(b)
	}
	return s, prior, nil
}

// PrivatePathSQL puts the temporary tables of checkRows first for the rest of the transaction, whatever
// search_path the sign-in asked for. The Auditor knows this text: in the main database's command log, the
// temporary tables cover a change only after this exact statement (FR-ALR-02, SDS §6). Another text, or making
// the tables without it, would raise alerts.
const PrivatePathSQL = `SET LOCAL search_path TO pg_temp, public`

// checkRows builds the rows that the blocks give (WriteRows) in temporary tables and compares the working rows of
// the case with them, field by field.
//
// limit: three temporary tables are made for each opening. If that shows in the database's catalog, keep them for
// a connection and empty them.
func checkRows(ctx context.Context, tx *sql.Tx, caseRef string, blocks []ledger.Block) error {
	if _, err := tx.ExecContext(ctx, PrivatePathSQL); err != nil {
		return err
	}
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
		return failedCheck{what: "the working rows"}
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
			return failedCheck{what: "the working rows"}
		}
	}
	return nil
}

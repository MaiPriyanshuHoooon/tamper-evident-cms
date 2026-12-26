package auditor

// The court package's part that only the Auditor can give (FR-CRT-01, FR-CRT-05, FR-ALR-05, SDS §11): its signed
// statement of the case, its newest signed checkpoint and the audit paths of the blocks in it.

import (
	"context"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"slices"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditlog"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/courtpkg"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/merkle"
)

var errNoCheckpoint = errors.New("auditor: no signed checkpoint covers every block asked about")

// maxCourtRequest bounds the list of block numbers of one request.
const maxCourtRequest = 8 << 20

// courtAnswer states what this server holds of the case now. ns are ledger block numbers whose audit paths are
// wanted. A held case is ErrHeld. Only a checkpoint already signed by a full check is given, never a new one; it
// must cover every block of the case and every block asked about, or the answer is errNoCheckpoint.
//
// limit: every code up to the checkpoint is read and hashed for each export. Upgrade path: keep the subtree
// hashes of each checkpoint.
func (a *Auditor) courtAnswer(ctx context.Context, caseRef string, ns []int64) (ledger.CourtAnswer, error) {
	fail := func(err error) (ledger.CourtAnswer, error) {
		return ledger.CourtAnswer{}, fmt.Errorf("auditor: statement of case %q: %w", caseRef, err)
	}
	var out ledger.CourtAnswer
	// First, so that a held case is refused before anything else is read.
	incidents, err := a.incidentsOf(ctx, caseRef)
	if err != nil {
		return fail(err)
	}

	var blocks []ledger.Block
	var newest int64
	err = each(ctx, a.conn, func(rows *sql.Rows) error {
		b := ledger.Block{CaseRef: caseRef}
		var code []byte
		if err := rows.Scan(&b.N, &b.CaseSeq, &code, &b.Envelope); err != nil {
			return err
		}
		copy(b.Code[:], code)
		newest = max(newest, b.N)
		blocks = append(blocks, b)
		return nil
	}, `SELECT n, case_seq, code, envelope FROM public.blocks WHERE case_ref = $1 ORDER BY case_seq`, caseRef)
	if err != nil {
		return fail(err)
	}
	if len(blocks) == 0 {
		return fail(errors.New("no block of the case is held here"))
	}

	// Which records of the officers who signed were in force, from this server's own copy.
	var noCase []ledger.Block
	err = each(ctx, a.conn, func(rows *sql.Rows) error {
		var b ledger.Block
		if err := rows.Scan(&b.N, &b.Envelope); err != nil {
			return err
		}
		noCase = append(noCase, b)
		return nil
	}, `SELECT n, envelope FROM public.blocks WHERE case_ref IS NULL ORDER BY n`)
	if err != nil {
		return fail(err)
	}
	// Those who signed a change of this server's key are named too (ADR-049).
	var changes []ledger.Block
	for _, b := range noCase {
		e, err := ledger.ParseEnvelope(b.Envelope)
		if err != nil {
			return fail(err)
		}
		if actionName(e.Content) == ledger.ActionKeyChanged {
			changes = append(changes, b)
		}
	}
	signers, _, err := courtpkg.SignerBlocks(noCase, slices.Concat(blocks, changes))
	if err != nil {
		return fail(err)
	}

	// The checkpoint is read after the blocks: it can only be newer.
	checkpoints, err := readCheckpoints(ctx, a.conn, `ORDER BY id DESC LIMIT 1`)
	if err != nil {
		return fail(err)
	}
	if len(checkpoints) == 0 {
		return fail(errNoCheckpoint)
	}
	c := checkpoints[0]
	size := c.Size
	// After a change of key the statement and the checkpoint are both of the new one (ADR-049).
	keys, err := a.keys(ctx, a.conn)
	if err != nil {
		return fail(err)
	}
	key := a.private(keys.Last())
	if changes := keys.Changes(); key == nil || len(changes) > 0 && size < changes[len(changes)-1].N {
		return fail(errNoCheckpoint)
	}
	out.CheckpointSig = c.Sig
	for _, n := range ns {
		if n < 1 {
			return fail(fmt.Errorf("there is no block %d", n))
		}
		newest = max(newest, n)
	}
	if newest > size {
		return fail(errNoCheckpoint)
	}
	if out.Checkpoint, err = c.message(); err != nil {
		return fail(err)
	}

	codes := make([][]byte, 0, size)
	err = each(ctx, a.conn, func(rows *sql.Rows) error {
		var code []byte
		if err := rows.Scan(&code); err != nil {
			return err
		}
		codes = append(codes, code)
		return nil
	}, `SELECT code FROM public.blocks WHERE n <= $1 ORDER BY n`, size)
	if err != nil {
		return fail(err)
	}
	indices := make([]int, len(ns))
	for i, n := range ns {
		indices[i] = int(n - 1)
	}
	now, paths, err := merkle.InclusionProofs(codes, indices)
	if err != nil {
		return fail(err)
	}
	if int64(len(codes)) != size || now != c.Root {
		return fail(errors.New("this server's copy no longer matches its checkpoint"))
	}
	out.LedgerProofs = make([][]string, len(paths))
	for i, path := range paths {
		out.LedgerProofs[i] = make([]string, len(path))
		for j, h := range path {
			out.LedgerProofs[i][j] = hex.EncodeToString(h[:])
		}
	}

	caseRoot, _, err := courtpkg.CaseTree(caseRef, blocks)
	if err != nil {
		return fail(err)
	}
	// The holds are read again, after the time of the statement: one placed while the answer was made is in it,
	// or there is no statement.
	stated := a.now().UTC()
	if incidents, err = a.incidentsOf(ctx, caseRef); err != nil {
		return fail(err)
	}
	last := blocks[len(blocks)-1].Code
	statement := ledger.CaseStatement{Alg: ledger.Alg, Case: caseRef, Code: hex.EncodeToString(last[:]),
		Count: int64(len(blocks)), Root: hex.EncodeToString(caseRoot[:]), Time: stated.Format(time.RFC3339), Incidents: incidents,
		Users: courtpkg.Numbers(signers)}
	if out.Statement, err = statement.Bytes(); err != nil {
		return fail(err)
	}
	if out.StatementSig, err = key.sign(out.Statement); err != nil {
		return fail(err)
	}
	return out, nil
}

// incidentsOf lists every hold of the case and of the whole ledger with the record written for it, the oldest
// first. Differences of other cases are left out. A hold that lasts is ErrHeld.
func (a *Auditor) incidentsOf(ctx context.Context, caseRef string) ([]ledger.Incident, error) {
	holds, err := a.Holds(ctx)
	if err != nil {
		return nil, err
	}
	out := []ledger.Incident{}
	for _, h := range holds {
		if h.CaseRef != caseRef && h.CaseRef != wholeLedger {
			continue
		}
		if h.lifted().IsZero() {
			return nil, ErrHeld
		}
		record, _, err := a.newestRecord(ctx, a.conn, h.Alert)
		if err != nil {
			return nil, err
		}
		in := ledger.Incident{Alert: h.Alert, Case: h.CaseRef, Since: h.Since.Format(time.RFC3339),
			Account: record.Account, Session: record.Session, Cause: record.Cause, Restoration: record.Restoration}
		if !h.Released.IsZero() {
			in.Released = h.Released.Format(time.RFC3339)
		}
		if !h.Ended.IsZero() {
			in.Ended = h.Ended.Format(time.RFC3339)
		}
		var detail string
		if err := a.conn.QueryRowContext(ctx, `SELECT detail FROM public.alerts WHERE alert_no = $1`, h.Alert).Scan(&detail); err != nil {
			return nil, fmt.Errorf("read the alert: %w", err)
		}
		var diffs []Difference
		if err := json.Unmarshal([]byte(detail), &diffs); err != nil {
			return nil, fmt.Errorf("read the alert: %w", err)
		}
		for _, d := range diffs {
			if d.Case != caseRef && d.Case != "" {
				continue
			}
			x := ledger.IncidentDifference{Table: d.Table, Block: d.Block, What: d.What, Field: d.Field}
			if d.Case == caseRef {
				x.Right, x.Found = d.Right, d.Found
			}
			in.Differences = append(in.Differences, x)
		}
		out = append(out, in)
	}
	return out, nil
}

func (a *Auditor) postExport(w http.ResponseWriter, r *http.Request) {
	if !fromMain(w, r) {
		return
	}
	var body struct {
		Blocks []int64 `json:"blocks"`
		By     string  `json:"by"` // the officer who asks, as the main server says
		Role   string  `json:"role"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxCourtRequest)).Decode(&body); err != nil {
		http.Error(w, "the request could not be read", http.StatusBadRequest)
		return
	}
	answer, err := a.courtAnswer(r.Context(), r.PathValue("ref"), body.Blocks)
	if err == nil {
		// Recorded before it is given out: no statement leaves this server without an entry.
		ip, _, _ := net.SplitHostPort(r.RemoteAddr) // "" when there is no port
		err = a.logStatement(r.Context(), auditlog.Event{UserID: body.By, Role: body.Role, IP: ip}, answer.Statement)
	}
	switch {
	case errors.Is(err, ErrHeld):
		http.Error(w, err.Error(), http.StatusLocked)
	case errors.Is(err, errNoCheckpoint):
		http.Error(w, err.Error(), http.StatusConflict)
	case err != nil:
		log.Print(err)
		http.Error(w, "the case could not be stated", http.StatusInternalServerError)
	default:
		answerJSON(w, "the statement of a case", answer)
	}
}

// logStatement writes this server's own entry of a statement it has signed: the case, the number of blocks, the
// newest code (its first half), the time and who asked.
func (a *Auditor) logStatement(ctx context.Context, e auditlog.Event, statement []byte) error {
	var s ledger.CaseStatement
	if err := json.Unmarshal(statement, &s); err != nil {
		return fmt.Errorf("auditor: record the statement: %w", err)
	}
	e.Action, e.Target, e.Result = "case.statement", s.Case, fmt.Sprintf("ok: %d blocks, newest code %.32s", s.Count, s.Code)
	tx, err := a.conn.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return fmt.Errorf("auditor: record the statement: %w", err)
	}
	defer tx.Rollback() // no effect after Commit
	if err := a.recordOwn(ctx, tx, e); err != nil {
		return fmt.Errorf("auditor: record the statement: %w", err)
	}
	return tx.Commit()
}

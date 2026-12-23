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
	"net/http"
	"time"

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
	signers, _, err := courtpkg.SignerBlocks(noCase, blocks)
	if err != nil {
		return fail(err)
	}

	// The checkpoint is read after the blocks: it can only be newer.
	var size int64
	var root []byte
	var signed time.Time
	err = a.conn.QueryRowContext(ctx, `SELECT size, root, time, sig FROM public.checkpoints ORDER BY id DESC LIMIT 1`).
		Scan(&size, &root, &signed, &out.CheckpointSig)
	if errors.Is(err, sql.ErrNoRows) {
		return fail(errNoCheckpoint)
	}
	if err != nil {
		return fail(err)
	}
	for _, n := range ns {
		if n < 1 {
			return fail(fmt.Errorf("there is no block %d", n))
		}
		newest = max(newest, n)
	}
	if newest > size {
		return fail(errNoCheckpoint)
	}
	c := Checkpoint{Size: size, Root: [32]byte(root), Time: signed}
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
	last := blocks[len(blocks)-1].Code
	statement := ledger.CaseStatement{Alg: ledger.Alg, Case: caseRef, Code: hex.EncodeToString(last[:]),
		Count: int64(len(blocks)), Root: hex.EncodeToString(caseRoot[:]), Time: a.now().UTC().Format(time.RFC3339), Incidents: incidents,
		Users: courtpkg.Numbers(signers)}
	if out.Statement, err = statement.Bytes(); err != nil {
		return fail(err)
	}
	if out.StatementSig, err = a.key.sign(out.Statement); err != nil {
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
		if h.Released.IsZero() {
			return nil, ErrHeld
		}
		record, _, err := a.newestRecord(ctx, h.Alert)
		if err != nil {
			return nil, err
		}
		in := ledger.Incident{Alert: h.Alert, Case: h.CaseRef, Since: h.Since.Format(time.RFC3339),
			Released: h.Released.Format(time.RFC3339),
			Account:  record.Account, Session: record.Session, Cause: record.Cause, Restoration: record.Restoration}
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
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxCourtRequest)).Decode(&body); err != nil {
		http.Error(w, "the request could not be read", http.StatusBadRequest)
		return
	}
	answer, err := a.courtAnswer(r.Context(), r.PathValue("ref"), body.Blocks)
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

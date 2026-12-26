package auditor

// The check of one case that the Auditor asks for (F6.19). It applies the rules of the running checks to that case
// alone and writes no rule of its own: its blocks as the full check reads them (fullcheck.go), the last
// checkpoint, the case tables as a comparison sees them (compare.go) and its files as the nightly check reads them
// (filecheck.go). What differs is alerted and held as those checks alert and hold it.

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"net/http"
	"slices"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditlog"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/cases"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/merkle"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/rowcheck"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/storage"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/users"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/workflow"
)

// The parts of the check of one case, in the order they run.
const (
	partRecords = iota
	partSignatures
	partCheckpoint
	partTables
	partFiles
)

// The result of a part.
const (
	partWaiting    = "waiting"
	partRunning    = "running"
	partMatch      = "match"
	partMismatch   = "mismatch"
	partNotChecked = "not_checked"
)

// VerificationPart is one part of the check of a case. Notes say what was not checked and why.
type VerificationPart struct {
	Key    string     `json:"key"`
	Result string     `json:"result"`
	Time   *time.Time `json:"time"` // when it ended
	Notes  []string   `json:"notes"`
	Done   int        `json:"done"` // files read, of total
	Total  int        `json:"total"`
}

// Verification is the check of one case. It holds results, never evidence.
type Verification struct {
	Case        string             `json:"case"`
	By          string             `json:"by"`
	Asked       time.Time          `json:"asked"`
	Finished    *time.Time         `json:"finished"`
	Failed      bool               `json:"failed"` // it could not be finished
	Parts       []VerificationPart `json:"parts"`
	Differences []Difference       `json:"differences"`
}

func newVerification(by, caseRef string, now time.Time) *Verification {
	v := &Verification{Case: caseRef, By: by, Asked: now.UTC().Truncate(time.Second), Differences: []Difference{}}
	for _, key := range []string{"records", "signatures", "checkpoint", "tables", "files"} {
		v.Parts = append(v.Parts, VerificationPart{Key: key, Result: partWaiting, Notes: []string{}})
	}
	return v
}

// set changes v while no page reads it. After the check has ended nothing changes it: a read of hung storage may
// come back late.
func (a *Auditor) set(v *Verification, do func()) {
	a.jobMu.Lock()
	defer a.jobMu.Unlock()
	if v.Finished == nil {
		do()
	}
}

// end gives a part its result: a part with a difference is a mismatch, whatever else was not checked.
func (a *Auditor) end(v *Verification, part int, checked bool, diffs []Difference, notes ...string) {
	at := a.now().UTC().Truncate(time.Second)
	a.set(v, func() {
		p := &v.Parts[part]
		p.Time = &at
		p.Notes = append(p.Notes, notes...)
		switch {
		case len(diffs) > 0:
			p.Result = partMismatch
		case checked:
			p.Result = partMatch
		default:
			p.Result = partNotChecked
		}
		v.Differences = append(v.Differences, diffs...)
	})
}

var errNoCase = errors.New("auditor: no record of this case is held here")

func (a *Auditor) holdsCase(ctx context.Context, caseRef string) error {
	var held bool
	if cases.ValidRef(caseRef) {
		if err := a.conn.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM public.blocks WHERE case_ref = $1)`, caseRef).
			Scan(&held); err != nil {
			return fmt.Errorf("auditor: look for case %q: %w", caseRef, err)
		}
	}
	if !held {
		return errNoCase
	}
	return nil
}

// VerifyCase checks the case caseRef for the Auditor by. main is signed in as cms_auditor_ro; nil says that the
// main server cannot be read. An error means that the check could not be finished.
func (a *Auditor) VerifyCase(ctx context.Context, main *sql.DB, by, caseRef string) (Verification, error) {
	if err := a.holdsCase(ctx, caseRef); err != nil {
		return Verification{}, err
	}
	v := newVerification(by, caseRef, a.now())
	err := a.verify(ctx, main, v)
	return *v, err
}

// runVerification does the check that the pages asked for. Watch calls it.
func (a *Auditor) runVerification(ctx context.Context, main *sql.DB) {
	a.jobMu.Lock()
	v := a.job
	a.jobMu.Unlock()
	if err := a.verify(ctx, main, v); err != nil && ctx.Err() == nil {
		log.Printf("cms-auditor: the check of case %q did not finish: %v", v.Case, err)
	}
}

// verify runs every part of v, writes it to the audit log and ends it.
func (a *Auditor) verify(ctx context.Context, main *sql.DB, v *Verification) error {
	err := a.verifyParts(ctx, main, v)
	at := a.now().UTC().Truncate(time.Second)
	differences, notChecked := 0, 0
	a.set(v, func() {
		for _, p := range v.Parts {
			if p.Result == partNotChecked {
				notChecked++
			}
		}
		differences = len(v.Differences)
	})
	result := "ok"
	if err != nil {
		result = "failed"
	}
	// The entry first: who sees a finished check finds it in the audit log. Without the entry the check is shown
	// as one that could not be finished.
	noted := a.noteVerification(context.WithoutCancel(ctx), auditlog.Event{UserID: v.By,
		Role: string(auth.Auditor), Target: v.Case, Result: result,
		Action: fmt.Sprintf("case.verified differences=%d not_checked=%d", differences, notChecked)})
	a.set(v, func() { v.Failed, v.Finished = err != nil || noted != nil, &at })
	return errors.Join(err, noted)
}

func (a *Auditor) noteVerification(ctx context.Context, e auditlog.Event) error {
	tx, err := a.conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() // no effect after Commit
	if err := a.recordOwn(ctx, tx, e); err != nil {
		return err
	}
	return tx.Commit()
}

func (a *Auditor) verifyParts(ctx context.Context, main *sql.DB, v *Verification) error {
	run, cancel := context.WithTimeout(ctx, fullLimit)
	defer cancel()
	start := func(part int) { a.set(v, func() { v.Parts[part].Result = partRunning }) }

	start(partRecords)
	c, err := a.verifyCopy(run, v.Case)
	if err != nil {
		return err
	}
	a.end(v, partRecords, true, c.records)
	a.end(v, partCheckpoint, c.proved, c.proof, c.proofNotes...)

	start(partTables)
	tables, receipts, loss, why, err := a.verifyTables(run, main, v.Case, c)
	if err != nil {
		return err
	}
	var notes, noReceipts []string
	if why != "" {
		notes, noReceipts = []string{why}, []string{"The receipts that the main server keeps were not checked."}
	}
	a.end(v, partSignatures, true, append(c.signatures, receipts...), noReceipts...)
	a.end(v, partTables, why == "", tables, notes...)

	// A fault of the own copy is no loss of the main server.
	if len(c.records)+len(c.signatures)+len(c.proof) > 0 {
		loss = 0
	}
	found := slices.Concat(c.records, c.signatures, c.proof, tables, receipts)
	if len(found) > 0 {
		if err := a.alertCase(run, c.blocks, found, loss); err != nil {
			return err
		}
	}

	start(partFiles)
	// A file is alerted and holds its cases as it is read.
	return within(ctx, fileRunLimit, hungGrace, func(ctx context.Context) error { return a.verifyFiles(ctx, v, c.ofCase) })
}

// caseCopy is what the Auditor's own copy gave for one case.
type caseCopy struct {
	blocks                     int64          // the last block of the copy
	ofCase                     []ledger.Block // the blocks of the case
	records, signatures, proof []Difference
	proved                     bool // a signed checkpoint covers a block of the case
	proofNotes                 []string
}

// verifyCopy checks the blocks of the case and those of no case, which say who held which certificate.
func (a *Auditor) verifyCopy(ctx context.Context, caseRef string) (c caseCopy, err error) {
	if c.blocks, err = a.lastBlock(ctx); err != nil {
		return c, err
	}
	fault := func(block int64, ref, what, field, right, found string) {
		d := Difference{Table: tableCopy, Block: block, Case: ref, What: what, Field: field, Right: right, Found: found}
		if field == "receipt" {
			c.signatures = append(c.signatures, d)
		} else {
			c.records = append(c.records, d)
		}
	}
	var noCase []ledger.Block
	var toSign []signed
	err = each(ctx, a.conn, func(rows *sql.Rows) error {
		var i int64
		var h head
		var envelope, receipted, before []byte
		var held bool
		if err := rows.Scan(&i, &h.caseRef, &h.caseSeq, &h.actionID, &h.alg, &h.code, &envelope, &receipted, &held,
			&before); err != nil {
			return err
		}
		e, b, ok := checkOwnBlock(i, h, envelope, receipted, held, fault)
		b.N, b.CaseRef, b.Envelope = i, h.caseRef.String, envelope
		if h.caseRef.Valid {
			c.ofCase = append(c.ofCase, b)
			if h.caseSeq.Int64 != int64(len(c.ofCase)) {
				fault(i, caseRef, whatMissing, "case_seq", fmt.Sprint(len(c.ofCase)), fmt.Sprint(h.caseSeq.Int64))
			}
		} else {
			noCase = append(noCase, b)
		}
		if !ok {
			return nil
		}
		var prev [32]byte // all zeros before block 1
		copy(prev[:], before)
		switch {
		case i > 1 && before == nil:
			fault(i-1, "", whatMissing, "", "", "")
		case e.Prev != prev:
			fault(i, h.caseRef.String, whatChanged, "prev", hex.EncodeToString(prev[:]), hex.EncodeToString(e.Prev[:]))
		}
		if h.caseRef.Valid && len(e.Signatures) > 0 {
			toSign = append(toSign, signed{n: i, caseRef: caseRef, envelope: e})
		}
		return nil
	}, `SELECT b.n, b.case_ref, b.case_seq, b.action_id, b.alg, b.code, b.envelope, r.code, h.n IS NOT NULL, p.code
		FROM public.blocks b LEFT JOIN public.receipts r ON r.n = b.n LEFT JOIN public.held_blocks h ON h.n = b.n
		LEFT JOIN public.blocks p ON p.n = b.n - 1
		WHERE b.n <= $1 AND (b.case_ref IS NULL OR b.case_ref = $2) ORDER BY b.case_ref NULLS FIRST, b.case_seq, b.n`,
		c.blocks, caseRef)
	if err != nil {
		return c, fmt.Errorf("read own blocks: %w", err)
	}

	history, _, err := users.Registered(noCase)
	if err != nil {
		fault(0, "", whatChanged, "user blocks", "", "")
	}
	lists, err := a.lists.Loaded(ctx)
	if err != nil {
		return c, err
	}
	keys, err := a.keys(ctx, a.conn)
	if err != nil {
		return c, err
	}
	for _, j := range toSign {
		if what := a.signatureFault(ctx, lists, history, keys, j); what != "" {
			c.signatures = append(c.signatures, Difference{Table: tableBlocks, Block: j.n, Case: caseRef, What: what,
				Field: fieldSignature})
		}
	}
	return c, a.proveCase(ctx, caseRef, &c)
}

// proveCase checks that each block of the case, hashed from its bytes, is in the newest signed checkpoint: its
// Merkle proof must give the signed root.
func (a *Auditor) proveCase(ctx context.Context, caseRef string, c *caseCopy) error {
	last, err := readCheckpoints(ctx, a.conn, `ORDER BY id DESC LIMIT 1`)
	if err != nil {
		return err
	}
	if len(last) == 0 {
		c.proofNotes = []string{"Not checked: no checkpoint has been signed yet. The hourly full check signs one."}
		return nil
	}
	point := last[0]
	root := hex.EncodeToString(point.Root[:])
	differs := func(block int64, ref, found string) {
		c.proof = append(c.proof, Difference{Table: tableCopy, Block: block, Case: ref, What: whatChanged,
			Field: "checkpoint", Right: root, Found: found})
	}
	keys, err := a.keys(ctx, a.conn)
	if err != nil {
		return err
	}
	signedHere, err := point.signedBy(keys)
	if err != nil {
		return err
	}
	if !signedHere {
		differs(point.Size, "", "the checkpoint is not signed with this server's key")
		return nil
	}
	if point.Size > c.blocks {
		differs(point.Size, "", fmt.Sprintf("only %d blocks", c.blocks))
		return nil
	}
	own, err := a.ownHeads(ctx, point.Size)
	if err != nil {
		return err
	}
	codes := make([][]byte, len(own))
	for i := range own {
		codes[i] = own[i].code
	}
	var indices []int
	var covered []ledger.Block
	for _, b := range c.ofCase {
		if b.N <= point.Size {
			indices, covered = append(indices, int(b.N-1)), append(covered, b)
		}
	}
	if newer := len(c.ofCase) - len(covered); newer > 0 {
		c.proofNotes = append(c.proofNotes, fmt.Sprintf(
			"Not checked: %d of the %d records of the case are newer than the last checkpoint.", newer, len(c.ofCase)))
	}
	if len(covered) == 0 {
		return nil
	}
	c.proved = true
	_, paths, err := merkle.InclusionProofs(codes, indices)
	if err != nil {
		return fmt.Errorf("proofs of case %q: %w", caseRef, err)
	}
	for i, b := range covered {
		leaf := sha256.Sum256(b.Envelope)
		if merkle.VerifyInclusion(leaf[:], indices[i], int(point.Size), paths[i], point.Root) != nil {
			differs(b.N, caseRef, "the proof does not give the signed root")
		}
	}
	return nil
}

// verifyTables compares the rows that the Auditor's blocks of the case give with those of the main server, in one
// snapshot, and judges its ledger rows and receipts as a comparison does. loss is lossAtEnd of the whole ledger;
// why says why nothing was compared.
func (a *Auditor) verifyTables(ctx context.Context, main *sql.DB, caseRef string, c caseCopy) (tables, receipts []Difference,
	loss int64, why string, err error) {
	const unreachable = "Not checked: the main server could not be read."
	if main == nil {
		return nil, nil, 0, unreachable, nil
	}
	tx, err := a.conn.BeginTx(ctx, nil)
	if err != nil {
		return nil, nil, 0, "", err
	}
	defer tx.Rollback() // nothing is kept: the rows are built only to be compared
	// The working place of the full check, which therefore waits.
	if err := lock(ctx, tx, lockFull); err != nil {
		return nil, nil, 0, "", err
	}
	if err := clearRows(ctx, tx, rebuilt); err != nil {
		return nil, nil, 0, "", err
	}
	steps, err := a.windowSteps(ctx, a.conn)
	if err != nil {
		return nil, nil, 0, "", err
	}
	own, err := a.ownHeads(ctx, c.blocks)
	if err != nil {
		return nil, nil, 0, "", err
	}
	read, cancel := context.WithTimeout(ctx, compareLimit)
	defer cancel()
	view, err := a.readMain(read, main, c.blocks, true)
	switch {
	case errors.Is(err, errPaused):
		return nil, nil, 0, "Not checked: a maintenance window is open.", nil
	case err != nil:
		log.Printf("cms-auditor: check of case %q: %v", caseRef, err)
		return nil, nil, 0, unreachable, nil
	}
	if _, err := tx.ExecContext(ctx, `SELECT set_config('search_path', $1, true)`, rebuilt); err != nil {
		return nil, nil, 0, "", err
	}
	bad, err := rowcheck.WriteCase(ctx, tx, c.ofCase, 0)
	if err != nil {
		return nil, nil, 0, "", fmt.Errorf("expected rows: %w", err)
	}
	diffs, err := a.against(ctx, tx, rebuilt, own, view)
	if err != nil {
		return nil, nil, 0, "", err
	}
	now, err := a.windowSteps(ctx, tx)
	if err != nil {
		return nil, nil, 0, "", err
	}
	if now != steps {
		return nil, nil, 0, "Not checked: a maintenance window opened or ended during the check.", nil
	}
	diffs = append(diffs, rowcheck.BadBlocks(bad, c.blocks)...)
	if loss, err = a.lossAtEnd(ctx, tx, rebuilt, c.blocks, view, diffs); err != nil {
		return nil, nil, 0, "", err
	}
	for _, d := range diffs {
		// Of this case, or of a table as a whole. What other cases show is for the checks of the whole ledger.
		switch {
		case d.Case != caseRef && (d.Case != "" || d.Block != 0 || d.Key != "" || d.Table == "users"):
		case d.Table == tableReceipts:
			receipts = append(receipts, d)
		default:
			tables = append(tables, d)
		}
	}
	return tables, receipts, loss, "", nil
}

// alertCase raises the alert and places the hold for what differs, as the checks do (record). It is not written
// down as a check: a release counts on checks of the whole ledger. A full check is asked for.
func (a *Auditor) alertCase(ctx context.Context, blocks int64, diffs []Difference, loss int64) error {
	diffs = slices.Clone(diffs)
	rowcheck.Sort(diffs)
	tx, err := a.conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() // no effect after Commit
	if err := lock(ctx, tx, lockRows); err != nil {
		return err
	}
	if _, err := a.record(ctx, tx, kindFull, blocks, blocks, nil, nil, diffs, true, loss); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	log.Printf("cms-auditor: alert: the check of one case found %d differences", len(diffs))
	a.askFullCheck()
	return nil
}

// verifyFiles reads the files of the case from the storage, one at a time.
func (a *Auditor) verifyFiles(ctx context.Context, v *Verification, blocks []ledger.Block) error {
	notChecked := func(why string) error {
		a.end(v, partFiles, false, nil, why)
		return nil
	}
	if a.FilesDir == "" {
		return notChecked("Not checked: no evidence storage is set on this server.")
	}
	shas, err := workflow.NamedFiles(blocks)
	if err != nil {
		log.Printf("cms-auditor: check of case %q: %v", v.Case, err)
		return notChecked("Not checked: the list of files could not be read from the records.")
	}
	named, unread := a.namedFiles(ctx)
	if named == nil {
		return unread
	}
	if _, err := a.lookAtStore(ctx, a.FilesDir, false, named); err != nil {
		log.Printf("cms-auditor: check of case %q: %v", v.Case, err)
		return notChecked("Not checked: the evidence storage could not be read.")
	}
	a.set(v, func() { v.Parts[partFiles].Total = len(shas) })
	pace := storage.NewPace(ctx)
	var diffs []Difference
	erased := 0
	for i, sha := range shas {
		name := hex.EncodeToString(sha[:])
		read, _, err := a.readFiles(ctx, pace, a.FilesDir, false, []string{name}, named)
		if err != nil {
			return err
		}
		if len(read) == 0 { // ordered to be erased, and gone
			erased++
		} else if read[0].Result != resultOK {
			diffs = append(diffs, Difference{Table: tableFiles, Key: name, Case: v.Case, What: read[0].Result})
		}
		a.set(v, func() { v.Parts[partFiles].Done = i + 1 })
	}
	var notes []string
	if len(shas) == 0 {
		notes = append(notes, "The records of the case name no file.")
	}
	if erased > 0 {
		notes = append(notes, fmt.Sprintf("%d files were erased by a valid order and were not read.", erased))
	}
	if a.SecondDir != "" {
		notes = append(notes, "Not checked: the copies in the second store. The nightly check reads them.")
	}
	a.end(v, partFiles, true, diffs, notes...)
	return nil
}

// ---- the pages

func (a *Auditor) pageVerify(*http.Request) (any, error) {
	a.jobMu.Lock()
	defer a.jobMu.Unlock()
	var out *Verification
	if a.job != nil {
		one := *a.job
		one.Parts, one.Differences = slices.Clone(one.Parts), slices.Clone(one.Differences)
		out = &one
	}
	return map[string]any{"check": out}, nil
}

// postVerify asks the running watch for the check of one case. One runs at a time.
func (a *Auditor) postVerify(w http.ResponseWriter, r *http.Request, sess *auth.Session) {
	var f struct {
		Case string `json:"case"`
	}
	if !readBody(w, r, &f) {
		return
	}
	err := a.holdsCase(r.Context(), f.Case)
	if errors.Is(err, errNoCase) {
		err = pageError{http.StatusNotFound, "no_case", "The Auditor server holds no record of this case."}
	}
	if err != nil {
		answerError(w, err)
		return
	}
	auditlog.About(r.Context(), "", f.Case)
	a.jobMu.Lock()
	busy := a.job != nil && a.job.Finished == nil
	if !busy {
		a.job = newVerification(sess.UserID, f.Case, a.now())
	}
	a.jobMu.Unlock()
	if busy {
		answerError(w, pageError{http.StatusConflict, "busy", "A case is being checked. Wait until that check has finished."})
		return
	}
	a.verifyAsked <- struct{}{}         // room for one, and no other is asked for while one is not finished
	w.WriteHeader(http.StatusNoContent) // the pages take an empty answer only as 204
}

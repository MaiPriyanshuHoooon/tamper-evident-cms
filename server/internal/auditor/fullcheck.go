package auditor

// The full check of SDS §5.3 (FR-AUD-02): the Auditor's own copy (chain, signatures, last checkpoint), then the
// main database against it, and a signed checkpoint of the copy.

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"runtime"
	"slices"
	"sync"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/merkle"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/rowcheck"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/users"
)

const (
	fieldSignature = "signature"
	// whatWithdrawn is a signature that was good when its block was saved and is doubtful only because a list of
	// cancelled DSCs that came later withdraws the certificate from before (D-62, Q23). Nothing can be restored, so
	// it is alerted and holds nothing.
	whatWithdrawn = "withdrawn_later"
)

// Checkpoint is the Auditor's signed statement of its own copy at one moment.
type Checkpoint struct {
	Size int64
	Root [32]byte // Merkle root of the first Size block codes
	Time time.Time
	Sig  []byte // ECDSA P-256 over SHA-256 of message, ASN.1
	// The audit log at that moment: its number of entries and the code of the newest; 0 and nil when it was empty.
	AuditEntries int64
	AuditCode    []byte
}

// body is what the checkpoint states.
func (c Checkpoint) body() ledger.CheckpointBody {
	return ledger.CheckpointBody{Alg: ledger.Alg, Root: hex.EncodeToString(c.Root[:]), Size: c.Size,
		Time: c.Time.UTC().Format(time.RFC3339), AuditEntries: c.AuditEntries, AuditCode: hex.EncodeToString(c.AuditCode)}
}

// message is the canonical JSON that is signed.
func (c Checkpoint) message() ([]byte, error) {
	raw, err := json.Marshal(c.body())
	if err != nil {
		return nil, err
	}
	return ledger.Canonical(raw)
}

// signedBy tells whether the checkpoint carries the signature of the key that counted when it was made.
func (c Checkpoint) signedBy(keys ledger.Keys) (bool, error) {
	msg, err := c.message()
	if err != nil {
		return false, fmt.Errorf("checkpoint: %w", err)
	}
	return keys.Signed(msg, c.Sig, c.Size, c.Time), nil
}

// readCheckpoints reads stored checkpoints; rest orders and limits them.
func readCheckpoints(ctx context.Context, q querier, rest string) ([]Checkpoint, error) {
	var out []Checkpoint
	err := each(ctx, q, func(rows *sql.Rows) error {
		var c Checkpoint
		var root []byte
		var entries sql.NullInt64
		if err := rows.Scan(&c.Size, &root, &c.Time, &c.Sig, &entries, &c.AuditCode); err != nil {
			return err
		}
		copy(c.Root[:], root)
		c.Time, c.AuditEntries = c.Time.UTC(), entries.Int64
		out = append(out, c)
		return nil
	}, `SELECT size, root, time, sig, audit_entries, audit_code FROM public.checkpoints `+rest)
	if err != nil {
		return nil, fmt.Errorf("auditor: read checkpoints: %w", err)
	}
	return out, nil
}

// Checkpoints returns the stored checkpoints, the oldest first.
func (a *Auditor) Checkpoints(ctx context.Context) ([]Checkpoint, error) {
	return readCheckpoints(ctx, a.conn, `ORDER BY id`)
}

// Check runs the full check. An error means that it could not finish. Differences are in the result, with their
// alert stored. A checkpoint is signed unless the Auditor's own copy fails; then the main database is not
// compared with it, and the differences have the table "auditor_copy".
func (a *Auditor) Check(ctx context.Context, main *sql.DB) (Result, error) {
	fail := func(err error) (Result, error) { return Result{}, fmt.Errorf("auditor: full check: %w", err) }
	if err := a.EndWindows(ctx); err != nil {
		return fail(err)
	}
	tx, err := a.conn.BeginTx(ctx, nil)
	if err != nil {
		return fail(err)
	}
	defer tx.Rollback() // no effect after Commit
	if err := lock(ctx, tx, lockFull); err != nil {
		return fail(err)
	}
	// The last check written before this one reads anything: see overtaken.
	var began int64
	if err := a.conn.QueryRowContext(ctx, `SELECT coalesce(max(id), 0) FROM public.checks`).Scan(&began); err != nil {
		return fail(err)
	}
	n, err := a.lastBlock(ctx)
	if err != nil {
		return fail(err)
	}
	// Counted before the lists are read: a list that arrives during the check is taken up by the next one.
	var lists int64
	if err := a.conn.QueryRowContext(ctx, `SELECT count(*) FROM public.revocation_lists`).Scan(&lists); err != nil {
		return fail(err)
	}
	copyDiffs, signatures, err := a.checkCopy(ctx, n, lists)
	if err != nil {
		return fail(err)
	}
	own, err := a.ownHeads(ctx, n)
	if err != nil {
		return fail(err)
	}

	// As the windows stood before the main server was read: see below.
	steps, err := a.windowSteps(ctx, a.conn)
	if err != nil {
		return fail(err)
	}

	res := Result{Blocks: n}
	var view mainView
	// In a maintenance window the main server is not compared; the copy and the audit log still are checked.
	paused := false
	if len(copyDiffs) > 0 {
		rowcheck.Sort(copyDiffs)
		res.Differences = copyDiffs
	} else {
		// Signed whether or not the main server matches (SDS §5.3 step 7), and kept even if it cannot be read.
		_, root := view.roots(own)
		if err := a.checkpoint(ctx, n, [32]byte(root)); err != nil {
			return fail(err)
		}
		v, err := a.readMain(ctx, main, n, true)
		if paused = errors.Is(err, errPaused); paused {
			res.Differences = signatures
			rowcheck.Sort(res.Differences)
		} else if err != nil {
			return fail(err)
		} else {
			view = *v
			if err := clearRows(ctx, tx, rebuilt); err != nil {
				return fail(err)
			}
			unworked, err := a.writeRows(ctx, tx, rebuilt, 0, n, nil)
			if err != nil {
				return fail(err)
			}
			diffs, err := a.against(ctx, tx, rebuilt, own, &view)
			if err != nil {
				return fail(err)
			}
			rows, err := a.unexplained(ctx, view.erased)
			if err != nil {
				return fail(err)
			}
			res.Waiting = int64(len(view.waiting))
			res.Differences = append(append(append(diffs, rows...), signatures...), rowcheck.BadBlocks(unworked, n)...)
			rowcheck.Sort(res.Differences)
		}
	}

	var loss int64
	if len(copyDiffs) == 0 && !paused {
		// Before the audit log: a difference of that spoils the finding below.
		if loss, err = a.lossAtEnd(ctx, tx, rebuilt, n, &view, res.Differences); err != nil {
			return fail(err)
		}
	}

	logDiffs, err := a.checkAuditLog(ctx)
	if err != nil {
		return fail(err)
	}
	if len(logDiffs) > 0 {
		loss = 0
	}
	res.Differences = append(res.Differences, logDiffs...)
	rowcheck.Sort(res.Differences)

	if err := lock(ctx, tx, lockRows); err != nil {
		return fail(err)
	}
	if len(copyDiffs) == 0 && !paused {
		// The rows built now take the place of the kept ones: a kept row is not trusted for ever.
		if err := clearRows(ctx, tx, kept); err != nil {
			return fail(err)
		}
		for _, t := range rowcheck.Tables {
			if _, err := tx.ExecContext(ctx, `INSERT INTO `+kept+`.`+t.Name+` SELECT * FROM `+rebuilt+`.`+t.Name); err != nil {
				return fail(err)
			}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE expected.built SET n = $1`, n); err != nil {
			return fail(err)
		}
		if err := clearRows(ctx, tx, rebuilt); err != nil {
			return fail(err)
		}
	}
	rootMain, rootAuditor := view.roots(own)
	// A fault of the own copy stops every release anyway, and the main server is then not compared.
	late := false
	if len(copyDiffs) == 0 && !paused {
		if late, err = overtaken(ctx, tx, began, res.Differences); err != nil {
			return fail(err)
		}
		// A window that opened or ended meanwhile: this check may have read the main server before the update,
		// and written down as made it would close the window.
		now, err := a.windowSteps(ctx, tx)
		if err != nil {
			return fail(err)
		}
		late = late || now != steps
	}
	if _, err := a.record(ctx, tx, kindFull, n, view.newest(n), rootMain, rootAuditor, res.Differences, late || paused, loss); err != nil {
		return fail(err)
	}
	if !late && !paused && !slices.ContainsFunc(res.Differences, func(d Difference) bool { return !forGood(d) }) {
		if err := a.noteWhole(ctx, tx, n, &view); err != nil {
			return fail(err)
		}
	}
	if len(res.Differences) == 0 && !paused {
		if _, err := tx.ExecContext(ctx, `INSERT INTO public.signature_checks (blocks, lists) VALUES ($1, $2)`, n, lists); err != nil {
			return fail(err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fail(err)
	}
	if late {
		a.askFullCheck() // one that counts
	}
	return res, nil
}

// overtaken tells whether a comparison that was written down after check number began, while a full check ran,
// found a difference that the full check did not: the main server changed after the full check had read it. tx
// holds lockRows.
func overtaken(ctx context.Context, tx *sql.Tx, began int64, diffs []Difference) (yes bool, err error) {
	err = each(ctx, tx, func(rows *sql.Rows) error {
		var detail string
		if err := rows.Scan(&detail); err != nil {
			return err
		}
		var found []Difference
		if err := json.Unmarshal([]byte(detail), &found); err != nil {
			return err
		}
		yes = yes || slices.ContainsFunc(found, func(d Difference) bool { return !slices.Contains(diffs, d) })
		return nil
	}, `SELECT al.detail FROM public.checks c JOIN public.alerts al ON al.alert_no = c.alert_no WHERE c.id > $1`, began)
	return yes, err
}

// checkpoint signs and stores a checkpoint of the first size blocks.
func (a *Auditor) checkpoint(ctx context.Context, size int64, root [32]byte) error {
	c := Checkpoint{Size: size, Root: root, Time: a.now().UTC().Truncate(time.Second)}
	// The newest head: it is stored with its entries, so it is the log as it is now.
	err := a.conn.QueryRowContext(ctx, `SELECT entries, code FROM public.audit_heads ORDER BY id DESC LIMIT 1`).
		Scan(&c.AuditEntries, &c.AuditCode)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("checkpoint: read the audit log: %w", err)
	}
	msg, err := c.message()
	if err != nil {
		return fmt.Errorf("checkpoint: %w", err)
	}
	key, err := a.signer(ctx)
	if errors.Is(err, errNoKey) {
		return nil // the check goes on; a checkpoint is signed again once the change of key is recorded
	}
	if err != nil {
		return err
	}
	if c.Sig, err = key.sign(msg); err != nil {
		return fmt.Errorf("sign the checkpoint: %w", err)
	}
	var entries any // NULL, as the code, for an empty log
	if c.AuditEntries > 0 {
		entries = c.AuditEntries
	}
	if _, err := a.conn.ExecContext(ctx, `INSERT INTO public.checkpoints (size, alg, root, time, sig, audit_entries, audit_code)
		VALUES ($1, 'SHA-256', $2, $3, $4, $5, $6)`, c.Size, c.Root[:], c.Time, c.Sig, entries, c.AuditCode); err != nil {
		return fmt.Errorf("store the checkpoint: %w", err)
	}
	return nil
}

// signed is one block whose signatures are to be checked.
type signed struct {
	n           int64
	caseRef     string
	envelope    ledger.Envelope
	user        [32]byte // the certificate of a user block's actor
	isUserBlock bool
}

// checkCopy checks the Auditor's own blocks 1 to n: each against its code, its columns and its receipt, the
// chain, the signed checkpoint, and every signature added since the last full check that matched. When a list of
// cancelled DSCs has been stored since then (lists is their number now), every signature is checked again. copyDiffs are
// faults of the copy itself. signatures are blocks whose signature does not hold: the copy is as received, so
// they do not stop the checkpoint.
//
// limit: every block is read and hashed each time, and one Merkle root is worked out over all. After a finding,
// every signature is checked again each time, as no check matches.
func (a *Auditor) checkCopy(ctx context.Context, n, stored int64) (copyDiffs, signatures []Difference, err error) {
	var matched int64
	if err := a.conn.QueryRowContext(ctx, `SELECT coalesce(max(blocks), 0) FROM public.signature_checks WHERE lists = $1`, stored).
		Scan(&matched); err != nil {
		return nil, nil, err
	}
	lists, err := a.lists.Loaded(ctx) // once for the whole check
	if err != nil {
		return nil, nil, err
	}
	fault := func(block int64, caseRef, what, field, right, found string) {
		copyDiffs = append(copyDiffs, Difference{Table: tableCopy, Block: block, Case: caseRef, What: what, Field: field,
			Right: right, Found: found})
	}

	keys, err := a.keys(ctx, a.conn)
	if err != nil {
		return nil, nil, err
	}

	// Signatures are checked beside the reading, one worker for each processor.
	var (
		history users.History
		jobs    = make(chan signed, 64)
		mu      sync.Mutex
		workers sync.WaitGroup
	)
	for range runtime.NumCPU() {
		workers.Go(func() {
			for j := range jobs {
				what := a.signatureFault(ctx, lists, history, keys, j)
				if what != "" {
					mu.Lock()
					signatures = append(signatures, Difference{Table: tableBlocks, Block: j.n, Case: j.caseRef,
						What: what, Field: fieldSignature})
					mu.Unlock()
				}
			}
		})
	}
	defer func() {
		if jobs != nil {
			close(jobs)
			workers.Wait()
		}
	}()

	codes := make([][]byte, n)
	prevs := make([][32]byte, n)
	var noCase []ledger.Block
	var certs map[int64][32]byte
	read := func(where string) error {
		return each(ctx, a.conn, func(rows *sql.Rows) error {
			var i int64
			var h head
			var envelope, receipted []byte
			var held bool
			if err := rows.Scan(&i, &h.caseRef, &h.caseSeq, &h.actionID, &h.alg, &h.code, &envelope, &receipted, &held); err != nil {
				return err
			}
			codes[i-1] = h.code
			e, b, ok := checkOwnBlock(i, h, envelope, receipted, held, fault)
			if !ok {
				return nil
			}
			prevs[i-1] = e.Prev
			if b.CaseRef == "" {
				b.N = i
				noCase = append(noCase, b)
				return nil
			}
			if i > matched && len(e.Signatures) > 0 {
				jobs <- signed{n: i, caseRef: b.CaseRef, envelope: e}
			}
			return nil
		}, `SELECT b.n, b.case_ref, b.case_seq, b.action_id, b.alg, b.code, b.envelope, r.code, h.n IS NOT NULL
			FROM public.blocks b LEFT JOIN public.receipts r ON r.n = b.n LEFT JOIN public.held_blocks h ON h.n = b.n WHERE b.n BETWEEN 1 AND $1 AND `+where, n)
	}
	// The blocks of no case first: they say who held which certificate.
	if err := read(`b.case_ref IS NULL ORDER BY b.n`); err != nil {
		return nil, nil, fmt.Errorf("read own blocks: %w", err)
	}
	if history, certs, err = users.Registered(noCase); err != nil {
		fault(0, "", whatChanged, "user blocks", "", "")
	}
	for _, b := range noCase {
		cert, isUser := certs[b.N]
		e, err := ledger.ParseEnvelope(b.Envelope)
		if err != nil {
			return nil, nil, err
		}
		if b.N > matched && len(e.Signatures) > 0 {
			jobs <- signed{n: b.N, envelope: e, user: cert, isUserBlock: isUser}
		}
	}
	if err := read(`b.case_ref IS NOT NULL ORDER BY b.case_ref, b.case_seq`); err != nil {
		return nil, nil, fmt.Errorf("read own blocks: %w", err)
	}
	close(jobs)
	workers.Wait()
	jobs = nil

	var last [32]byte
	for i, code := range codes {
		if code == nil {
			fault(int64(i+1), "", whatMissing, "", "", "")
		} else if prevs[i] != last && len(copyDiffs) == 0 {
			fault(int64(i+1), "", whatChanged, "prev", hex.EncodeToString(last[:]), hex.EncodeToString(prevs[i][:]))
		}
		last = [32]byte{}
		copy(last[:], code)
	}
	if err := a.checkLastCheckpoint(ctx, codes, fault); err != nil {
		return nil, nil, err
	}
	return copyDiffs, signatures, nil
}

// signatureFault checks the signatures of one stored block: "" when they hold, whatWithdrawn or whatChanged.
func (a *Auditor) signatureFault(ctx context.Context, lists *auth.RevocationLists, history users.History,
	keys ledger.Keys, j signed) string {
	what := ""
	for _, s := range j.envelope.Signatures {
		// hold.placed and hold.ended are signed with this server's key, not by an officer.
		if serverSigned(actionName(j.envelope.Content)) {
			if !keys.SignedBy(j.envelope.Content, j.envelope.Signatures[0], j.n) {
				what = whatChanged
			}
			break
		}
		cert := j.user
		if !j.isUserBlock {
			u, _ := history.At(j.n, s.By) // no such user: no certificate matches
			cert = u.CertSHA256
		}
		later, err := a.signatureHolds(ctx, lists, s, j.envelope, cert)
		if err != nil {
			return whatChanged // worse than a later withdrawal of another signer
		}
		if later {
			what = whatWithdrawn
		}
	}
	return what
}

// faultFunc takes one fault of the Auditor's own copy.
type faultFunc = func(block int64, caseRef, what, field, right, found string)

// checkOwnBlock checks block i of the Auditor's copy against its code, its columns and its receipt. ok is false
// when its bytes are not those of block i, and nothing more can be read from them.
func checkOwnBlock(i int64, h head, envelope, receipted []byte, held bool, fault faultFunc) (e ledger.Envelope,
	b ledger.Block, ok bool) {
	// A block kept without a receipt during a hold has none to compare.
	if !bytes.Equal(receipted, h.code) && !(receipted == nil && held) {
		fault(i, h.caseRef.String, whatChanged, "receipt", hex.EncodeToString(h.code), hex.EncodeToString(receipted))
	}
	sum := sha256.Sum256(envelope)
	e, err := ledger.ParseEnvelope(envelope)
	if err == nil {
		b, err = ledger.NewBlock(e)
	}
	if err != nil || !bytes.Equal(sum[:], h.code) || e.N != i {
		fault(i, h.caseRef.String, whatChanged, "envelope", hex.EncodeToString(h.code), hex.EncodeToString(sum[:]))
		return e, b, false
	}
	for _, d := range compareHeads(Difference{}, headOf(b), h) {
		fault(i, h.caseRef.String, whatChanged, d.Field, d.Right, d.Found)
	}
	return e, b, true
}

// signatureHolds is the check of one stored signature. err says that it is not good. later says that it is good in
// every way but that a list of cancelled DSCs now withdraws the certificate from before the saving (SDS §3.6).
// Receive refused what the lists it then held withdraw, so such a list reached this server after the block,
// whatever its date. A block stored without a current list passes.
func (a *Auditor) signatureHolds(ctx context.Context, lists *auth.RevocationLists, s ledger.Signature, e ledger.Envelope,
	cert [32]byte) (later bool, err error) {
	err = auth.CheckStoredSignature(ctx, lists, s, e.Content, a.roots, cert, e.SavedAt)
	if err == nil || errors.Is(err, auth.ErrNoCurrentList) {
		// The lists issued after the saving, at the time of saving, so that only a withdrawal from then or before
		// is found.
		_, err = auth.CheckEnded(ctx, lists, s, a.roots, e.SavedAt, e.SavedAt)
	}
	if errors.Is(err, auth.ErrRevoked) {
		return true, nil
	}
	return false, err
}

// checkLastCheckpoint holds the copy to the last signed checkpoint: its first size codes must still give the
// signed root. A copy rewritten as a whole, with a sound chain, is found only here.
func (a *Auditor) checkLastCheckpoint(ctx context.Context, codes [][]byte,
	fault func(block int64, caseRef, what, field, right, found string)) error {
	last, err := readCheckpoints(ctx, a.conn, `ORDER BY id DESC LIMIT 1`)
	if err != nil || len(last) == 0 {
		return err
	}
	c := last[0]
	keys, err := a.keys(ctx, a.conn)
	if err != nil {
		return err
	}
	signed, err := c.signedBy(keys)
	if err != nil {
		return err
	}
	found := ""
	switch {
	case !signed:
		found = "the checkpoint is not signed with this server's key"
	case c.Size > int64(len(codes)):
		found = fmt.Sprintf("only %d blocks", len(codes))
	default:
		if now := merkle.Root(codes[:c.Size]); now != c.Root {
			found = hex.EncodeToString(now[:])
		}
	}
	if found != "" {
		fault(c.Size, "", whatChanged, "checkpoint", hex.EncodeToString(c.Root[:]), found)
	}
	return nil
}

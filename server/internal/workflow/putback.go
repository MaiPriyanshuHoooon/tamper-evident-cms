package workflow

// Records that a restored backup of the main server lacks, put back from the Auditor's copy (NFR-AVL-01, G-04,
// G-05, ADR-043). The copy was checked by ledger.ReadCopy. Here the database must be an exact beginning of it, the
// officers' signatures of the blocks that are missing are judged, and those blocks, their receipts and the rows they
// give are added, all in one transaction. Nothing that is there is changed or removed.
//
// It runs as cms_app and needs no right that the server does not have.

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/x509"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditlog"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/cases"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/secrets"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/storage"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/users"
)

// ErrPutBack means nothing was put back. The error says which block and why.
var ErrPutBack = errors.New("workflow: nothing was put back")

const actionPutBack = "ledger.putback"

// PutBackOptions is what putting back needs beside the database and the copy.
type PutBackOptions struct {
	Roots      *x509.CertPool
	AuditorKey *ecdsa.PublicKey
	Files      *storage.Store
	Second     string // the folder of the second store; may be empty
	// NeedSecond refuses to put anything back while a named file is not in the storage and Second is not a second
	// store: the row of that file would have size 0, and no row can be corrected.
	NeedSecond bool
	Now        func() time.Time
}

// PutBackReport is what was done, and what a person has to do about it.
type PutBackReport struct {
	From, To     int64 // the blocks put back; 0 and 0 when none was missing
	Receipts     int   // receipts added
	MissingFiles []string
	LockCodes    []string // items whose sealed lock code is in no record
	Accounts     []string // officers who set a password and an authenticator after the backup
	ErasedFiles  int      // files recorded again as erased
}

// PutBack adds what the database lacks of the copy.
func PutBack(ctx context.Context, conn *sql.DB, c ledger.Copy, o PutBackOptions) (done PutBackReport, err error) {
	fail := func(err error) (PutBackReport, error) { return PutBackReport{}, fmt.Errorf("%w: %w", ErrPutBack, err) }
	tx, err := conn.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return fail(err)
	}
	defer tx.Rollback() // no effect after Commit
	// The lock of every writer of the ledger.
	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(1)`); err != nil {
		return fail(fmt.Errorf("lock: %w", err))
	}
	head, err := beginning(ctx, tx, c.Blocks)
	if err != nil {
		return fail(err)
	}
	// Read before the first change: see lastAuditNumber.
	last, err := lastAuditNumber(ctx, tx, o)
	if err != nil {
		return fail(err)
	}
	missing := c.Blocks[head:]
	if len(missing) > 0 {
		done.From, done.To = int64(head)+1, int64(len(c.Blocks))
		for _, list := range c.Lists {
			if _, err := auth.StoreList(ctx, tx, list); err != nil {
				return fail(fmt.Errorf("a list of cancelled DSCs of the copy: %w", err))
			}
		}
		if err := judge(ctx, c.Blocks, head, o, (&auth.RevocationLists{DB: conn}).In(tx).ForSavedBlocks()); err != nil {
			return fail(err)
		}
		if err := insertBlocks(ctx, tx, missing); err != nil {
			return fail(err)
		}
	}
	for _, r := range c.Receipts {
		if r == nil {
			continue
		}
		res, err := tx.ExecContext(ctx, `INSERT INTO receipts (n, alg, code, received_at, sig, late)
			VALUES ($1, $2, $3, $4, $5, $6) ON CONFLICT (n) DO NOTHING`, r.N, r.Alg, r.Code[:], r.Time, r.Sig, r.Late)
		if err != nil {
			return fail(fmt.Errorf("the receipt of block %d: %w", r.N, err))
		}
		n, err := res.RowsAffected()
		if err != nil {
			return fail(err)
		}
		done.Receipts += int(n)
	}
	if err := putFiles(ctx, tx, c, head, o, &done); err != nil {
		return fail(err)
	}
	if o.NeedSecond && len(done.MissingFiles) > 0 {
		if err := secondStore(o.Second); err != nil {
			return fail(fmt.Errorf("%w; the storage does not hold: %s", err, strings.Join(done.MissingFiles, "; ")))
		}
	}
	if len(missing) > 0 {
		noCase := slices.DeleteFunc(slices.Clone(c.Blocks), func(b ledger.Block) bool { return b.CaseRef != "" })
		if err := users.WriteRows(ctx, tx, noCase); err != nil {
			return fail(err)
		}
		if err := WriteRows(ctx, tx, c.Blocks, int64(head)); err != nil {
			return fail(err)
		}
		if done.LockCodes, err = lostLockCodes(ctx, tx, missing); err != nil {
			return fail(err)
		}
	}
	advanced, err := auditNumbers(ctx, tx, last, c.Statement, o, &done)
	if err != nil {
		return fail(err)
	}
	if len(missing) > 0 || done.Receipts > 0 || done.ErasedFiles > 0 || advanced {
		target := fmt.Sprintf("no block, %d receipts", done.Receipts)
		if len(missing) > 0 {
			target = fmt.Sprintf("%d blocks, %d to %d", len(missing), done.From, done.To)
		}
		if err := auditlog.Queue(ctx, tx, auditlog.Event{Time: o.Now(), Role: "cms-server put-back",
			Action: actionPutBack, Target: target, Result: "ok"}); err != nil {
			return fail(err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fail(fmt.Errorf("commit: %w", err))
	}
	// In a transaction of its own, which is rolled back: see signInNumbers.
	if err := signInNumbers(ctx, conn, c.Blocks, o); err != nil {
		return PutBackReport{}, fmt.Errorf("workflow: the records are put back, but the numbers of the sign-ins are not "+
			"moved on: run put-back again before cms-server is started: %w", err)
	}
	return done, nil
}

// secondStore fails unless dir is a second store that can be read: it holds the mark, as a disk that is mounted does.
func secondStore(dir string) error {
	if dir == "" {
		return errors.New(`put the entry "second_storage", the folder of the second store, into the configuration file ` +
			"and run put-back again")
	}
	if _, err := os.Lstat(filepath.Join(dir, storage.MarkName)); err != nil {
		return fmt.Errorf("the second_storage folder does not hold the mark of the store (is the disk mounted?): %w", err)
	}
	return nil
}

// beginning returns the number of blocks of the database, which must be the first blocks of the copy, unchanged.
func beginning(ctx context.Context, tx *sql.Tx, copied []ledger.Block) (int, error) {
	rows, err := tx.QueryContext(ctx, `SELECT coalesce(case_ref, ''), coalesce(case_seq, 0), n, action_id, alg, code, envelope
		FROM ledger_blocks ORDER BY n`)
	if err != nil {
		return 0, fmt.Errorf("read the blocks: %w", err)
	}
	defer rows.Close()
	var have []ledger.Block
	for rows.Next() {
		var b ledger.Block
		var code []byte
		if err := rows.Scan(&b.CaseRef, &b.CaseSeq, &b.N, &b.ActionID, &b.Alg, &code, &b.Envelope); err != nil {
			return 0, fmt.Errorf("read the blocks: %w", err)
		}
		copy(b.Code[:], code)
		have = append(have, b)
	}
	if err := rows.Err(); err != nil {
		return 0, fmt.Errorf("read the blocks: %w", err)
	}
	if err := ledger.CheckChain(have); err != nil {
		return 0, err
	}
	for i, b := range have {
		if i == len(copied) {
			return 0, ahead(ctx, tx, b.N)
		}
		if !bytes.Equal(b.Envelope, copied[i].Envelope) {
			return 0, fmt.Errorf("block %d of this database is not the block that the Auditor holds under this number: "+
				"the database went on after the restore, or was changed. This is an incident for people", b.N)
		}
	}
	return len(have), nil
}

// ahead is the refusal of a database whose blocks from n on are not in the copy (installation guide, section 13).
func ahead(ctx context.Context, tx *sql.Tx, n int64) error {
	var receipted bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM receipts WHERE n >= $1)`, n).Scan(&receipted); err != nil {
		return fmt.Errorf("read the receipts: %w", err)
	}
	if receipted {
		return fmt.Errorf("this database holds block %d, which the Auditor's copy does not have, and the Auditor gave a "+
			"receipt for it or for a later one: the Auditor server went back, or the copy is old. Make a new copy. If the "+
			"new one lacks the block too, this is an incident for people: change nothing", n)
	}
	return fmt.Errorf("this database holds block %d, which the Auditor's copy does not have, and no receipt of the Auditor "+
		"for it. If cms-server has not run since the restore, the backup is ahead of the Auditor server: start "+
		"cms-server, which sends the blocks, then stop it, make a new copy and run put-back again. If cms-server has run "+
		"since the restore, this is an incident for people", n)
}

// judge checks every block above head as a rebuild does, with the officers and the state of each case as of that
// block: the signatures, the roles, the order. The user blocks of the whole copy are judged with them.
func judge(ctx context.Context, blocks []ledger.Block, head int, o PutBackOptions, lists *auth.RevocationLists) error {
	h, err := users.VerifiedHistory(ctx, blocks, o.Roots, lists)
	if err != nil {
		return fmt.Errorf("the records of users: %w", err)
	}
	var changes []ledger.KeyChange
	for _, raw := range blocks {
		if bytes.Contains(raw.Envelope, []byte(`"content":{"action":"`+ledger.ActionKeyChanged+`"`)) {
			change, err := ledger.ReadKeyChange(raw.Envelope)
			if err != nil {
				return fmt.Errorf("block %d: %w", raw.N, err)
			}
			changes = append(changes, change)
		}
	}
	keys, err := ledger.KeysFrom(o.AuditorKey, changes, false)
	if err != nil {
		return err
	}
	states := map[string]State{}
	logs := map[string]*cases.Log{}
	for i, raw := range blocks {
		missing := i >= head
		e, err := ledger.ParseEnvelope(raw.Envelope)
		if err != nil {
			return fmt.Errorf("block %d: %w", raw.N, err)
		}
		// A hold block that only the Auditor server signs.
		var named struct{ Action string }
		if err := json.Unmarshal(e.Content, &named); err != nil {
			return fmt.Errorf("block %d: %w", raw.N, err)
		}
		if missing && serverSigned(named.Action) &&
			(len(e.Signatures) != 1 || !keys.SignedBy(e.Content, e.Signatures[0], raw.N)) {
			return fmt.Errorf("block %d: the signature of %s is not the Auditor's", raw.N, named.Action)
		}
		if raw.CaseRef == "" {
			if !missing {
				continue
			}
			if err := checkWholeHold(ctx, raw, h, o.Roots, lists); err != nil {
				return fmt.Errorf("block %d: %w", raw.N, err)
			}
			continue
		}
		b, err := cases.ReadBlock(raw)
		if err != nil {
			return fmt.Errorf("block %d: %w", raw.N, err)
		}
		cur, prior := states[b.CaseRef], logs[b.CaseRef]
		if prior == nil {
			prior = &cases.Log{}
			logs[b.CaseRef] = prior
		}
		after, held := holdStep(cur, b.Content, b.Envelope)
		switch {
		case !missing:
			after, _, err = advance(cur, b)
		case held:
			err = checkHold(ctx, b.Content.Action, b.Content.Actor, b.Envelope, h, b.N, o.Roots, lists)
		default:
			after, err = checkStored(ctx, dataRules(fileStore{}), b, cur, prior, h, o.Roots, lists)
		}
		if errors.Is(err, auth.ErrNoCurrentList) {
			err = fmt.Errorf("%w (put the list that the block names into the folder of crl_dir and run this again)", err)
		}
		if err != nil {
			return fmt.Errorf("block %d: %w", b.N, err)
		}
		states[b.CaseRef] = after
		prior.Add(b)
	}
	return nil
}

// insertBlocks adds the blocks by the one insert of the ledger, which the Auditor knows in the command log.
func insertBlocks(ctx context.Context, tx *sql.Tx, blocks []ledger.Block) error {
	for _, b := range blocks {
		ref := sql.NullString{String: b.CaseRef, Valid: b.CaseRef != ""}
		seq := sql.NullInt64{Int64: b.CaseSeq, Valid: b.CaseRef != ""}
		if _, err := tx.ExecContext(ctx, ledger.InsertBlockSQL, b.N, ref, seq, b.ActionID, b.Alg, b.Code[:], b.Envelope); err != nil {
			return fmt.Errorf("add block %d: %w", b.N, err)
		}
	}
	return nil
}

// putFiles writes the rows of the files that the blocks above head name, and names those that the storage does not
// hold. A file that an erasure removed is recorded as erased again (FR-RET-02), also when its order is older than
// the backup, so that the nightly copy does not report it as lost. A file that is still there is left to
// cms-server erase.
func putFiles(ctx context.Context, tx *sql.Tx, c ledger.Copy, head int, o PutBackOptions, done *PutBackReport) error {
	blocks := c.Blocks
	uses := fileUses{cases: map[[32]byte][]string{}, orders: map[[32]byte]bool{}, erased: map[string]bool{}}
	for _, b := range blocks {
		if b.CaseRef == "" {
			continue
		}
		if err := uses.add(b); err != nil {
			return err
		}
	}
	counted, err := removing(c, uses.erased)
	if err != nil {
		return err
	}
	gone := map[[32]byte]bool{} // removed by an erasure
	for _, sha := range uses.files() {
		if !uses.due(sha, counted) {
			continue
		}
		here, err := o.Files.Here(sha)
		if err != nil {
			return fmt.Errorf("look for file %x: %w", sha, err)
		}
		gone[sha] = !here
	}
	seen := map[[32]byte]bool{}
	for _, b := range blocks[head:] {
		if b.CaseRef == "" {
			continue
		}
		named, err := NamedFiles([]ledger.Block{b})
		if err != nil {
			return fmt.Errorf("block %d: %w", b.N, err)
		}
		e, err := ledger.ParseEnvelope(b.Envelope)
		if err != nil {
			return fmt.Errorf("block %d: %w", b.N, err)
		}
		for _, sha := range named {
			if seen[sha] {
				continue
			}
			seen[sha] = true
			good, err := o.Files.RecordAgain(ctx, tx, o.Second, sha, e.SavedAt)
			if err != nil {
				return err
			}
			if !good && !gone[sha] {
				done.MissingFiles = append(done.MissingFiles, fmt.Sprintf("%x (block %d, case %s)", sha, b.N, b.CaseRef))
			}
		}
	}
	// The rows of erased files come after the rows of files: the record of an erasure is by fingerprint.
	for _, sha := range uses.files() {
		if !gone[sha] {
			continue
		}
		res, err := tx.ExecContext(ctx, `INSERT INTO erased_files (sha256, alg, removed_at) VALUES ($1, 'SHA-256', $2)
			ON CONFLICT (sha256) DO NOTHING`, sha[:], o.Now().UTC())
		if err != nil {
			return fmt.Errorf("record the erasure of %x: %w", sha, err)
		}
		n, err := res.RowsAffected()
		if err != nil {
			return err
		}
		done.ErasedFiles += int(n)
	}
	return nil
}

// removing are the erased cases whose order can have removed files (OrderCounts). Another order explains no missing
// file.
func removing(c ledger.Copy, erased map[string]bool) (map[string]bool, error) {
	counted := maps.Clone(erased)
	logs := map[string]*cases.Log{}
	for i, raw := range c.Blocks {
		if !erased[raw.CaseRef] {
			continue
		}
		b, err := cases.ReadBlock(raw)
		if err != nil {
			return nil, fmt.Errorf("block %d: %w", raw.N, err)
		}
		if logs[raw.CaseRef] == nil {
			logs[raw.CaseRef] = &cases.Log{}
		}
		order, err := ReadErasure(raw)
		if err != nil {
			return nil, err
		}
		if order != nil {
			var at time.Time
			if c.Receipts[i] != nil {
				at = c.Receipts[i].Time
			}
			counts, err := OrderCounts(*order, logs[raw.CaseRef], at)
			if err != nil {
				return nil, fmt.Errorf("block %d: %w", raw.N, err)
			}
			if !counts {
				delete(counted, raw.CaseRef)
			}
		}
		logs[raw.CaseRef].Add(b)
	}
	return counted, nil
}

// lostLockCodes names the items, of the cases that the blocks touch, for which the record says that a lock code is
// held and the database has none. A sealed code is in no block.
func lostLockCodes(ctx context.Context, tx *sql.Tx, blocks []ledger.Block) ([]string, error) {
	var refs []string
	for _, b := range blocks {
		if b.CaseRef != "" && !slices.Contains(refs, b.CaseRef) {
			refs = append(refs, b.CaseRef)
		}
	}
	slices.Sort(refs)
	var lost []string
	for _, ref := range refs {
		var marks []string
		rows, err := tx.QueryContext(ctx, `SELECT mark FROM items WHERE case_ref = $1 AND lock_held ORDER BY mark`, ref)
		if err != nil {
			return nil, fmt.Errorf("the items of case %s: %w", ref, err)
		}
		defer rows.Close()
		for rows.Next() {
			var mark string
			if err := rows.Scan(&mark); err != nil {
				return nil, fmt.Errorf("the items of case %s: %w", ref, err)
			}
			marks = append(marks, mark)
		}
		if err := rows.Err(); err != nil {
			return nil, fmt.Errorf("the items of case %s: %w", ref, err)
		}
		for _, mark := range marks {
			stored, err := secrets.Stored(ctx, tx, ref, mark)
			if err != nil {
				return nil, err
			}
			if !stored {
				lost = append(lost, fmt.Sprintf("item %s of case %s", mark, ref))
			}
		}
	}
	return lost, nil
}

// signInNumbers moves the numbering of the sign-in records past the highest number that a block names, so that no
// later sign-in takes the number of one that a record names. cms_app may only add sign-in records, so records are
// added in a transaction that is rolled back: a number once given is not given again. It is a transaction of its
// own, as the Auditor reads a rollback in the command log as taking back what the transaction wrote.
func signInNumbers(ctx context.Context, conn *sql.DB, blocks []ledger.Block, o PutBackOptions) error {
	var highest int64
	for _, b := range blocks {
		e, err := ledger.ParseEnvelope(b.Envelope)
		if err != nil {
			return fmt.Errorf("block %d: %w", b.N, err)
		}
		highest = max(highest, e.Session)
	}
	tx, err := conn.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return err
	}
	defer tx.Rollback() // it is never committed
	var user string
	err = tx.QueryRowContext(ctx, `SELECT user_id FROM users ORDER BY active DESC, user_id LIMIT 1`).Scan(&user)
	if errors.Is(err, sql.ErrNoRows) && highest == 0 {
		return nil
	}
	if err != nil {
		return fmt.Errorf("a user for the numbering: %w", err)
	}
	const add = `INSERT INTO sign_ins (user_id, at, ip) SELECT $1, $2, '' FROM generate_series(1, $3::bigint)`
	var no int64
	if err := tx.QueryRowContext(ctx, `INSERT INTO sign_ins (user_id, at, ip) VALUES ($1, $2, '') RETURNING no`,
		user, o.Now().UTC()).Scan(&no); err != nil {
		return err
	}
	if no < highest {
		if _, err := tx.ExecContext(ctx, add, user, o.Now().UTC(), highest-no); err != nil {
			return err
		}
	}
	return tx.Rollback()
}

// lastAuditNumber returns the number of the newest entry that this database gave to the audit log. cms_app cannot
// read the numbering: an entry is queued and taken back. It is done before the first change of the transaction,
// as the Auditor reads a rollback in the command log as taking back what the transaction wrote.
func lastAuditNumber(ctx context.Context, tx *sql.Tx, o PutBackOptions) (int64, error) {
	event, err := placeholder(o)
	if err != nil {
		return 0, err
	}
	if _, err := tx.ExecContext(ctx, `SAVEPOINT number`); err != nil {
		return 0, fmt.Errorf("the numbering of the audit log: %w", err)
	}
	var next int64
	err = tx.QueryRowContext(ctx, `INSERT INTO audit_queue (event) VALUES ($1) RETURNING no`, event).Scan(&next)
	if err != nil {
		return 0, fmt.Errorf("the numbering of the audit log: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `ROLLBACK TO SAVEPOINT number`); err != nil {
		return 0, fmt.Errorf("the numbering of the audit log: %w", err)
	}
	return next - 1, nil
}

// placeholder is an entry that only takes a number: it is never committed.
func placeholder(o PutBackOptions) ([]byte, error) {
	return auditlog.Encode(auditlog.Event{Time: o.Now(), Action: actionPutBack, Result: "number"})
}

// auditNumbers moves the numbering of the audit log past the highest number that the Auditor holds, and names the
// officers whose password and authenticator were set after the backup. last is the number of the newest entry of
// this database. cms_app cannot write the numbering: entries are queued and removed again in this transaction.
//
// limit: one row is updated for each number passed over; after many tens of thousands this is slow.
func auditNumbers(ctx context.Context, tx *sql.Tx, last int64, s ledger.CopyStatement, o PutBackOptions, done *PutBackReport) (bool, error) {
	for _, a := range s.Accounts {
		if a.No > last {
			done.Accounts = append(done.Accounts, fmt.Sprintf("%s (%s)", a.UserID, a.Time))
		}
	}
	if s.AuditNo <= last {
		return false, nil
	}
	event, err := placeholder(o)
	if err != nil {
		return false, err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO audit_queue (event) SELECT $1::bytea FROM generate_series(1, $2::bigint)`,
		event, s.AuditNo-last); err != nil {
		return false, fmt.Errorf("the numbering of the audit log: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM audit_queue WHERE no > $1 AND no <= $2`, last, s.AuditNo); err != nil {
		return false, fmt.Errorf("the numbering of the audit log: %w", err)
	}
	return true, nil
}

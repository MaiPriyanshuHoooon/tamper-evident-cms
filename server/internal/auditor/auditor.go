// Package auditor is the Auditor server: it keeps its own copy of every whole
// block and answers each with a signed receipt (FR-AUD-01, ADR-003). It runs on
// a separate machine, with its own database, accounts and signing key.
package auditor

import (
	"context"
	"crypto/ecdsa"
	"crypto/x509"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"sync"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditlog"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/workflow"
)

// MaxBlockBytes is the largest envelope taken. A block's content may be 1 MiB,
// and the envelope adds certificates and signatures. A block that the main
// server can save must never be refused for its size, or the feed stops at it.
const MaxBlockBytes = ledger.MaxEnvelopeBytes

// ErrRefused means the block does not fit the Auditor's copy or is not a valid
// block. Nothing was stored. Any other error is a fault: send the block again.
var ErrRefused = errors.New("auditor: block refused")

// Refusal is a refused block and the check of SDS §3.6 that it failed (1 to 5;
// bytes that are no block at all count as check 2). errors.Is finds ErrRefused.
type Refusal struct {
	Check int
	Err   error
	// Next is set when the block is ahead of this server's copy: the number that this server waits for.
	Next int64
}

func (r *Refusal) Error() string   { return fmt.Sprintf("%v: check %d: %v", ErrRefused, r.Check, r.Err) }
func (r *Refusal) Unwrap() []error { return []error{ErrRefused, r.Err} }

func refuse(check int, format string, a ...any) error {
	return &Refusal{Check: check, Err: fmt.Errorf(format, a...)}
}

// clockLimit is how far the main server's clock, or saved_at, may be from the
// Auditor's before a block is marked late (FR-AUD-11).
const clockLimit = 60 * time.Second

// Auditor receives blocks into its own database.
type Auditor struct {
	// LogRules says what is expected in the command log of the main database. Set it before use.
	LogRules LogRules
	// FilesDir is the evidence storage, mounted read-only. Set it before Watch, which then checks the stored files
	// every night.
	FilesDir string
	// SecondDir is the second write-once store, mounted read-only (NFR-AVL-02). When set, it is checked with
	// FilesDir.
	SecondDir string
	// The key before the newest, while it is still needed (F6.21, ADR-049): after a planned change OldKey, which
	// signs until the change is recorded and the records before it; after a loss or theft only OldPublic. Set
	// before use.
	OldKey    *Key
	OldPublic *ecdsa.PublicKey

	memory      memory     // what is kept between records (kept.go)
	mu          sync.Mutex // guards the probes, and the latest time seen
	probes      map[string]time.Time
	probeMissed bool
	// seenAt is the latest time of this server's clock seen since the window seenWindow was agreed (window.go).
	seenWindow int64
	seenAt     time.Time

	// fullAsked holds one wish for a full check until Watch takes it.
	fullAsked chan struct{}
	// The check of one case (verify.go): verifyAsked wakes Watch, and job, guarded by jobMu, is the last asked for.
	verifyAsked chan struct{}
	jobMu       sync.Mutex
	job         *Verification

	conn *sql.DB
	key  *Key
	now  func() time.Time
	// The Auditor's own trust: its root certificates, and the revocation lists
	// in its own database.
	roots *x509.CertPool
	lists *auth.RevocationLists
	// limit is of the entries of calls on the officers' address without a good certificate.
	limit *auditlog.Limit
	// started is when New ran: the 60 seconds without a comparison count from it until one has finished.
	started time.Time
	// ExpectGateway: an access gateway is installed, so its silence is a fault (gateway.go). gatewaySeen, when
	// it last sent, is guarded by mu.
	ExpectGateway bool
	// LogHasItsOwnAddress takes POST /dblog off Handler: it is served by LogHandler, with another certificate.
	LogHasItsOwnAddress bool
	gatewaySeen         time.Time
}

// New returns an Auditor. conn is signed in as cms_auditor; now is its clock;
// roots are the root certificates that officers' certificates must chain to.
func New(conn *sql.DB, key *Key, now func() time.Time, roots *x509.CertPool) *Auditor {
	a := &Auditor{fullAsked: make(chan struct{}, 1), verifyAsked: make(chan struct{}, 1), conn: conn, key: key, now: now, roots: roots, lists: &auth.RevocationLists{DB: conn}, started: now()}
	a.limit = auditlog.NewLimit(now, func(e auditlog.Event) error {
		ctx, cancel := context.WithTimeout(context.Background(), logWait)
		defer cancel()
		return a.logCall(ctx, e)
	})
	return a
}

// Receive checks one block, stores it with its receipt and returns the receipt.
// A block that is already stored gets the same receipt again. A block that fails
// check 1 to 5 of SDS §3.6 gives a *Refusal and is not stored.
// A block that fails only check 7 is stored without a receipt and gives ErrHeld. A block that fails
// only the time check is stored, and its receipt says late. mainClock is the main
// server's clock as sent with the block; zero means that none was sent.
//
// limit: one advisory lock means one block is received at a time, as on the
// main server (SDS §3.3).
func (a *Auditor) Receive(ctx context.Context, envelope []byte, mainClock time.Time) (ledger.Receipt, error) {
	return a.receive(ctx, envelope, mainClock, nil)
}

// receive is Receive with the receipt that the main server holds for the block, if any. After this server was
// restored from a backup, the blocks it lost come again with their receipts (SDS §7.4). A receipt that this
// server's key signed proves that it had the block of that number, so the ledger is held if it was not already
// (wentBack), and it proves what the block was: a block that differs is refused, and the same
// block is stored with that receipt, as it was before the loss, also during a hold. It passes checks 4 and 5 as any
// block does, as whoever holds a stolen key that still counts can make such a receipt; its time and the holds are
// not looked at again.
func (a *Auditor) receive(ctx context.Context, envelope []byte, mainClock time.Time, old *ledger.Receipt) (ledger.Receipt, error) {
	var none ledger.Receipt
	if len(envelope) > MaxBlockBytes {
		return none, refuse(2, "larger than %d bytes", MaxBlockBytes)
	}
	e, err := ledger.ParseEnvelope(envelope)
	if err != nil {
		return none, refuse(2, "%w", err)
	}
	// Check 2 (SDS §3.6): the code is worked out here, from the bytes received.
	b, err := ledger.NewBlock(e)
	if err != nil {
		return none, refuse(2, "%w", err)
	}

	tx, err := a.conn.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return none, fmt.Errorf("auditor: receive block %d: %w", b.N, err)
	}
	defer tx.Rollback() // no effect after Commit
	// A statement of its own, so that the reads below see what was committed
	// while waiting for the lock.
	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock($1)`, lockReceive); err != nil {
		return none, fmt.Errorf("auditor: receive block %d: lock: %w", b.N, err)
	}
	keys, err := a.keys(ctx, tx)
	if err != nil {
		return none, fmt.Errorf("auditor: receive block %d: %w", b.N, err)
	}
	// A change of key counts for its own receipt. Only one that brings in a key of this server is looked at.
	if actionName(e.Content) == ledger.ActionKeyChanged {
		if c, err := ledger.ReadKeyChange(b.Envelope); err == nil && a.ownChange(keys, c) == nil {
			if keys, err = a.keys(ctx, tx, c); err != nil {
				return none, fmt.Errorf("auditor: receive block %d: %w", b.N, err)
			}
		}
	}

	stored, err := storedReceipt(ctx, tx, b.N)
	switch {
	case err == nil:
		if stored.Code != b.Code {
			return none, refuse(1, "another block is already stored as number %d", b.N)
		}
		return stored, nil
	case !errors.Is(err, sql.ErrNoRows):
		return none, fmt.Errorf("auditor: receive block %d: read receipt: %w", b.N, err)
	}

	// A block kept without a receipt during a hold gets it once the hold has ended.
	var keptCode []byte
	var keptLate bool
	err = tx.QueryRowContext(ctx, `SELECT b.code, h.late FROM blocks b JOIN held_blocks h ON h.n = b.n WHERE b.n = $1`, b.N).
		Scan(&keptCode, &keptLate)
	switch {
	case err == nil:
		if [32]byte(keptCode) != b.Code {
			return none, refuse(1, "another block is already stored as number %d", b.N)
		}
		noCase, err := storedBlocks(ctx, tx, `SELECT envelope FROM blocks WHERE case_ref IS NULL AND n < $1 ORDER BY n`, b.N)
		if err != nil {
			return none, fmt.Errorf("auditor: receive block %d: %w", b.N, err)
		}
		held, err := onHold(ctx, tx, noCase, b, e)
		if err != nil {
			return none, fmt.Errorf("auditor: receive block %d: %w", b.N, err)
		}
		if held {
			return none, ErrHeld
		}
		if a.private(keys.At(b.N)) == nil {
			return none, ErrHeld // it waits for the change of key to be signed
		}
		return a.giveReceipt(ctx, tx, keys, b, keptLate)
	case !errors.Is(err, sql.ErrNoRows):
		return none, fmt.Errorf("auditor: receive block %d: read the stored block: %w", b.N, err)
	}

	// Check 1: the next number, chained to this server's own last code.
	var last int64
	var lastCode []byte
	err = tx.QueryRowContext(ctx, `SELECT n, code FROM blocks ORDER BY n DESC LIMIT 1`).Scan(&last, &lastCode)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return none, fmt.Errorf("auditor: receive block %d: read last block: %w", b.N, err)
	}
	var prev [32]byte // all zeros before block 1
	copy(prev[:], lastCode)
	if b.N != last+1 || e.Prev != prev {
		refused := &Refusal{Check: 1, Err: fmt.Errorf("block %d does not follow block %d", b.N, last)}
		if b.N > last+1 {
			refused.Next = last + 1
		}
		return none, refused
	}

	// Check 3: this server's own count for the case.
	if b.CaseRef != "" {
		var count int64
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM blocks WHERE case_ref = $1`, b.CaseRef).Scan(&count); err != nil {
			return none, fmt.Errorf("auditor: receive block %d: count case: %w", b.N, err)
		}
		if b.CaseSeq != count+1 {
			return none, refuse(3, "case %q has %d blocks, block %d says it is number %d", b.CaseRef, count, b.N, b.CaseSeq)
		}
	}

	// Check 5, the one-time ID: a signed action counts once. Without this a main
	// server under someone else's control could send an old one again, for example
	// to bring back a user who was switched off.
	var usedIn int64
	err = tx.QueryRowContext(ctx, `SELECT n FROM blocks WHERE action_id = $1`, b.ActionID).Scan(&usedIn)
	if err == nil {
		return none, refuse(5, "the one-time ID of block %d was already used in block %d", b.N, usedIn)
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return none, fmt.Errorf("auditor: receive block %d: read its one-time ID: %w", b.N, err)
	}

	restoring := old != nil && old.N == b.N && old.Verify(keys.At(b.N)) == nil
	if restoring {
		if old.Code != b.Code {
			return none, refuse(1, "block %d is not the block that this server gave a receipt for", b.N)
		}
		// It had this block and does not now.
		if err := a.wentBack(ctx, tx, b.N); err != nil {
			return none, fmt.Errorf("auditor: receive block %d: %w", b.N, err)
		}
	}

	// Checks 4 and 5: signers, permission and state, from what is stored now: what is kept from earlier records is
	// used only when it follows directly (kept.go).
	//
	// limit: a record of another case than the one before reads its case again; a record of a user change reads and
	// replays every block of no case.
	noCase, history, err := a.userRecords(ctx, tx)
	if err != nil {
		return none, fmt.Errorf("auditor: receive block %d: %w", b.N, err)
	}
	var so *workflow.CaseSoFar
	earlier := func() (*workflow.CaseSoFar, error) {
		var code []byte
		err := tx.QueryRowContext(ctx, `SELECT code FROM blocks WHERE case_ref = $1 AND case_seq = $2`, b.CaseRef, b.CaseSeq-1).
			Scan(&code)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return nil, err
		}
		if len(code) == 32 {
			if so = a.takeCase(b.CaseRef, b.CaseSeq-1, [32]byte(code)); so != nil {
				return so, nil
			}
		}
		prior, err := storedBlocks(ctx, tx, `SELECT envelope FROM blocks WHERE case_ref = $1 ORDER BY case_seq`, b.CaseRef)
		if err != nil {
			return nil, err
		}
		so, err = caseSoFar(prior)
		return so, err
	}
	late, err := a.judge(ctx, tx, noCase, history, earlier, b, e, a.lists.In(tx))
	if err != nil {
		return none, fmt.Errorf("auditor: receive block %d: %w", b.N, err)
	}
	// Its time and the holds were looked at when the receipt was made.
	if restoring {
		// The time of the first receipt, so that check 6 of a later block counts from it.
		if err := a.storeBlock(ctx, tx, b, e, old.Time); err != nil {
			return none, err
		}
		r, err := a.keepReceipt(ctx, tx, b, *old)
		if err == nil {
			a.keepCase(so, b)
		}
		return r, err
	}
	// A change of key that arrives for the first time must still stand.
	if actionName(e.Content) == ledger.ActionKeyChanged {
		if err := a.changeStands(ctx, tx, e); err != nil {
			return none, fmt.Errorf("auditor: receive block %d: %w", b.N, err)
		}
	}
	received := a.now().UTC().Truncate(time.Second)
	// Check 6: time.
	untimely, err := a.untimely(ctx, tx, e, last, received, mainClock)
	if err != nil {
		return none, fmt.Errorf("auditor: receive block %d: %w", b.N, err)
	}
	late = late || untimely
	// Check 7: holds. The block is kept in either case.
	held, err := onHold(ctx, tx, noCase, b, e)
	if err != nil {
		return none, fmt.Errorf("auditor: receive block %d: %w", b.N, err)
	}
	if err := a.storeBlock(ctx, tx, b, e, received); err != nil {
		return none, err
	}
	if !held && a.private(keys.At(b.N)) != nil {
		r, err := a.giveReceipt(ctx, tx, keys, b, late)
		if err == nil {
			a.keepCase(so, b)
		}
		return r, err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO held_blocks (n, late) VALUES ($1, $2)`, b.N, late); err != nil {
		return none, fmt.Errorf("auditor: store block %d: %w", b.N, err)
	}
	// Without the key that counts the block only waits, as one of a held case does; that is no alert.
	if held {
		if err := a.alertOnce(ctx, tx, alertHeldBlock, Difference{Table: tableBlocks, Block: b.N, Case: b.CaseRef,
			What: whatAdded, Field: "hold", Found: hex.EncodeToString(b.Code[:])}); err != nil {
			return none, err
		}
	}
	if err := tx.Commit(); err != nil {
		return none, fmt.Errorf("auditor: receive block %d: commit: %w", b.N, err)
	}
	a.keepCase(so, b)
	return none, ErrHeld
}

// storeBlock adds block b, and does what it brings about if it is a hold block.
func (a *Auditor) storeBlock(ctx context.Context, tx *sql.Tx, b ledger.Block, e ledger.Envelope, received time.Time) error {
	ofCase := b.CaseRef != ""
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO blocks (n, case_ref, case_seq, alg, code, envelope, received_at, action_id) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
		b.N, sql.NullString{String: b.CaseRef, Valid: ofCase}, sql.NullInt64{Int64: b.CaseSeq, Valid: ofCase},
		b.Alg, b.Code[:], b.Envelope, received, b.ActionID); err != nil {
		return fmt.Errorf("auditor: store block %d: %w", b.N, err)
	}
	if err := a.applyHoldBlock(ctx, tx, b, e); err != nil {
		return fmt.Errorf("auditor: receive block %d: %w", b.N, err)
	}
	if err := a.userAlerts(ctx, tx, b); err != nil {
		return fmt.Errorf("auditor: receive block %d: %w", b.N, err)
	}
	return nil
}

// giveReceipt signs and stores the receipt of the stored block b, with the key that counts at its number, and
// commits tx.
func (a *Auditor) giveReceipt(ctx context.Context, tx *sql.Tx, keys ledger.Keys, b ledger.Block, late bool) (ledger.Receipt, error) {
	var none ledger.Receipt
	r := ledger.Receipt{
		N: b.N, Code: b.Code, Alg: b.Alg, CaseRef: b.CaseRef, CaseSeq: b.CaseSeq,
		Time: a.now().UTC().Truncate(time.Second), Late: late,
	}
	signed, err := r.Bytes()
	if err != nil {
		return none, fmt.Errorf("auditor: receipt for block %d: %w", b.N, err)
	}
	if r.Sig, err = a.private(keys.At(b.N)).sign(signed); err != nil {
		return none, fmt.Errorf("auditor: sign receipt for block %d: %w", b.N, err)
	}
	return a.keepReceipt(ctx, tx, b, r)
}

// keepReceipt stores the signed receipt r of the stored block b, and commits tx.
func (a *Auditor) keepReceipt(ctx context.Context, tx *sql.Tx, b ledger.Block, r ledger.Receipt) (ledger.Receipt, error) {
	var none ledger.Receipt
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO receipts (n, alg, code, received_at, late, sig) VALUES ($1, $2, $3, $4, $5, $6)`,
		r.N, r.Alg, r.Code[:], r.Time, r.Late, r.Sig); err != nil {
		return none, fmt.Errorf("auditor: store receipt %d: %w", b.N, err)
	}
	if r.Late {
		if err := a.lateAlert(ctx, tx, b); err != nil {
			return none, fmt.Errorf("auditor: receive block %d: %w", b.N, err)
		}
	}
	if err := tx.Commit(); err != nil {
		return none, fmt.Errorf("auditor: receive block %d: commit: %w", b.N, err)
	}
	if actionName(envelopeContent(b)) == ledger.ActionKeyChanged {
		a.askFullCheck() // which signs a checkpoint with the new key
	}
	if r.Late {
		log.Printf("cms-auditor: alert: block %d was stored and marked late", b.N)
	}
	return r, nil
}

func envelopeContent(b ledger.Block) []byte {
	e, err := ledger.ParseEnvelope(b.Envelope)
	if err != nil {
		return nil // a stored block was parsed when it was received
	}
	return e.Content
}

// storedReceipt returns the receipt already given for block n, or sql.ErrNoRows.
func storedReceipt(ctx context.Context, tx execer, n int64) (ledger.Receipt, error) {
	r := ledger.Receipt{N: n}
	var code []byte
	var caseRef sql.NullString
	var caseSeq sql.NullInt64
	err := tx.QueryRowContext(ctx,
		`SELECT b.case_ref, b.case_seq, r.alg, r.code, r.received_at, r.late, r.sig
		 FROM blocks b JOIN receipts r ON r.n = b.n WHERE b.n = $1`, n).
		Scan(&caseRef, &caseSeq, &r.Alg, &code, &r.Time, &r.Late, &r.Sig)
	if err != nil {
		return ledger.Receipt{}, err
	}
	copy(r.Code[:], code)
	r.CaseRef, r.CaseSeq, r.Time = caseRef.String, caseSeq.Int64, r.Time.UTC()
	return r, nil
}

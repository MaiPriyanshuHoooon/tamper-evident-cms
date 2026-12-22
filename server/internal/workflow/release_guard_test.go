package workflow_test

// F6.8 and F6.9 (FR-AUD-05, FR-AUD-06; SDS §3.3, §5.1, §5.2; MVP scenario step 11; audit finding S12).
//
// Interface (main server side):
//
//	workflow.Guard{DB *sql.DB; Auditor *feed.Sender; Files *storage.Store; Roots *x509.CertPool;
//	               Lists *auth.RevocationLists; Now func() time.Time}
//
//	(Guard).Open(ctx, caseRef) (workflow.Opened, error)
//	  SDS §5.1. Opened{AuditorReached bool; Held bool; Awaiting []int64}: Awaiting are the numbers of the
//	  blocks of the case without a receipt. An Auditor that cannot be reached is not an error. A check
//	  that fails (chain, code, receipt, signature, rows, signed count, an answer that is not the
//	  Auditor's) is an error wrapping ErrCheckFailed; the Auditor is then told (POST /checks
//	  {"case": ref}) and the refusal queued as an audit event: action "case.check", target the case,
//	  result "refused".
//
//	(Guard).Apply(ctx, s ledger.Signed, savedAt) (ledger.Block, error)
//	  The one way to save an action. It does what Apply does, and before it:
//	  - report.released (SDS §5.2): the checks of Open; the Auditor must be reached (ErrNoAuditor), the case
//	    not held (ErrHeld), every block of it receipted (ErrAwaitingReceipt), the count equal; every file
//	    that a block of the case names is read again from storage and its fingerprint compared (an error
//	    wrapping ErrCheckFailed and storage.ErrMismatch or storage.ErrNotFound). The files are read
//	    without the ledger lock. Under the lock the case must still have the blocks that were checked.
//	  - items.received of an uploaded file: the stored file of each item received is read again (FR-AUD-05,
//	    S12). The Auditor is not needed. item.mismatch stays possible for a changed file.
//
//	(Guard).CheckDownload(ctx, caseRef) error
//	  Before a released report is given out: the same checks as before a release. A case that is not
//	  released is ErrOutOfOrder.
//
// A hold is F6.11: the Auditor answers Held false until then.
// Rebuild and the Auditor make no file check.

import (
	"context"
	"crypto/ecdsa"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	stdio "io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db/dbtest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/feed"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/storage"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/workflow"
)

// guarded is a main server with a real Auditor behind TLS. down, rewrite and alter stand for the network
// and for a dishonest peer.
type guarded struct {
	env
	g      workflow.Guard
	sender *feed.Sender
	audit  *sql.DB           // the Auditor's database
	key    *ecdsa.PrivateKey // the Auditor's signing key, to forge answers
	at     *time.Time        // the clock of both servers
	clock  *audittest.Clock

	mu      *sync.Mutex
	down    *bool
	alter   *func(r *http.Request, rec *httptest.ResponseRecorder)
	rewrite *func(r *http.Request)
	checks  *[]string // the bodies of POST /checks
}

func newGuarded(e env) guarded {
	t := e.t
	t.Helper()
	u, admin := audittest.NewDB(t)
	audittest.StoreList(t, admin, pki().crl)
	path, private := audittest.KeyFile(t)
	key, err := auditor.LoadKey(path)
	if err != nil {
		t.Fatal(err)
	}
	at := now
	h := guarded{env: e, audit: admin, key: private, at: &at, clock: &audittest.Clock{T: now},
		mu: &sync.Mutex{}, down: new(bool), alter: new(func(*http.Request, *httptest.ResponseRecorder)),
		rewrite: new(func(*http.Request)), checks: &[]string{}}
	real := auditor.New(dbtest.As(t, u, "cms_auditor"), key, h.clock.Now, pki().pool).Handler()
	server, main := audittest.NewCert(t, "auditor"), audittest.NewCert(t, "main")
	ts := audittest.ServeTLS(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h.mu.Lock()
		down, alter, rewrite := *h.down, *h.alter, *h.rewrite
		h.mu.Unlock()
		if down {
			panic(http.ErrAbortHandler) // the connection is cut
		}
		if r.Method == "POST" && r.URL.Path == "/checks" {
			body, err := stdio.ReadAll(r.Body)
			if err != nil {
				t.Error(err)
			}
			h.mu.Lock()
			*h.checks = append(*h.checks, string(body))
			h.mu.Unlock()
			r.Body = stdio.NopCloser(strings.NewReader(string(body)))
		}
		if rewrite != nil {
			rewrite(r)
		}
		rec := httptest.NewRecorder()
		real.ServeHTTP(rec, r)
		if alter != nil {
			alter(r, rec)
		}
		w.WriteHeader(rec.Code)
		w.Write(rec.Body.Bytes())
	}), auditor.ServerTLS(server.TLS, main.FP))
	clock := func() time.Time { return *h.at }
	h.sender, err = feed.New(e.app, ts.URL, feed.ClientTLS(main.TLS, server.FP), key.Public(), clock)
	if err != nil {
		t.Fatal(err)
	}
	h.g = workflow.Guard{DB: e.app, Auditor: h.sender, Files: e.store, Roots: pki().pool, Lists: e.lists, Now: clock}
	return h
}

func (h guarded) network(down bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	*h.down = down
}

func (h guarded) answers(rewrite func(*http.Request), alter func(*http.Request, *httptest.ResponseRecorder)) {
	h.mu.Lock()
	defer h.mu.Unlock()
	*h.rewrite, *h.alter = rewrite, alter
}

// deliver sends every block that waits, and every one must get its receipt.
func (h guarded) deliver() {
	h.t.Helper()
	if _, err := h.sender.Send(h.ctx); err != nil {
		h.t.Fatalf("Send: %v", err)
	}
}

// releasable is a case in final review with every block at the Auditor.
func releasable(t *testing.T) guarded {
	t.Helper()
	e := newEnv(t)
	h := newGuarded(e)
	e.finalReview(recvA)
	h.deliver()
	return h
}

// released is releasable after the release, the release block receipted too.
func releasedCase(t *testing.T) guarded {
	t.Helper()
	h := releasable(t)
	if _, err := h.release(); err != nil {
		t.Fatalf("release: %v", err)
	}
	h.deliver()
	return h
}

func (h guarded) release() (ledger.Block, error) {
	return h.g.Apply(h.ctx, dsc(h.t, lm, recvA, "report.released", goodRelease()), *h.at)
}

// noRelease releases, expects a refusal that wraps every one of want, and that nothing was saved.
func (h guarded) noRelease(want ...error) error {
	h.t.Helper()
	before, row := h.countBlocks(), h.caseStatus(recvA)
	_, err := h.release()
	if err == nil {
		h.t.Fatal("the release was saved")
	}
	for _, w := range want {
		if !errors.Is(err, w) {
			h.t.Errorf("release: err = %v, want %v", err, w)
		}
	}
	if h.countBlocks() != before || h.caseStatus(recvA) != row {
		h.t.Fatal("a refused release changed the ledger or the case")
	}
	return err
}

func (h guarded) caseStatus(ref string) (status string) {
	h.t.Helper()
	if err := h.app.QueryRow(`SELECT status FROM cases WHERE case_ref = $1`, ref).Scan(&status); err != nil {
		h.t.Fatal(err)
	}
	return status
}

// open expects the case to pass.
func (h guarded) open() workflow.Opened {
	h.t.Helper()
	got, err := h.g.Open(h.ctx, recvA)
	if err != nil {
		h.t.Fatalf("Open: %v", err)
	}
	return got
}

// failsOpen expects the check to fail, the Auditor to be told (when it can be) and the refusal recorded.
func (h guarded) failsOpen() {
	h.t.Helper()
	told, recorded := h.told(), h.recorded()
	if _, err := h.g.Open(h.ctx, recvA); !errors.Is(err, workflow.ErrCheckFailed) {
		h.t.Fatalf("Open = %v, want ErrCheckFailed", err)
	}
	h.mu.Lock()
	down := *h.down
	h.mu.Unlock()
	if !down && h.told() <= told {
		h.t.Error("the Auditor was not told (POST /checks)")
	}
	if h.recorded() <= recorded {
		h.t.Error("the refusal was not recorded")
	}
}

// told counts the POST /checks that name the case.
func (h guarded) told() (n int) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, body := range *h.checks {
		var v struct {
			Case string `json:"case"`
		}
		if json.Unmarshal([]byte(body), &v) == nil && v.Case == recvA {
			n++
		}
	}
	return n
}

// recorded counts the audit events that record a refused case check.
func (h guarded) recorded() (n int) {
	h.t.Helper()
	rows, err := h.app.Query(`SELECT event FROM audit_queue`)
	if err != nil {
		h.t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var raw []byte
		var e map[string]string
		if err := rows.Scan(&raw); err != nil {
			h.t.Fatal(err)
		}
		if err := json.Unmarshal(raw, &e); err != nil {
			h.t.Fatal(err)
		}
		if e["action"] == "case.check" && e["target"] == recvA && e["result"] == "refused" {
			n++
		}
	}
	if err := rows.Err(); err != nil {
		h.t.Fatal(err)
	}
	return n
}

// tamper runs one statement on the main database with triggers and foreign keys switched off, as a person
// with full control could.
func (h guarded) tamper(query string, args ...any) {
	h.t.Helper()
	tx, err := h.super.Begin()
	if err != nil {
		h.t.Fatal(err)
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`SET LOCAL session_replication_role = replica`); err != nil {
		h.t.Fatal(err)
	}
	res, err := tx.Exec(query, args...)
	if err != nil {
		h.t.Fatalf("tamper: %v\n%s", err, query)
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		h.t.Fatalf("tamper changed no row (%v): %s", err, query)
	}
	if err := tx.Commit(); err != nil {
		h.t.Fatal(err)
	}
}

func (h guarded) noReceipt(n int64) {
	h.t.Helper()
	h.tamper(`DELETE FROM receipts WHERE n = $1`, n)
}

// lastBlock is the newest block of case recvA.
func (h guarded) lastBlock() ledger.Block {
	h.t.Helper()
	b := h.caseBlocks(recvA)
	return b[len(b)-1]
}

// rewriteBlock changes the envelope of block b and puts its new code in the code column, so that only a
// check of something else than the code can find it.
func (h guarded) rewriteBlock(b ledger.Block, change func(e *ledger.Envelope)) {
	h.t.Helper()
	e, err := ledger.ParseEnvelope(b.Envelope)
	if err != nil {
		h.t.Fatal(err)
	}
	change(&e)
	nb, err := ledger.NewBlock(e)
	if err != nil {
		h.t.Fatal(err)
	}
	h.tamper(`UPDATE ledger_blocks SET envelope = $2, code = $3 WHERE n = $1`, b.N, nb.Envelope, nb.Code[:])
}

func (h guarded) path(sha string) string { return filepath.Join(h.store.Dir, sha) }

// changeFile alters a stored file, as a person with access to the storage could.
func (h guarded) changeFile(sha string) {
	h.t.Helper()
	p := h.path(sha)
	if err := os.Chmod(p, 0o644); err != nil {
		h.t.Fatal(err)
	}
	f, err := os.OpenFile(p, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		h.t.Fatal(err)
	}
	defer f.Close()
	if _, err := f.WriteString("x"); err != nil {
		h.t.Fatal(err)
	}
}

// ---------- on opening a case (SDS 5.1) ----------

func TestOpen_AnHonestCaseOpensAndShowsWhatAwaitsTheAuditor_FR_AUD_05(t *testing.T) {
	h := releasable(t)
	if got := h.open(); !got.AuditorReached || got.Held || len(got.Awaiting) != 0 {
		t.Fatalf("Open = %+v, want the Auditor reached, not held, nothing awaiting", got)
	}
	b := h.mustApply(sess(t, io, recvA, "comment.added", comment("note")))
	if got := h.open(); !slices.Equal(got.Awaiting, []int64{b.N}) {
		t.Fatalf("Open = %+v, want block %d awaiting", got, b.N)
	}
	h.network(true)
	if got := h.open(); got.AuditorReached || !slices.Equal(got.Awaiting, []int64{b.N}) {
		t.Fatalf("Open with the Auditor off = %+v, want it not reached and block %d awaiting", got, b.N)
	}
	if h.recorded() != 0 || h.told() != 0 {
		t.Fatal("an honest case was reported")
	}
}

// Each change is one that only one check of SDS 5.1 can find, or the simplest of its kind. The same
// database is put back after each, and must open again.
func TestOpen_FindsAChangeOfTheBlocksReceiptsOrRows_FR_AUD_05(t *testing.T) {
	h := releasable(t)
	// The newest block of the case changes no row, so that removing it changes no row either.
	h.mustApply(sess(t, io, recvA, "comment.added", comment("first")))
	h.mustApply(sess(t, io, recvA, "comment.added", comment("second")))
	h.deliver()
	h.open()
	blocks := h.caseBlocks(recvA)
	last, middle := blocks[len(blocks)-1], blocks[len(blocks)-2]

	restore := h.backup()
	otherComment := func(e *ledger.Envelope) {
		e.Content = []byte(strings.Replace(string(e.Content), `"second"`, `"altered"`, 1))
	}
	for _, tc := range []struct {
		name   string
		change func(h guarded)
	}{
		{"envelope changed, code not", func(h guarded) {
			h.tamper(`UPDATE ledger_blocks SET envelope = set_byte(envelope, 10, get_byte(envelope, 10) # 1) WHERE n = $1`, last.N)
		}},
		{"block and code changed, receipt kept", func(h guarded) { h.rewriteBlock(last, otherComment) }},
		{"block and code changed, receipt removed: the signed count's last code", func(h guarded) {
			h.rewriteBlock(last, otherComment)
			h.noReceipt(last.N)
		}},
		{"search column action_id changed", func(h guarded) {
			h.tamper(`UPDATE ledger_blocks SET action_id = action_id || 'x' WHERE n = $1`, middle.N)
		}},
		{"newest block removed: the signed count", func(h guarded) {
			h.tamper(`DELETE FROM ledger_blocks WHERE n = $1`, last.N)
			h.noReceipt(last.N)
		}},
		{"a block removed from the middle", func(h guarded) {
			h.tamper(`DELETE FROM ledger_blocks WHERE n = $1`, middle.N)
			h.noReceipt(middle.N)
		}},
		{"receipt signature changed", func(h guarded) {
			h.tamper(`UPDATE receipts SET sig = set_byte(sig, length(sig)-1, get_byte(sig, length(sig)-1) # 1) WHERE n = $1`, middle.N)
		}},
		{"receipt time changed", func(h guarded) {
			h.tamper(`UPDATE receipts SET received_at = received_at + interval '1 hour' WHERE n = $1`, middle.N)
		}},
		{"receipt of another block", func(h guarded) {
			h.tamper(`UPDATE receipts r SET sig = o.sig, code = o.code, received_at = o.received_at FROM receipts o WHERE r.n = $1 AND o.n = $2`, middle.N, last.N)
		}},
		{"case row changed", func(h guarded) { h.tamper(`UPDATE cases SET offence = 'changed' WHERE case_ref = $1`, recvA) }},
		{"case status changed", func(h guarded) { h.tamper(`UPDATE cases SET status = 'released' WHERE case_ref = $1`, recvA) }},
		{"seal number changed", func(h guarded) {
			h.tamper(`UPDATE items SET seal_no = 'S-9999' WHERE case_ref = $1 AND mark = 'M-1'`, recvA)
		}},
		{"item row removed", func(h guarded) { h.tamper(`DELETE FROM items WHERE case_ref = $1 AND mark = 'M-2'`, recvA) }},
		{"file row renamed", func(h guarded) {
			h.tamper(`UPDATE case_files SET name = 'Other.pdf' WHERE case_ref = $1 AND sha256 = decode($2, 'hex')`, recvA, photoABC)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := h
			h.t = t
			restore()
			h.open() // the database as it was passes again
			tc.change(h)
			h.failsOpen()
		})
	}
}

// With the Auditor off the main server still checks what it can check itself.
func TestOpen_WithTheAuditorOffStillFindsABadSignatureAndAChangedRow_FR_AUD_05(t *testing.T) {
	h := releasable(t)
	h.network(true)
	restore := h.backup()
	last := h.lastBlock() // review.approved, signed by the Team Lead; the newest block of the ledger
	for _, tc := range []struct {
		name   string
		change func()
	}{
		{"signature changed", func() {
			h.rewriteBlock(last, func(e *ledger.Envelope) {
				raw, err := base64.StdEncoding.DecodeString(e.Signatures[0].Sig)
				if err != nil {
					t.Fatal(err)
				}
				raw[len(raw)-1] ^= 1
				e.Signatures[0].Sig = base64.StdEncoding.EncodeToString(raw)
			})
			h.tamper(`DELETE FROM receipts WHERE n = $1`, last.N)
		}},
		{"signed with another officer's certificate", func() {
			h.rewriteBlock(last, func(e *ledger.Envelope) { e.Signatures[0] = sign(t, an.Cert, tl.ID, e.Content) })
			h.tamper(`DELETE FROM receipts WHERE n = $1`, last.N)
		}},
		{"item status changed", func() { h.tamper(`UPDATE items SET status = 'received' WHERE case_ref = $1 AND mark = 'M-1'`, recvA) }},
	} {
		tc.change()
		h.failsOpen()
		restore()
		if got := h.open(); got.AuditorReached {
			t.Fatalf("%s: Open = %+v", tc.name, got)
		}
	}
}

// The answer of the Auditor is checked with the pinned key and must belong to this request.
func TestOpen_AForgedOrOldSignedCountFailsTheCheck_FR_AUD_05(t *testing.T) {
	h := releasable(t)
	var old []byte
	h.answers(nil, func(r *http.Request, rec *httptest.ResponseRecorder) { old = append([]byte(nil), rec.Body.Bytes()...) })
	h.open()
	for name, alter := range map[string]func(*http.Request, *httptest.ResponseRecorder){
		"an old answer": func(_ *http.Request, rec *httptest.ResponseRecorder) { replaceBody(rec, old) },
		"another key":   h.forged(audittest.NewECDSA(t), func(c *ledger.CaseCount) {}),
	} {
		h.answers(nil, alter)
		if _, err := h.g.Open(h.ctx, recvA); !errors.Is(err, workflow.ErrCheckFailed) {
			t.Errorf("%s: Open = %v, want ErrCheckFailed", name, err)
		}
		h.noRelease(workflow.ErrCheckFailed)
	}
}

func replaceBody(rec *httptest.ResponseRecorder, b []byte) {
	rec.Body.Reset()
	rec.Body.Write(b)
}

// forged changes the signed count and signs it again with key.
func (h guarded) forged(key *ecdsa.PrivateKey, change func(*ledger.CaseCount)) func(*http.Request, *httptest.ResponseRecorder) {
	return func(r *http.Request, rec *httptest.ResponseRecorder) {
		if r.Method != "GET" {
			return
		}
		var c ledger.CaseCount
		if err := json.Unmarshal(rec.Body.Bytes(), &c); err != nil {
			h.t.Error(err)
			return
		}
		change(&c)
		b, err := c.Bytes()
		if err != nil {
			h.t.Error(err)
			return
		}
		sum := sha256.Sum256(b)
		if c.Sig, err = ecdsa.SignASN1(rand.Reader, key, sum[:]); err != nil {
			h.t.Error(err)
		}
		out, err := json.Marshal(c)
		if err != nil {
			h.t.Error(err)
		}
		replaceBody(rec, out)
	}
}

// backup keeps the blocks, receipts and working rows; the returned function puts them back.
func (h guarded) backup() (restore func()) {
	t := h.t
	t.Helper()
	tables := []string{"ledger_blocks", "receipts", "cases", "case_files", "items"}
	if _, err := h.super.Exec(`CREATE SCHEMA bak`); err != nil {
		t.Fatal(err)
	}
	for _, name := range tables {
		if _, err := h.super.Exec(`CREATE TABLE bak.` + name + ` AS TABLE public.` + name); err != nil {
			t.Fatal(err)
		}
	}
	return func() {
		t.Helper()
		tx, err := h.super.Begin()
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback()
		if _, err := tx.Exec(`SET LOCAL session_replication_role = replica`); err != nil {
			t.Fatal(err)
		}
		for _, name := range tables {
			if _, err := tx.Exec(`DELETE FROM public.` + name); err != nil {
				t.Fatal(err)
			}
			if _, err := tx.Exec(`INSERT INTO public.` + name + ` SELECT * FROM bak.` + name); err != nil {
				t.Fatal(err)
			}
		}
		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}
	}
}

// ---------- before a release (SDS 5.2, FR-AUD-06) ----------

// MVP scenario step 11. The last step before the release was taken while the Auditor was off.
func TestRelease_RefusedWhileTheAuditorIsOffThenSucceedsWithTheReceipts_FR_AUD_06(t *testing.T) {
	e := newEnv(t)
	h := newGuarded(e)
	e.reported(recvA, an, an2)
	h.deliver()
	h.network(true)
	// Work that is not a release goes on without the Auditor.
	approve, err := h.g.Apply(e.ctx, dsc(t, tl, recvA, "review.approved", approveData()), now)
	if err != nil {
		t.Fatalf("review.approved with the Auditor off: %v", err)
	}
	h.noRelease(workflow.ErrNoAuditor)

	*h.at = now.Add(5*time.Minute + time.Second)
	if got, err := h.sender.AlertWaiting(e.ctx); err != nil || !slices.Equal(got, []int64{approve.N}) {
		t.Fatalf("AlertWaiting = %v, %v; want block %d", got, err, approve.N)
	}

	h.network(false)
	h.clock.T = *h.at
	// Back, but the block has no receipt yet.
	h.noRelease(workflow.ErrAwaitingReceipt)
	h.deliver()
	b, err := h.release()
	if err != nil {
		t.Fatalf("release with every receipt: %v", err)
	}
	e.wantCase(recvA, "released", b.N)
}

func TestRelease_RefusedUntilEveryBlockOfTheCaseHasItsReceipt_FR_AUD_06(t *testing.T) {
	h := releasable(t)
	restore := h.backup()
	blocks := h.caseBlocks(recvA)

	// A receipt is missing, though the Auditor has the block.
	h.tamper(`DELETE FROM receipts WHERE n = $1`, blocks[1].N)
	h.noRelease(workflow.ErrAwaitingReceipt)
	restore()
	// A comment that the Auditor never saw.
	b := h.mustApply(sess(t, io, recvA, "comment.added", comment("note")))
	h.noRelease(workflow.ErrAwaitingReceipt)
	// A receipt written by hand does not count.
	h.tamper(`INSERT INTO receipts (n, alg, code, received_at, sig, late) VALUES ($1, 'SHA-256', $2, now(), '\x3000', false)`, b.N, b.Code[:])
	h.noRelease(workflow.ErrCheckFailed)
	h.tamper(`DELETE FROM receipts WHERE n = $1`, b.N)
	h.deliver()
	// A block of no case, and of another case, that waits does not stop this one.
	h.addUser(actor{"u-new", an.Role, 90}, "Analyst Three")
	if _, err := h.release(); err != nil {
		t.Fatalf("release: %v", err)
	}
}

// The count is equal: a block that only the Auditor has, or that only the main server has, stops the release.
func TestRelease_RefusedWhenTheSignedCountDiffers_FR_AUD_05(t *testing.T) {
	h := releasable(t)
	for name, change := range map[string]func(*ledger.CaseCount){
		"a block more at the Auditor": func(c *ledger.CaseCount) { c.Count++ },
		"a block less at the Auditor": func(c *ledger.CaseCount) { c.Count-- },
	} {
		h.answers(nil, h.forged(h.key, change))
		if _, err := h.release(); err == nil {
			t.Fatalf("%s: the release was saved", name)
		}
	}
	h.answers(nil, nil)
	if _, err := h.release(); err != nil {
		t.Fatalf("release: %v", err)
	}
}

// Holds are built in F6.11; the Auditor's answer is where one comes in.
func TestRelease_RefusedForACaseTheAuditorSaysIsHeld_FR_AUD_06(t *testing.T) {
	h := releasable(t)
	h.answers(nil, h.forged(h.key, func(c *ledger.CaseCount) { c.Held = true }))
	if got := h.open(); !got.Held {
		t.Fatalf("Open = %+v, want Held", got)
	}
	h.noRelease(workflow.ErrHeld)
}

// Fail closed: every answer that is not a good signed count refuses the release.
func TestRelease_FailsClosedOnEveryBadAnswerOfTheAuditor_FR_AUD_06(t *testing.T) {
	h := releasable(t)
	for name, alter := range map[string]func(*http.Request, *httptest.ResponseRecorder){
		"error status": func(_ *http.Request, rec *httptest.ResponseRecorder) { rec.Code = http.StatusInternalServerError },
		"not JSON":     func(_ *http.Request, rec *httptest.ResponseRecorder) { replaceBody(rec, []byte("<html>")) },
		"empty":        func(_ *http.Request, rec *httptest.ResponseRecorder) { replaceBody(rec, nil) },
		"unsigned": func(_ *http.Request, rec *httptest.ResponseRecorder) {
			replaceBody(rec, []byte(`{"CaseRef":"50/2026","Count":1}`))
		},
	} {
		h.answers(nil, alter)
		t.Log(name)
		h.noRelease()
	}
}

func TestRelease_AChangedRowOrBlockBlocksItAndAlerts_FR_AUD_05(t *testing.T) {
	h := releasable(t)
	h.tamper(`UPDATE cases SET offence = 'changed' WHERE case_ref = $1`, recvA)
	told, recorded := h.told(), h.recorded()
	h.noRelease(workflow.ErrCheckFailed)
	if h.told() <= told || h.recorded() <= recorded {
		t.Fatal("the failed check was not reported to the Auditor and recorded")
	}
}

// Every file that a block of the case names is read again: documents and photographs of the registration,
// the uploaded evidence file, report files and tool logs.
func TestRelease_AChangedFileBlocksIt_FR_AUD_05(t *testing.T) {
	for name, sha := range map[string]string{
		"request letter and seizure photograph": photoABC,
		"seizure list":                          photoABCDBC,
		"uploaded evidence file":                fileSHA,
		"report of M-1":                         repSHA1,
		"tool log of M-2":                       logSHA2,
	} {
		t.Run(name, func(t *testing.T) {
			h := releasable(t)
			h.changeFile(sha)
			err := h.noRelease(workflow.ErrCheckFailed, storage.ErrMismatch)
			if !strings.Contains(err.Error(), sha) {
				t.Errorf("err = %v, want it to name the file %s", err, sha)
			}
			if h.told() == 0 || h.recorded() == 0 {
				t.Error("the changed file was not reported to the Auditor and recorded")
			}
			// Opening reads no file (SDS 5.1).
			h.open()
		})
	}
}

func TestRelease_AMissingOrUnreadableFileBlocksIt_FR_AUD_05(t *testing.T) {
	h := releasable(t)
	p := h.path(logSHA1)
	if err := os.Rename(p, p+".away"); err != nil {
		t.Fatal(err)
	}
	h.noRelease(workflow.ErrCheckFailed, storage.ErrNotFound)
	// A directory in its place cannot be read.
	if err := os.Mkdir(p, 0o755); err != nil {
		t.Fatal(err)
	}
	h.noRelease()
	if err := os.Remove(p); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(p+".away", p); err != nil {
		t.Fatal(err)
	}
	if _, err := h.release(); err != nil {
		t.Fatalf("release with the file back: %v", err)
	}
}

// An earlier report that a later one replaced is still a file of the case.
func TestRelease_AChangedEarlierReportBlocksIt_FR_AUD_05(t *testing.T) {
	e := newEnv(t)
	h := newGuarded(e)
	e.finalReviewReReported(recvA)
	h.deliver()
	h.changeFile(repSHA1)
	data := releaseData(relEntry("M-1", repSHA1v2), relEntry("M-2", repSHA2))
	_, err := h.g.Apply(e.ctx, dsc(t, lm, recvA, "report.released", data), now)
	if !errors.Is(err, storage.ErrMismatch) {
		t.Fatalf("release = %v, want ErrMismatch", err)
	}
}

// The files are read before the ledger lock is asked for: a changed file is refused while another writer
// holds the lock.
func TestRelease_ReadsTheFilesWithoutHoldingTheLedgerLock_FR_AUD_05(t *testing.T) {
	h := releasable(t)
	h.changeFile(fileSHA)
	holder, err := h.super.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer holder.Rollback()
	if _, err := holder.Exec(`SELECT pg_advisory_xact_lock(1)`); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(h.ctx, time.Minute) // only so that a wrong program fails and does not hang
	defer cancel()
	_, err = h.g.Apply(ctx, dsc(t, lm, recvA, "report.released", goodRelease()), now)
	if !errors.Is(err, storage.ErrMismatch) {
		t.Fatalf("release while the lock is held = %v, want ErrMismatch without waiting for the lock", err)
	}
}

// A block that is saved after the check and before the release was never checked nor receipted.
func TestRelease_RefusedWhenTheCaseGainsABlockWhileItIsBeingSaved_FR_AUD_06(t *testing.T) {
	h := releasable(t)
	ctx, cancel := context.WithTimeout(h.ctx, time.Minute)
	defer cancel()
	locked, finish := make(chan struct{}), make(chan struct{})
	other := make(chan error, 1)
	s := sess(t, io, recvA, "comment.added", comment("meanwhile"))
	go func() {
		_, err := ledger.AppendChecked(ctx, h.app, s, now, func(context.Context, *sql.Tx, ledger.Block) error {
			close(locked)
			<-finish // the ledger lock is held
			return nil
		})
		other <- err
	}()
	select {
	case <-locked:
	case err := <-other:
		t.Fatalf("append: %v", err)
	}
	rel := dsc(t, lm, recvA, "report.released", goodRelease())
	done := make(chan error, 1)
	go func() {
		_, err := h.g.Apply(ctx, rel, now)
		done <- err
	}()
	// Wait until the release waits for the lock: its checks and file reading are then over.
	tick := time.NewTicker(5 * time.Millisecond)
	defer tick.Stop()
	for waiting := 0; waiting == 0; {
		select {
		case err := <-done:
			close(finish)
			<-other
			t.Fatalf("the release ended before it asked for the lock: %v", err)
		case <-tick.C:
		}
		if err := h.super.QueryRow(`SELECT count(*) FROM pg_locks WHERE locktype = 'advisory' AND NOT granted
			AND database = (SELECT oid FROM pg_database WHERE datname = current_database())`).Scan(&waiting); err != nil {
			t.Fatal(err)
		}
	}
	close(finish)
	if err := <-other; err != nil {
		t.Fatal(err)
	}
	if err := <-done; err == nil {
		t.Fatal("the release was saved over a block that was never checked")
	}
	if h.caseStatus(recvA) == "released" {
		t.Fatal("the case is released")
	}
}

// ---------- an uploaded file at receipt (S12) ----------

func TestReceipt_AChangedUploadedFileIsNotReceivedButAMismatchCanBeRecorded_FR_AUD_05(t *testing.T) {
	e := newEnv(t)
	h := newGuarded(e)
	e.ready(recvA, an, an)
	h.network(true) // a receipt does not need the Auditor
	h.changeFile(fileSHA)
	recv := dsc(t, an, recvA, "items.received", recvData(true, fileEntry("M-2", fileSHA)))
	before := e.countBlocks()
	if _, err := h.g.Apply(e.ctx, recv, now); !errors.Is(err, storage.ErrMismatch) || !errors.Is(err, workflow.ErrCheckFailed) {
		t.Fatalf("items.received of a changed file = %v, want ErrCheckFailed and ErrMismatch", err)
	}
	if e.countBlocks() != before {
		t.Fatal("a block was saved")
	}
	// A device has no uploaded file.
	if _, err := h.g.Apply(e.ctx, dsc(t, an, recvA, "items.received", recvData(false, devEntry("M-1"))), now); err != nil {
		t.Fatalf("receipt of the device: %v", err)
	}
	mis := dsc(t, an, recvA, "item.mismatch", mismatchData(fileMis("M-2", photoABC)))
	if _, err := h.g.Apply(e.ctx, mis, now); err != nil {
		t.Fatalf("item.mismatch: %v", err)
	}
}

func TestReceipt_AnUnchangedUploadedFileIsReceived_FR_AUD_05(t *testing.T) {
	e := newEnv(t)
	h := newGuarded(e)
	e.ready(recvA, an, an)
	h.network(true)
	if _, err := h.g.Apply(e.ctx, dsc(t, an, recvA, "items.received", recvData(true, fileEntry("M-2", fileSHA))), now); err != nil {
		t.Fatalf("items.received: %v", err)
	}
}

// ---------- before a download (SDS 5.2) ----------

func TestCheckDownload_AReleasedCaseWithEveryReceiptAndFilePasses_FR_AUD_05(t *testing.T) {
	h := releasable(t)
	if err := h.g.CheckDownload(h.ctx, recvA); !errors.Is(err, workflow.ErrOutOfOrder) {
		t.Fatalf("before the release: %v, want ErrOutOfOrder", err)
	}
	if _, err := h.release(); err != nil {
		t.Fatalf("release: %v", err)
	}
	// The IO can download only after the release block has its receipt.
	if err := h.g.CheckDownload(h.ctx, recvA); !errors.Is(err, workflow.ErrAwaitingReceipt) {
		t.Fatalf("release block not receipted: %v, want ErrAwaitingReceipt", err)
	}
	h.deliver()
	if err := h.g.CheckDownload(h.ctx, recvA); err != nil {
		t.Fatalf("CheckDownload: %v", err)
	}
}

func TestCheckDownload_RefusesOnAChangedFileARowOrNoAuditor_FR_AUD_05(t *testing.T) {
	h := releasedCase(t)
	h.network(true)
	if err := h.g.CheckDownload(h.ctx, recvA); !errors.Is(err, workflow.ErrNoAuditor) {
		t.Fatalf("Auditor off: %v, want ErrNoAuditor", err)
	}
	h.network(false)
	h.changeFile(repSHA2)
	if err := h.g.CheckDownload(h.ctx, recvA); !errors.Is(err, workflow.ErrCheckFailed) || !errors.Is(err, storage.ErrMismatch) {
		t.Fatalf("changed report: %v, want ErrCheckFailed and ErrMismatch", err)
	}
	if h.told() == 0 || h.recorded() == 0 {
		t.Error("the changed report was not reported to the Auditor and recorded")
	}
}

func TestCheckDownload_RefusesAChangedRow_FR_AUD_05(t *testing.T) {
	h := releasedCase(t)
	h.tamper(`UPDATE items SET seal_no = 'S-9999' WHERE case_ref = $1 AND mark = 'M-1'`, recvA)
	if err := h.g.CheckDownload(h.ctx, recvA); !errors.Is(err, workflow.ErrCheckFailed) {
		t.Fatalf("CheckDownload = %v, want ErrCheckFailed", err)
	}
}

// The file check belongs to the live saving only: the rows are rebuilt from the blocks and the Auditor takes
// the release block when the files are gone.
func TestRebuild_AndTheAuditorNeedNoFiles_FR_AUD_05(t *testing.T) {
	h := releasable(t)
	if _, err := h.release(); err != nil {
		t.Fatalf("release: %v", err)
	}
	if err := os.RemoveAll(h.store.Dir); err != nil {
		t.Fatal(err)
	}
	h.deliver()
	h.rebuildsAsLive()
}

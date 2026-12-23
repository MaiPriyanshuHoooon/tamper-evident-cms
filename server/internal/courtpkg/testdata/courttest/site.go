// Package courttest is a main server and a real Auditor behind TLS, with two released cases, for the court
// package tests.
//
// THE MAIN SERVER'S INTERFACE UNDER TEST
//
//	courtpkg.Officer{ID string; Role auth.Role}
//	courtpkg.Export(ctx, g workflow.Guard, by courtpkg.Officer, caseRef string, w io.Writer) error
//	  g is the guard the web addresses use. How the Auditor gives its statement and checkpoint is free.
package courttest

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"database/sql"
	"encoding/hex"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/courtpkg"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db/dbtest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/feed"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/storage"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/users"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/workflow"
)

// CaseA is exported; CaseB is another case of the same ledger that must never appear with it.
const (
	CaseA = "318/2026"
	CaseB = "9/2026"
)

// The texts of the files the two cases name. Their digests are the constants of audittest, computed outside Go.
const (
	ReportM1 = "Examination report for item M-1: acquisition verified, no anomalies recorded."
	ReportM2 = "Examination report for item M-2: file set reviewed, no anomalies recorded."
	logM1    = "Tool log for item M-1: acquisition started; acquisition finished; hashes verified."
	logM2    = "Tool log for item M-2: files enumerated; hashes computed; report generated."
)

var (
	LM = courtpkg.Officer{ID: audittest.LM.ID, Role: auth.LabManager}
	IO = courtpkg.Officer{ID: audittest.IO.ID, Role: auth.IO}
)

// Site is both servers. Every clock is Clock.
type Site struct {
	PKI     *audittest.PKI
	Chain   *audittest.Chain
	Super   *sql.DB // superuser of the main database
	App     *sql.DB
	RO      *sql.DB // the main database as cms_auditor_ro
	Auditor *auditor.Auditor
	// AuditorDB and AuditorKey are what Auditor was made with, for a second one on the same database.
	AuditorDB  *sql.DB
	AuditorKey *auditor.Key
	Key        *ecdsa.PrivateKey // the Auditor's
	Clock      *audittest.Clock
	Dir        string // the evidence store
	Sender     *feed.Sender
	Guard      workflow.Guard
	Down       *atomic.Bool // the line to the Auditor is cut
}

// New has cases A and B released, every block receipted and a checkpoint signed. The Lab Manager's certificate
// ends one hour after the signing. more adds blocks to the ledger before it is loaded.
func New(t testing.TB, more ...func(*audittest.Chain)) *Site {
	t.Helper()
	ctx := context.Background()
	s := &Site{PKI: audittest.NewPKI(t), Clock: &audittest.Clock{T: audittest.Time}, Dir: t.TempDir(), Down: &atomic.Bool{}}
	s.PKI.Issue(audittest.LM.Cert, audittest.Time.Add(time.Hour))
	s.Chain = audittest.NewChainWith(t, s.PKI)
	s.Chain.AddUser(audittest.IO2) // signs nothing
	s.Chain.Case(CaseA, audittest.Released)
	s.Chain.Case(CaseB, audittest.Released)
	for _, m := range more {
		m(s.Chain)
	}

	murl, super := dbtest.New(t)
	if err := db.Migrate(ctx, super, db.Migrations); err != nil {
		t.Fatal(err)
	}
	s.Super, s.App = super, dbtest.As(t, murl, "cms_app")
	s.RO = dbtest.As(t, murl, "cms_auditor_ro")
	audittest.StoreList(t, super, s.PKI.CRL)
	store := &storage.Store{Dir: s.Dir, DB: s.App}
	for text, want := range map[string]string{
		"abc": audittest.PhotoABC, "abcdbcdecdefdefgefghfghighijhijkijkljklmklmnlmnomnopnopq": audittest.PhotoABCDBC,
		strings.Repeat("a", 1_000_000): audittest.FileSHA,
		ReportM1:                       audittest.RepSHA1, logM1: audittest.LogSHA1,
		ReportM2: audittest.RepSHA2, logM2: audittest.LogSHA2,
	} {
		f, err := store.Put(ctx, strings.NewReader(text), "application/pdf", 2<<20, audittest.Time)
		if err != nil {
			t.Fatal(err)
		}
		if got := hex.EncodeToString(f.SHA256[:]); got != want {
			t.Fatalf("stored %s, want %s", got, want)
		}
	}
	for _, b := range s.Chain.Blocks {
		s.insert(t, b)
	}
	lists := &auth.RevocationLists{DB: super}
	if err := workflow.Rebuild(ctx, super, s.PKI.Pool, lists); err != nil {
		t.Fatalf("fixture: rebuild the case tables: %v", err)
	}
	if err := users.Rebuild(ctx, super, s.PKI.Pool, lists); err != nil {
		t.Fatalf("fixture: rebuild the users: %v", err)
	}

	aurl, admin := audittest.NewDB(t)
	audittest.StoreList(t, admin, s.PKI.CRL)
	path, private := audittest.KeyFile(t)
	key, err := auditor.LoadKey(path)
	if err != nil {
		t.Fatal(err)
	}
	s.Key = private
	s.AuditorDB, s.AuditorKey = dbtest.As(t, aurl, "cms_auditor"), key
	s.Auditor = auditor.New(s.AuditorDB, key, s.Clock.Now, s.PKI.Pool)
	handler := s.Auditor.Handler()
	server, main := audittest.NewCert(t, "auditor"), audittest.NewCert(t, "main")
	ts := audittest.ServeTLS(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.Down.Load() {
			panic(http.ErrAbortHandler)
		}
		handler.ServeHTTP(w, r)
	}), auditor.ServerTLS(server.TLS, main.FP))
	now := func() time.Time { return s.Clock.T }
	if s.Sender, err = feed.New(s.App, ts.URL, feed.ClientTLS(main.TLS, server.FP), &private.PublicKey, now); err != nil {
		t.Fatal(err)
	}
	s.Guard = workflow.Guard{DB: s.App, Auditor: s.Sender, Files: store, Roots: s.PKI.Pool,
		Lists: &auth.RevocationLists{DB: s.App}, Now: now}
	s.Deliver(t)
	s.Check(t)
	return s
}

func (s *Site) insert(t testing.TB, b ledger.Block) {
	t.Helper()
	var ref, seq any
	if b.CaseRef != "" {
		ref, seq = b.CaseRef, b.CaseSeq
	}
	if _, err := s.Super.Exec(`INSERT INTO ledger_blocks (n, case_ref, case_seq, action_id, alg, code, envelope)
		VALUES ($1, $2, $3, $4, $5, $6, $7)`, b.N, ref, seq, b.ActionID, b.Alg, b.Code[:], b.Envelope); err != nil {
		t.Fatalf("insert block %d: %v", b.N, err)
	}
}

// Comment saves one more block of the case and does not send it.
func (s *Site) Comment(t testing.TB, ref, text string) ledger.Block {
	t.Helper()
	s.Chain.At = s.Clock.T
	b := s.Chain.Push(s.Chain.Session(audittest.IO, ref, "comment.added", map[string]any{"text": text}))
	s.insert(t, b)
	return b
}

// Deliver sends every waiting block to the Auditor.
func (s *Site) Deliver(t testing.TB) {
	t.Helper()
	if _, err := s.Sender.Send(context.Background()); err != nil {
		t.Fatalf("Send: %v", err)
	}
}

// Check is the Auditor's full check, which signs a checkpoint.
func (s *Site) Check(t testing.TB) {
	t.Helper()
	res, err := s.Auditor.Check(context.Background(), s.RO)
	if err != nil || len(res.Differences) != 0 {
		t.Fatalf("full check: %+v, %v", res.Differences, err)
	}
}

// Codes are the codes of the whole ledger, block 1 first.
func (s *Site) Codes(t testing.TB) [][32]byte {
	t.Helper()
	rows, err := s.Super.Query(`SELECT code FROM ledger_blocks ORDER BY n`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out [][32]byte
	for rows.Next() {
		var c []byte
		if err := rows.Scan(&c); err != nil {
			t.Fatal(err)
		}
		out = append(out, [32]byte(c))
	}
	return out
}

// Tamper runs one statement on the main database with triggers switched off.
func (s *Site) Tamper(t testing.TB, query string, args ...any) {
	t.Helper()
	tx, err := s.Super.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`SET LOCAL session_replication_role = replica`); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(query, args...); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
}

// Hold lets the Auditor find a changed seal number of the case, then puts the row back. It returns the alert.
func (s *Site) Hold(t testing.TB, ref string) int64 {
	t.Helper()
	ctx := context.Background()
	const set = `UPDATE items SET seal_no = $2 WHERE case_ref = $1 AND mark = 'M-1'`
	s.Tamper(t, set, ref, "S-9999")
	if _, err := s.Auditor.Compare(ctx, s.RO); err != nil {
		t.Fatal(err)
	}
	s.Tamper(t, set, ref, "S-1001")
	holds, err := s.Auditor.Holds(ctx)
	if err != nil || len(holds) == 0 {
		t.Fatalf("no hold: %v", err)
	}
	return holds[len(holds)-1].Alert
}

// The incident record the Auditor writes.
var Record = auditor.Record{Account: "cms_owner", Session: "4711",
	Cause: "A seal number was changed directly in the database.", Restoration: "The row was put back from the Auditor's copy."}

// Release records the incident, has both officers sign, saves the hold blocks and checks again.
func (s *Site) Release(t testing.TB, alert int64) {
	t.Helper()
	ctx := context.Background()
	s.Check(t)
	if err := s.Auditor.RecordIncident(ctx, alert, audittest.AU.ID, Record); err != nil {
		t.Fatal(err)
	}
	content, err := s.Auditor.Prepare(ctx, alert, "hold.released", audittest.AU.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, by := range []audittest.Actor{audittest.AU, audittest.LM} {
		if err := s.Auditor.Sign(ctx, content, s.PKI.Sign(by.Cert, by.ID, content)); err != nil {
			t.Fatalf("sign by %s: %v", by.ID, err)
		}
	}
	if _, err := s.Guard.SyncHolds(ctx); err != nil {
		t.Fatal(err)
	}
	s.Deliver(t)
	holds, err := s.Auditor.Holds(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, h := range holds {
		if h.Released.IsZero() {
			t.Fatalf("fixture: the hold of alert %d still lasts", h.Alert)
		}
	}
	s.Check(t)
}

// Export is the package of the case as the Lab Manager gets it.
func (s *Site) Export(t testing.TB, ref string) []byte {
	t.Helper()
	var out bytes.Buffer
	if err := courtpkg.Export(context.Background(), s.Guard, LM, ref, &out); err != nil {
		t.Fatalf("Export %s: %v", ref, err)
	}
	return out.Bytes()
}

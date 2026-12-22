package auditor_test

// A main server's database and an Auditor, for the checks of F6.3 to F6.5.
//
// The main database is real: the blocks of a test chain are inserted into
// ledger_blocks, the files they name into files, and the working tables are built
// by workflow.Rebuild and users.Rebuild. The Auditor gets the same blocks through
// Receive. The checks read the main database as cms_auditor_ro. Tampering is done
// by the superuser with triggers switched off, as a person with full control of
// the main database could do.

import (
	"context"
	"database/sql"
	"encoding/hex"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db/dbtest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/users"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/workflow"
)

const caseB = "9/2026"

// The working tables: every one that is a projection of the blocks.
var workingTables = []string{"cases", "case_files", "items", "users"}

// fakeClock is the Auditor's clock. Watch and a running Compare read it from
// other goroutines, so it is locked.
type fakeClock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *fakeClock) advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(d)
}

type site struct {
	env                   // the Auditor's side; env.a receives the blocks
	aud  *auditor.Auditor // the same Auditor database, on the clock clk: it does the checks
	clk  *fakeClock
	c    *audittest.Chain // the blocks, as the honest main server made them
	main *sql.DB          // superuser of the main database
	murl string
	ro   *sql.DB // the main database as cms_auditor_ro
}

// The blocks of the ordinary ledger: 8 of installation and 6 that add the staff,
// then case A from its registration at index 14. midBlock is its items.received,
// otherBlock its second items.received; both are signed case blocks.
const (
	midBlock   = 17
	otherBlock = 19
)

// ordinary is a small ledger in which every working table has rows, and every
// column that a later step sets is set in some row.
func ordinary(c *audittest.Chain) {
	c.Case(caseA, audittest.Released)
	c.Push(c.Session(audittest.IO, caseA, "comment.added", map[string]any{"text": "Report received."}))
	c.Push(c.DSC(audittest.AN, caseA, "items.resealed", map[string]any{"items": []any{"M-1"}, "reseals": []any{map[string]any{
		"mark": "M-1", "new_seal_no": "S-2001",
		"seal_impression":    map[string]any{"alg": "SHA-256", "sha256": audittest.PhotoABCDBC},
		"condition_resealed": audittest.Condition(audittest.PhotoABC)}}}))
	c.Push(c.DSC(audittest.LM, caseA, "item.kept", map[string]any{"items": []any{"M-2"},
		"reasons": []any{map[string]any{"mark": "M-2", "reason": "Appeal pending"}}}))
	c.Case(caseB, audittest.Registered)
}

// newSite has the chain in both databases.
func newSite(t *testing.T) *site {
	t.Helper()
	s := newUnloadedSite(t)
	ordinary(s.c)
	for _, i := range []int{midBlock, otherBlock} {
		if s.c.Blocks[i].CaseRef != caseA {
			t.Fatalf("fixture: block %d is not of case %s", i+1, caseA)
		}
	}
	s.loadMain(t)
	s.deliverFirst(t, len(s.c.Blocks))
	return s
}

// newUnloadedSite has an empty chain (but for the preamble) and empty databases.
func newUnloadedSite(t *testing.T) *site {
	t.Helper()
	e := newEnv(t)
	murl, main := dbtest.New(t)
	if err := migrateMain(main); err != nil {
		t.Fatal(err)
	}
	clk := &fakeClock{t: audittest.Time}
	return &site{
		env: e, clk: clk, c: e.chain(t), main: main, murl: murl,
		aud: auditor.New(e.svc, e.key, clk.Now, e.pki.Pool),
		ro:  dbtest.As(t, murl, "cms_auditor_ro"),
	}
}

// loadMain puts the whole chain into the main database and builds its working tables.
func (s *site) loadMain(t testing.TB) {
	t.Helper()
	ctx := context.Background()
	audittest.StoreList(t, s.main, s.pki.CRL)
	for _, sha := range []string{audittest.PhotoABC, audittest.PhotoABCDBC, audittest.FileSHA,
		audittest.RepSHA1, audittest.LogSHA1, audittest.RepSHA2, audittest.LogSHA2} {
		raw, err := hex.DecodeString(sha)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := s.main.Exec(`INSERT INTO files (sha256, alg, size, media_type, path, stored_at)
			VALUES ($1, 'SHA-256', 1, 'application/pdf', $2, $3)`, raw, sha, audittest.Time); err != nil {
			t.Fatal(err)
		}
	}
	tx, err := s.main.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	for _, b := range s.c.Blocks {
		insertMainBlock(t, tx, b)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	s.rebuild(t)
}

// rebuild fills the empty working tables of the main database from its blocks.
func (s *site) rebuild(t testing.TB) {
	t.Helper()
	lists := &auth.RevocationLists{DB: s.main}
	if err := workflow.Rebuild(context.Background(), s.main, s.pki.Pool, lists); err != nil {
		t.Fatalf("fixture: rebuild the case tables: %v", err)
	}
	if err := users.Rebuild(context.Background(), s.main, s.pki.Pool, lists); err != nil {
		t.Fatalf("fixture: rebuild the users: %v", err)
	}
}

type execer interface {
	Exec(query string, args ...any) (sql.Result, error)
}

func insertMainBlock(t testing.TB, db execer, b ledger.Block) {
	t.Helper()
	var ref, seq any
	if b.CaseRef != "" {
		ref, seq = b.CaseRef, b.CaseSeq
	}
	if _, err := db.Exec(`INSERT INTO ledger_blocks (n, case_ref, case_seq, action_id, alg, code, envelope)
		VALUES ($1, $2, $3, $4, $5, $6, $7)`, b.N, ref, seq, b.ActionID, b.Alg, b.Code[:], b.Envelope); err != nil {
		t.Fatalf("insert block %d: %v", b.N, err)
	}
}

// deliverFirst sends the first n blocks of the chain to the Auditor.
func (s *site) deliverFirst(t *testing.T, n int) {
	t.Helper()
	s.load(t, &audittest.Chain{Blocks: s.c.Blocks[:n]})
}

// tamper runs one statement on the main database with triggers and foreign keys
// switched off.
func (s *site) tamper(t *testing.T, query string, args ...any) {
	t.Helper()
	asReplica(t, s.main, func(tx *sql.Tx) {
		res, err := tx.Exec(query, args...)
		if err != nil {
			t.Fatalf("tamper: %v\n%s", err, query)
		}
		if n, err := res.RowsAffected(); err == nil && n == 0 && len(query) > 6 && query[:6] != "ALTER " {
			t.Fatalf("tamper changed no row: %s", query)
		}
	})
}

func asReplica(t *testing.T, conn *sql.DB, do func(tx *sql.Tx)) {
	t.Helper()
	tx, err := conn.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`SET LOCAL session_replication_role = replica`); err != nil {
		t.Fatal(err)
	}
	do(tx)
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
}

// backup keeps a copy of the blocks and working tables; the returned function puts it back.
func (s *site) backup(t *testing.T) (restore func()) {
	t.Helper()
	tables := append([]string{"ledger_blocks"}, workingTables...)
	if _, err := s.main.Exec(`CREATE SCHEMA bak`); err != nil {
		t.Fatal(err)
	}
	for _, name := range tables {
		if _, err := s.main.Exec(fmt.Sprintf(`CREATE TABLE bak.%s AS TABLE public.%s`, name, name)); err != nil {
			t.Fatal(err)
		}
	}
	return func() {
		t.Helper()
		asReplica(t, s.main, func(tx *sql.Tx) {
			for _, name := range tables {
				if _, err := tx.Exec(`DELETE FROM public.` + name); err != nil {
					t.Fatal(err)
				}
				if _, err := tx.Exec(fmt.Sprintf(`INSERT INTO public.%s SELECT * FROM bak.%s`, name, name)); err != nil {
					t.Fatal(err)
				}
			}
		})
	}
}

func (s *site) compare(t *testing.T) auditor.Result {
	t.Helper()
	res, err := s.aud.Compare(context.Background(), s.ro)
	if err != nil {
		t.Fatalf("Compare: %v", err)
	}
	return res
}

// clean compares and expects no difference.
func (s *site) clean(t *testing.T) {
	t.Helper()
	if res := s.compare(t); len(res.Differences) != 0 {
		t.Fatalf("Compare found %+v, want no difference", res.Differences)
	}
}

func (s *site) alerts(t *testing.T) []auditor.Alert {
	t.Helper()
	got, err := s.aud.Alerts(context.Background())
	if err != nil {
		t.Fatalf("Alerts: %v", err)
	}
	return got
}

func ofKind(alerts []auditor.Alert, kind string) []auditor.Alert {
	var out []auditor.Alert
	for _, a := range alerts {
		if a.Kind == kind {
			out = append(out, a)
		}
	}
	return out
}

func inTable(res auditor.Result, table string) bool {
	for _, d := range res.Differences {
		if d.Table == table {
			return true
		}
	}
	return false
}

package ledger_test

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db/dbtest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

// appDB returns a fully migrated test database, signed in as the real
// application account cms_app.
func appDB(t *testing.T) *sql.DB {
	t.Helper()
	u, conn := dbtest.New(t)
	if err := db.Migrate(context.Background(), conn, db.Migrations); err != nil {
		t.Fatal(err)
	}
	return dbtest.As(t, u, "cms_app")
}

var fixedTime = time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC)

// signedFor builds a Signed with one fake signature. caseRef may be empty.
func signedFor(t *testing.T, caseRef string) ledger.Signed {
	t.Helper()
	id, err := ledger.NewID()
	if err != nil {
		t.Fatal(err)
	}
	content, err := ledger.Content{
		Action: "evidence.add", Actor: "officer-1", Case: caseRef,
		Data: map[string]any{}, ID: id, Role: "io", Time: fixedTime,
	}.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	return ledger.Signed{
		Content: content,
		Signatures: []ledger.Signature{{
			By: "officer-1", Certs: []string{"AAAA"}, CRLs: []string{"BBBB"}, Sig: "CCCC",
		}},
	}
}

func countRows(t *testing.T, conn *sql.DB) int {
	t.Helper()
	var n int
	if err := conn.QueryRow(`SELECT count(*) FROM ledger_blocks`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

type row struct {
	n        int64
	caseRef  sql.NullString
	caseSeq  sql.NullInt64
	actionID string
	alg      string
	code     []byte
	envelope []byte
}

func readRows(t *testing.T, conn *sql.DB) []row {
	t.Helper()
	rs, err := conn.Query(`SELECT n, case_ref, case_seq, action_id, alg, code, envelope FROM ledger_blocks ORDER BY n`)
	if err != nil {
		t.Fatal(err)
	}
	defer rs.Close()
	var out []row
	for rs.Next() {
		var r row
		if err := rs.Scan(&r.n, &r.caseRef, &r.caseSeq, &r.actionID, &r.alg, &r.code, &r.envelope); err != nil {
			t.Fatal(err)
		}
		out = append(out, r)
	}
	if err := rs.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestLedger_ConcurrentAppendsMakeOneChain_FR_LED_06(t *testing.T) {
	conn := appDB(t)
	ctx := context.Background()
	const total = 50
	cases := []string{"CASE-A", "CASE-B", "CASE-C"}

	items := make([]ledger.Signed, total)
	for i := range items {
		ref := ""
		if i%5 != 4 { // every fifth block belongs to no case
			ref = cases[i%len(cases)]
		}
		items[i] = signedFor(t, ref)
	}

	var wg sync.WaitGroup
	for _, s := range items {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := ledger.Append(ctx, conn, s, fixedTime); err != nil {
				t.Errorf("append refused: %v", err)
			}
		}()
	}
	wg.Wait()

	rows := readRows(t, conn)
	if len(rows) != total {
		t.Fatalf("got %d rows, want %d", len(rows), total)
	}
	lastSeq := map[string]int64{}
	var prevCode []byte
	for i, r := range rows {
		if r.n != int64(i+1) {
			t.Fatalf("row %d has n=%d, want %d", i, r.n, i+1)
		}
		b, err := ledger.FromEnvelope(r.envelope)
		if err != nil {
			t.Fatalf("n=%d: envelope does not parse: %v", r.n, err)
		}
		if b.N != r.n || b.ActionID != r.actionID || b.Alg != r.alg || !bytes.Equal(b.Code[:], r.code) {
			t.Errorf("n=%d: columns differ from the envelope", r.n)
		}
		if got := ledger.Code(r.envelope); !bytes.Equal(got[:], r.code) {
			t.Errorf("n=%d: stored code is not SHA-256 of the envelope", r.n)
		}
		env, err := ledger.ParseEnvelope(r.envelope)
		if err != nil {
			t.Fatal(err)
		}
		wantPrev := make([]byte, 32)
		if i > 0 {
			wantPrev = prevCode
		}
		if !bytes.Equal(env.Prev[:], wantPrev) {
			t.Errorf("n=%d: prev is not the code of the block before", r.n)
		}
		prevCode = r.code

		if b.CaseRef == "" {
			if r.caseRef.Valid || r.caseSeq.Valid || b.CaseSeq != 0 {
				t.Errorf("n=%d: no-case block must have NULL case_ref and case_seq", r.n)
			}
			continue
		}
		if !r.caseRef.Valid || r.caseRef.String != b.CaseRef || !r.caseSeq.Valid || r.caseSeq.Int64 != b.CaseSeq {
			t.Errorf("n=%d: case columns differ from the envelope", r.n)
		}
		lastSeq[b.CaseRef]++
		if b.CaseSeq != lastSeq[b.CaseRef] {
			t.Errorf("n=%d case %s: case_seq=%d, want %d (no gap)", r.n, b.CaseRef, b.CaseSeq, lastSeq[b.CaseRef])
		}
	}
	if len(lastSeq) != len(cases) {
		t.Errorf("saw %d cases, want %d", len(lastSeq), len(cases))
	}
}

func TestLedger_AppendReturnsSavedBlock_FR_LED_06(t *testing.T) {
	conn := appDB(t)
	b, err := ledger.Append(context.Background(), conn, signedFor(t, "CASE-A"), fixedTime)
	if err != nil {
		t.Fatal(err)
	}
	rows := readRows(t, conn)
	if len(rows) != 1 || b.N != 1 || b.CaseSeq != 1 || !bytes.Equal(b.Envelope, rows[0].envelope) || !bytes.Equal(b.Code[:], rows[0].code) {
		t.Errorf("returned block %+v does not match the saved row", b)
	}
}

func TestLedger_ReplayedIDRefused_FR_LED_06(t *testing.T) {
	conn := appDB(t)
	ctx := context.Background()
	s := signedFor(t, "CASE-A")
	if _, err := ledger.Append(ctx, conn, s, fixedTime); err != nil {
		t.Fatal(err)
	}
	_, err := ledger.Append(ctx, conn, s, fixedTime)
	if !errors.Is(err, ledger.ErrIDUsed) {
		t.Fatalf("second append: got %v, want ErrIDUsed", err)
	}
	if n := countRows(t, conn); n != 1 {
		t.Errorf("row count = %d, want 1", n)
	}
}

func TestLedger_BadInputSavesNothing_FR_LED_06(t *testing.T) {
	conn := appDB(t)
	ctx := context.Background()

	both := signedFor(t, "CASE-A")
	both.Session = 7

	nonCanon := signedFor(t, "CASE-A")
	nonCanon.Content = json.RawMessage(strings.Replace(string(nonCanon.Content), `{"action"`, `{ "action"`, 1))

	for name, s := range map[string]ledger.Signed{"signatures and session": both, "non-canonical content": nonCanon} {
		if _, err := ledger.Append(ctx, conn, s, fixedTime); err == nil {
			t.Errorf("%s: want an error, got none", name)
		}
	}
	if n := countRows(t, conn); n != 0 {
		t.Errorf("row count = %d, want 0", n)
	}
}

func TestLedger_SavedAtStoredInUTC_FR_LED_06(t *testing.T) {
	conn := appDB(t)
	ist := time.FixedZone("IST", 5*3600+30*60)
	at := time.Date(2026, 12, 15, 10, 30, 0, 0, ist)
	if _, err := ledger.Append(context.Background(), conn, signedFor(t, ""), at); err != nil {
		t.Fatal(err)
	}
	rows := readRows(t, conn)
	if len(rows) != 1 {
		t.Fatalf("got %d rows, want 1", len(rows))
	}
	var env struct {
		SavedAt string `json:"saved_at"`
	}
	if err := json.Unmarshal(rows[0].envelope, &env); err != nil {
		t.Fatal(err)
	}
	if env.SavedAt != "2026-12-15T05:00:00Z" {
		t.Errorf("saved_at = %q, want 2026-12-15T05:00:00Z", env.SavedAt)
	}
}

func TestLedger_SessionActionSavedAsSession_FR_LED_06(t *testing.T) {
	conn := appDB(t)
	s := signedFor(t, "CASE-A")
	s.Signatures = nil
	s.Session = 7
	if _, err := ledger.Append(context.Background(), conn, s, fixedTime); err != nil {
		t.Fatal(err)
	}
	rows := readRows(t, conn)
	if len(rows) != 1 {
		t.Fatalf("got %d rows, want 1", len(rows))
	}
	var env struct {
		Kind    string `json:"kind"`
		Session struct {
			No int64 `json:"no"`
		} `json:"session"`
	}
	if err := json.Unmarshal(rows[0].envelope, &env); err != nil {
		t.Fatal(err)
	}
	if env.Kind != "session" || env.Session.No != 7 {
		t.Errorf("kind=%q session=%d, want session and 7", env.Kind, env.Session.No)
	}
}

// FR-LED-03 in code: nothing in the ledger package may change or remove rows.
func TestLedger_NoUpdateDeleteTruncateInCode_FR_LED_03(t *testing.T) {
	files, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	table := regexp.MustCompile(`(?i)ledger_blocks|receipts`)
	verb := regexp.MustCompile(`(?i)\b(update|delete|truncate)\b`)
	checked := 0
	for _, f := range files {
		name := f.Name()
		if f.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		checked++
		src, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		for i, line := range strings.Split(string(src), "\n") {
			if table.MatchString(line) && verb.MatchString(line) {
				t.Errorf("%s:%d changes or removes ledger rows: %s", name, i+1, strings.TrimSpace(line))
			}
		}
	}
	if checked == 0 {
		t.Fatal("no production files found to check")
	}
}

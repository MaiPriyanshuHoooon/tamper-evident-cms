package auditor_test

// F9.5 (NFR-AVL-01, G-04, G-05): records that a restored backup of the main server lacks are put back from the
// Auditor's copy. The Auditor writes its copy with a signed statement (CopyOut); the file is read and checked
// (ledger.ReadCopy) and put into the restored database (workflow.PutBack), as cms_app.

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditlog"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db/dbtest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/storage"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/users"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/workflow"
)

// restoredSite is a main database as a backup made after the first blocks of the chain restores it, and the
// storage of the files as it is today.
type restoredSite struct {
	*site
	url   string
	db    *sql.DB // superuser
	app   *sql.DB // cms_app, which puts the records back
	files string
	// second is the folder of the second store; empty when there is none.
	second string
}

// The blocks that the backup holds: the installation and the staff, case A registered and accepted.
const backupAt = 16

// restoreTo gives the site a second main database that holds the first n blocks of the chain, their receipts,
// the rows they give and the rows of the files that were stored by then.
func (s *site) restoreTo(t *testing.T, n int) *restoredSite {
	t.Helper()
	url, super := dbtest.New(t)
	if err := migrateMain(super); err != nil {
		t.Fatal(err)
	}
	audittest.StoreList(t, super, s.pki.CRL)
	r := &restoredSite{site: s, url: url, db: super, app: dbtest.As(t, url, "cms_app"), files: t.TempDir()}
	for sha, body := range released {
		if err := os.WriteFile(filepath.Join(r.files, sha), []byte(body), 0o444); err != nil {
			t.Fatal(err)
		}
	}
	tx, err := super.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	for _, b := range s.c.Blocks[:n] {
		insertMainBlock(t, tx, b)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	named, err := workflow.NamedFiles(caseBlocks(s.c.Blocks[:n]))
	if err != nil {
		t.Fatal(err)
	}
	for _, sha := range named {
		name := hex.EncodeToString(sha[:])
		if _, err := super.Exec(`INSERT INTO files (sha256, alg, size, media_type, path, stored_at)
			VALUES ($1, 'SHA-256', 1, 'application/pdf', $2, $3)`, sha[:], name, audittest.Time); err != nil {
			t.Fatal(err)
		}
	}
	lists := &auth.RevocationLists{DB: super}
	if err := workflow.Rebuild(context.Background(), super, s.pki.Pool, lists); err != nil {
		t.Fatalf("fixture: rebuild: %v", err)
	}
	if err := users.Rebuild(context.Background(), super, s.pki.Pool, lists); err != nil {
		t.Fatalf("fixture: rebuild: %v", err)
	}
	r.receiptsFromAuditor(t, n)
	return r
}

func caseBlocks(blocks []ledger.Block) []ledger.Block {
	return slices.DeleteFunc(slices.Clone(blocks), func(b ledger.Block) bool { return b.CaseRef == "" })
}

// receiptsFromAuditor gives the restored database the receipts of its first n blocks, as the feed had.
func (r *restoredSite) receiptsFromAuditor(t *testing.T, n int) {
	t.Helper()
	rows, err := r.admin.Query(`SELECT n, alg, code, received_at, sig, late FROM receipts WHERE n <= $1 ORDER BY n`, n)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var rec ledger.Receipt
		var code []byte
		if err := rows.Scan(&rec.N, &rec.Alg, &code, &rec.Time, &rec.Sig, &rec.Late); err != nil {
			t.Fatal(err)
		}
		if _, err := r.db.Exec(`INSERT INTO receipts (n, alg, code, received_at, sig, late) VALUES ($1, $2, $3, $4, $5, $6)`,
			rec.N, rec.Alg, code, rec.Time, rec.Sig, rec.Late); err != nil {
			t.Fatal(err)
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
}

func (s *site) copyOut(t *testing.T) []byte {
	t.Helper()
	var file bytes.Buffer
	if _, err := s.aud.CopyOut(context.Background(), &file); err != nil {
		t.Fatalf("CopyOut: %v", err)
	}
	return file.Bytes()
}

// putBack reads the file with the Auditor's public key and puts it into the restored database.
func (r *restoredSite) putBack(file []byte) (workflow.PutBackReport, error) {
	c, err := ledger.ReadCopy(bytes.NewReader(file), r.key.Public())
	if err != nil {
		return workflow.PutBackReport{}, err
	}
	return workflow.PutBack(context.Background(), r.app, c, workflow.PutBackOptions{Roots: r.pki.Pool,
		AuditorKey: r.key.Public(), Files: &storage.Store{Dir: r.files, DB: r.app}, Second: r.second, Now: r.clk.Now})
}

func (r *restoredSite) mustPutBack(t *testing.T, file []byte) workflow.PutBackReport {
	t.Helper()
	done, err := r.putBack(file)
	if err != nil {
		t.Fatalf("PutBack: %v", err)
	}
	return done
}

// dump is the text of the rows of each table, sorted.
func tableRows(t *testing.T, conn *sql.DB, tables ...string) map[string]string {
	t.Helper()
	out := map[string]string{}
	for _, name := range tables {
		var rows string
		if err := conn.QueryRow(`SELECT coalesce(string_agg(x::text, E'\n' ORDER BY x::text), '') FROM ` + name + ` x`).Scan(&rows); err != nil {
			t.Fatal(err)
		}
		out[name] = rows
	}
	return out
}

var recordTables = []string{"ledger_blocks", "receipts", "users", "cases", "case_files", "items"}

var allTables = append([]string{"files", "erased_files", "audit_queue", "revocation_lists"}, recordTables...)

// neverLost is the database that lost nothing, with the receipts.
func neverLost(t *testing.T) *site {
	t.Helper()
	s := newSite(t)
	s.keepReceipts(t)
	return s
}

func wantSame(t *testing.T, got, want map[string]string) {
	t.Helper()
	for name, rows := range want {
		if got[name] != rows {
			t.Errorf("table %s is not as before:\n%s\nwant:\n%s", name, got[name], rows)
		}
	}
}

func queued(t *testing.T, conn *sql.DB) (no int64, events []auditlog.Event) {
	t.Helper()
	rows, err := conn.Query(`SELECT no, event FROM audit_queue ORDER BY no`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var raw []byte
		if err := rows.Scan(&no, &raw); err != nil {
			t.Fatal(err)
		}
		e, err := auditlog.Parse(raw)
		if err != nil {
			t.Fatal(err)
		}
		events = append(events, e)
	}
	return no, events
}

func TestPutBack_TheDatabaseIsAsIfNothingWasLost_NFR_AVL_01(t *testing.T) {
	t.Parallel()
	s := neverLost(t)
	r := s.restoreTo(t, backupAt)
	all := int64(len(s.c.Blocks))
	done := r.mustPutBack(t, s.copyOut(t))
	if done.From != backupAt+1 || done.To != all {
		t.Errorf("put back blocks %d to %d, want %d to %d", done.From, done.To, backupAt+1, all)
	}
	wantSame(t, tableRows(t, r.db, recordTables...), tableRows(t, s.main, recordTables...))
	if len(done.MissingFiles) != 0 {
		t.Errorf("files named as missing: %q", done.MissingFiles)
	}
	// Each file that a record now names has its row again, with the size of the stored file.
	var size int64
	sha, _ := hex.DecodeString(audittest.RepSHA1)
	if err := r.db.QueryRow(`SELECT size FROM files WHERE sha256 = $1`, sha).Scan(&size); err != nil || size != int64(len(released[audittest.RepSHA1])) {
		t.Errorf("the row of a report file: size %d, %v", size, err)
	}
	_, events := queued(t, r.db)
	if len(events) != 1 || events[0].Action != "ledger.putback" || events[0].Result != "ok" ||
		!strings.Contains(events[0].Target, "17") {
		t.Errorf("audit log %+v: want one entry that says which blocks were put back", events)
	}

	// Run again: nothing changes.
	before := tableRows(t, r.db, allTables...)
	again := r.mustPutBack(t, s.copyOut(t))
	if again.From != 0 || again.To != 0 {
		t.Errorf("a second run put back %d to %d", again.From, again.To)
	}
	wantSame(t, tableRows(t, r.db, allTables...), before)

	// The Auditor finds the restored database equal to its copy.
	res, err := s.aud.Check(context.Background(), dbtestRO(t, r))
	if err != nil || len(res.Differences) != 0 {
		t.Fatalf("Check after putting back = %+v, %v", res.Differences, err)
	}
}

func TestPutBack_AFileNamedByARecordAndNotStoredIsNamed_NFR_AVL_01(t *testing.T) {
	t.Parallel()
	s := neverLost(t)
	r := s.restoreTo(t, backupAt)
	if err := os.Remove(filepath.Join(r.files, audittest.RepSHA1)); err != nil {
		t.Fatal(err)
	}
	done := r.mustPutBack(t, s.copyOut(t))
	if len(done.MissingFiles) != 1 || !strings.Contains(done.MissingFiles[0], audittest.RepSHA1) {
		t.Fatalf("files named as missing: %q, want the one of the report", done.MissingFiles)
	}
	wantSame(t, tableRows(t, r.db, recordTables...), tableRows(t, s.main, recordTables...))
}

// The row of a file that only the second store still holds takes its size from there, so that filerestore can put
// the file back.
func TestPutBack_TheSizeOfALostFileComesFromTheSecondStore_NFR_AVL_02(t *testing.T) {
	t.Parallel()
	s := neverLost(t)
	r := s.restoreTo(t, backupAt)
	r.second = t.TempDir()
	if err := os.Rename(filepath.Join(r.files, audittest.RepSHA1), filepath.Join(r.second, audittest.RepSHA1)); err != nil {
		t.Fatal(err)
	}
	done := r.mustPutBack(t, s.copyOut(t))
	if len(done.MissingFiles) != 1 || !strings.Contains(done.MissingFiles[0], audittest.RepSHA1) {
		t.Fatalf("files named as missing: %q, want the one of the report", done.MissingFiles)
	}
	var size int64
	sha, _ := hex.DecodeString(audittest.RepSHA1)
	if err := r.db.QueryRow(`SELECT size FROM files WHERE sha256 = $1`, sha).Scan(&size); err != nil || size != int64(len(released[audittest.RepSHA1])) {
		t.Errorf("the row of the lost file: size %d, %v", size, err)
	}
}

// Every refusal leaves the database as it was.
func TestPutBack_RefusesAndChangesNothing_NFR_AVL_01(t *testing.T) {
	t.Parallel()
	s := neverLost(t)
	file := s.copyOut(t)
	lines := bytes.SplitAfter(bytes.TrimRight(file, "\n"), []byte("\n"))
	lines[len(lines)-1] = append(lines[len(lines)-1], '\n')
	const changed = backupAt + 3 // the number of a block that the backup lacks
	edit := func(i int, f func(line map[string]any)) []byte {
		t.Helper()
		var v map[string]any
		if err := json.Unmarshal(lines[i], &v); err != nil {
			t.Fatal(err)
		}
		f(v)
		raw, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		out := slices.Clone(lines)
		out[i] = append(raw, '\n')
		return bytes.Join(out, nil)
	}
	without := func(i int) []byte { return bytes.Join(slices.Delete(slices.Clone(lines), i, i+1), nil) }
	swapped := slices.Clone(lines)
	swapped[changed-1], swapped[changed] = swapped[changed], swapped[changed-1]
	// Another Auditor server holds the same blocks and signs with its own key.
	other := newUnloadedSite(t)
	other.env = envWith(t, other.env.url, other.env.admin, other.env.svc, s.pki)
	other.aud = other.a
	other.c = s.c
	other.clk.t = s.clk.Now()
	other.deliverFirst(t, len(s.c.Blocks))

	b := s.c.Blocks[changed-1]
	n := func(n int) string { return "block " + itoa(n) }
	for name, tc := range map[string]struct {
		file []byte
		want string
	}{
		"a changed block": {edit(changed-1, func(v map[string]any) {
			other := bytes.Replace(b.Envelope, []byte(`"saved_at":"2026`), []byte(`"saved_at":"2025`), 1)
			v["block"] = other
		}), n(changed)},
		"a block left out":        {without(changed - 1), n(changed)},
		"the last block left out": {without(len(s.c.Blocks) - 1), "left out"},
		"another order":           {bytes.Join(swapped, nil), n(changed)},
		"a wrong receipt": {edit(changed-1, func(v map[string]any) {
			var x map[string]any
			raw, _ := json.Marshal(v["receipt"])
			json.Unmarshal(raw, &x)
			x["Late"] = true
			v["receipt"] = x
		}), "receipt of " + n(changed)},
		"another Auditor": {other.copyOut(t), "not signed"},
		"a changed statement": {edit(len(lines)-1, func(v map[string]any) {
			v["statement"] = strings.Replace(v["statement"].(string), `"audit_no":0`, `"audit_no":9`, 1)
		}), "not signed"},
		"a file cut short":    {bytes.Join(lines[:len(lines)-1], nil), "statement"},
		"lines after the end": {append(slices.Clone(file), lines[0]...), "after"},
	} {
		t.Run(name, func(t *testing.T) {
			r := s.restoreTo(t, backupAt)
			before := tableRows(t, r.db, allTables...)
			_, err := r.putBack(tc.file)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("PutBack = %v, want a refusal that says %q", err, tc.want)
			}
			wantSame(t, tableRows(t, r.db, allTables...), before)
		})
	}
}

// A database that went on after the restore, or that holds more than the Auditor, is an incident for people.
func TestPutBack_RefusesADatabaseThatIsNotTheBeginningOfTheCopy_NFR_AVL_01(t *testing.T) {
	t.Parallel()
	s := neverLost(t)
	file := s.copyOut(t)
	t.Run("it went on after the restore", func(t *testing.T) {
		r := s.restoreTo(t, backupAt)
		c := *s.c
		c.Blocks = slices.Clone(s.c.Blocks[:backupAt])
		c.At = s.clk.Now()
		insertMainBlock(t, r.db, c.Push(c.Session(audittest.IO, caseA, "comment.added", map[string]any{"text": "after the restore"})))
		before := tableRows(t, r.db, allTables...)
		_, err := r.putBack(file)
		if !errors.Is(err, workflow.ErrPutBack) || !strings.Contains(err.Error(), "block 17") {
			t.Fatalf("PutBack = %v, want a refusal that names block 17", err)
		}
		wantSame(t, tableRows(t, r.db, allTables...), before)
	})
	t.Run("it holds a block that the Auditor does not have", func(t *testing.T) {
		r := s.restoreTo(t, len(s.c.Blocks))
		c := *s.c
		c.Blocks = slices.Clone(s.c.Blocks)
		c.At = s.clk.Now()
		insertMainBlock(t, r.db, c.Push(c.Session(audittest.IO, caseA, "comment.added", map[string]any{"text": "only here"})))
		before := tableRows(t, r.db, allTables...)
		_, err := r.putBack(file)
		if !errors.Is(err, workflow.ErrPutBack) || !strings.Contains(err.Error(), "block "+itoa(len(s.c.Blocks)+1)) {
			t.Fatalf("PutBack = %v, want a refusal that names the block", err)
		}
		wantSame(t, tableRows(t, r.db, allTables...), before)
	})
}

func TestPutBack_StoppedInTheMiddleChangesNothing_NFR_AVL_01(t *testing.T) {
	t.Parallel()
	s := neverLost(t)
	r := s.restoreTo(t, backupAt)
	for _, q := range []string{
		`CREATE FUNCTION public.stop_here() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'stopped here'; END $$`,
		`CREATE TRIGGER stop_here BEFORE INSERT ON ledger_blocks FOR EACH ROW WHEN (NEW.n > 20) EXECUTE FUNCTION public.stop_here()`,
	} {
		if _, err := r.db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	before := tableRows(t, r.db, allTables...)
	if _, err := r.putBack(s.copyOut(t)); err == nil || !strings.Contains(err.Error(), "stopped here") {
		t.Fatalf("PutBack = %v", err)
	}
	wantSame(t, tableRows(t, r.db, allTables...), before)
}

// The Auditor gives out nothing when its own copy does not pass (FR-AUD-11).
func TestCopyOut_RefusesACopyThatFailsItsOwnCheck_FR_AUD_11(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.changeOwnCopy(t)
	var file bytes.Buffer
	if _, err := s.aud.CopyOut(context.Background(), &file); err == nil || file.Len() != 0 {
		t.Fatalf("CopyOut of a changed copy = %v with %d bytes, want a refusal and nothing written", err, file.Len())
	}
}

// Numbers that the Auditor holds are not used again, and officers who set a password or an authenticator after
// the backup are named.
func TestPutBack_NoNumberIsUsedAgain_NFR_AVL_01(t *testing.T) {
	t.Parallel()
	s := neverLost(t)
	l := linkTo(t, s.aud)
	setup := wire(30, "u-an", "ok")
	setup["event"].(map[string]any)["action"] = "account.setup"
	early := wire(2, "u-io", "ok")
	early["event"].(map[string]any)["action"] = "account.setup"
	l.stored(t, wire(1, "u-io", "ok"), early)
	var events []map[string]any
	for no := 3; no <= 40; no++ {
		if no == 30 {
			events = append(events, setup)
			continue
		}
		events = append(events, wire(no, "u-an", "ok"))
	}
	l.stored(t, events...)

	r := s.restoreTo(t, backupAt)
	for range 3 { // the backup was made when the log stood at 3
		if err := auditlog.Queue(context.Background(), r.app, auditlog.Event{Time: audittest.Time, Action: "signout", Result: "ok"}); err != nil {
			t.Fatal(err)
		}
	}
	done := r.mustPutBack(t, s.copyOut(t))
	if no, _ := queued(t, r.db); no != 41 {
		t.Errorf("the entry of putting back has number %d, want 41, the next that the Auditor does not hold", no)
	}
	var count int
	if err := r.db.QueryRow(`SELECT count(*) FROM audit_queue`).Scan(&count); err != nil || count != 4 {
		t.Errorf("%d entries wait, %v: want the three of before and one", count, err)
	}
	if len(done.Accounts) != 1 || !strings.Contains(done.Accounts[0], "u-an") {
		t.Errorf("accounts named %q, want u-an only", done.Accounts)
	}

	var highest int64
	for _, b := range s.c.Blocks {
		e, err := ledger.ParseEnvelope(b.Envelope)
		if err != nil {
			t.Fatal(err)
		}
		highest = max(highest, e.Session)
	}
	_, sess, err := auth.Sessions{DB: r.app}.Create(context.Background(), audittest.IO.ID, "10.0.0.5", s.clk.Now())
	if err != nil || sess.SignInNo <= highest {
		t.Errorf("the next sign-in has number %d (%v), want one above %d", sess.SignInNo, err, highest)
	}
}

// A sealed lock code of a registration that the backup lacks is lost: the item is named.
func TestPutBack_NamesTheItemsWhoseLockCodeIsLost_NFR_AVL_01(t *testing.T) {
	t.Parallel()
	s := newUnloadedSite(t)
	ordinary(s.c)
	const ref = "77/2026"
	d := audittest.RegData()
	d["items"].([]any)[0].(map[string]any)["lock_held"] = true
	s.c.Push(s.c.DSC(audittest.IO, ref, "case.registered", d))
	s.loadMain(t)
	s.deliverFirst(t, len(s.c.Blocks))
	s.keepReceipts(t)
	r := s.restoreTo(t, backupAt)
	done := r.mustPutBack(t, s.copyOut(t))
	if len(done.LockCodes) != 1 || !strings.Contains(done.LockCodes[0], ref) || !strings.Contains(done.LockCodes[0], "M-1") {
		t.Errorf("lock codes named %q, want item M-1 of case %s", done.LockCodes, ref)
	}
}

// Files that an erasure removed are recorded as removed again, so that the nightly copy does not report them lost.
func TestPutBack_AnErasureIsNoLoss_FR_RET_02(t *testing.T) {
	t.Parallel()
	s := newUnloadedSite(t)
	s.c.Case(caseA, audittest.Released)
	s.c.Push(s.c.DSC(audittest.LM, caseA, "item.kept", keptBoth()))
	before := len(s.c.Blocks)
	s.c.Push(s.c.DSC(audittest.LM, caseA, "erasure.ordered", erasureData(), audittest.TL))
	s.loadMainWith(t, shaOrder)
	s.deliverFirst(t, len(s.c.Blocks))
	s.keepReceipts(t)
	r := s.restoreTo(t, before)
	if err := os.WriteFile(filepath.Join(r.files, shaOrder), []byte(textOrder), 0o444); err != nil {
		t.Fatal(err)
	}
	for sha := range released { // the erasure removed them
		if err := os.Remove(filepath.Join(r.files, sha)); err != nil {
			t.Fatal(err)
		}
	}
	done := r.mustPutBack(t, s.copyOut(t))
	if len(done.MissingFiles) != 0 {
		t.Errorf("erased files named as missing: %q", done.MissingFiles)
	}
	var erased int
	if err := r.db.QueryRow(`SELECT count(*) FROM erased_files`).Scan(&erased); err != nil || erased != len(released) {
		t.Errorf("%d files recorded as erased, %v, want %d", erased, err, len(released))
	}
}

// loadMainWith is loadMain with one more stored file.
func (s *site) loadMainWith(t *testing.T, name string) {
	t.Helper()
	sha, err := hex.DecodeString(name)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.main.Exec(`INSERT INTO files (sha256, alg, size, media_type, path, stored_at)
		VALUES ($1, 'SHA-256', 1, 'application/pdf', $2, $3)`, sha, name, audittest.Time); err != nil {
		t.Fatal(err)
	}
	s.loadMain(t)
}

func itoa(n int) string { return strconv.Itoa(n) }

func dbtestRO(t *testing.T, r *restoredSite) *sql.DB {
	t.Helper()
	return dbtest.As(t, r.url, "cms_auditor_ro")
}

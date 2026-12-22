package auditor_test

// The nightly file check (FR-AUD-07, SDS §5.4): the Auditor reads the evidence storage itself and takes the list
// of files from its own blocks, never from the main server.
//
// THE INTERFACE THESE TESTS ASSUME
//
//	type FileResult struct { SHA256 string; Result string; Cases []string } // Result: ok, changed, missing, unreadable
//	type FileCheck struct { Files []FileResult }                            // the files read by this run
//	func (a *Auditor) CheckFiles(ctx, dir string) (FileCheck, error)        // one night's run
//	Auditor.FilesDir: set before Watch; Watch then runs the check every night
//	AlertFile = "file": Alert.Differences hold {Table: "files", Key: fingerprint, Case, What: changed, missing or
//	    unreadable}, one for each case that names the file, and one without a case for a file that no block names
//	a table file_checks in the Auditor's database (SDS §2.5), add-only
//
// The run reads every file that a block names, device images apart (SDS §5.4), and every file in the folder whose
// name is a fingerprint. It reads the files checked longest ago first, enough each night that none goes 30 days
// without being read.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
)

// Vectors: `printf %s '<text>' | sha256sum` for the two texts of case B and the device image, and
// `head -c 268435456 /dev/zero | sha256sum` for the large file. PhotoABC, PhotoABCDBC and FileSHA (FIPS 180-2) are
// in audittest.
const (
	textABCDBC     = "abcdbcdecdefdefgefghfghighijhijkijkljklmklmnlmnomnopnopq"
	textLetterB    = "case B request letter"
	shaLetterB     = "b9d293cb2d2693b10324fabd59cce9acb8573682f2730c7ffe2b0643ba8108bc"
	textListB      = "case B seizure list"
	shaListB       = "284daba940cb27f500bc6ab5cb16cefb02a05c9e495445825ec2d745f4934e5d"
	shaLargeZeros  = "a6d72ac7690f53be6ae46ba88506bd97302a093f7108472bd9efc3cefda06484"
	shaDeviceImage = "cd8a55b62459ce2e23f896a6dd7667864f1d2fe870c410930b548ccd85d47fb5"
	largeSize      = 256 << 20
	day            = 24 * time.Hour
)

type fileSite struct {
	env
	clk *fakeClock
	aud *auditor.Auditor
	c   *audittest.Chain
	dir string
}

func newFileSite(t *testing.T) *fileSite {
	t.Helper()
	e := newEnv(t)
	clk := &fakeClock{t: audittest.Time}
	return &fileSite{env: e, clk: clk, aud: auditor.New(e.svc, e.key, clk.Now, e.pki.Pool), c: e.chain(t), dir: t.TempDir()}
}

func (s *fileSite) put(t *testing.T, name, content string) {
	t.Helper()
	p := filepath.Join(s.dir, name)
	if err := os.RemoveAll(p); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o444); err != nil {
		t.Fatal(err)
	}
}

// sparse makes a file of zeros that takes no room on the disk.
func (s *fileSite) sparse(t *testing.T, name string, size int64) {
	t.Helper()
	p := filepath.Join(s.dir, name)
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := f.Truncate(size); err != nil {
		t.Fatal(err)
	}
}

// caseAOnly registers case A (three files) and stores them.
func (s *fileSite) caseAOnly(t *testing.T) {
	t.Helper()
	s.c.Push(s.c.DSC(audittest.IO, caseA, "case.registered", audittest.RegData()))
	s.load(t, s.c)
	s.put(t, audittest.PhotoABC, "abc")
	s.put(t, audittest.PhotoABCDBC, textABCDBC)
	s.put(t, audittest.FileSHA, strings.Repeat("a", 1000000))
}

// withDocuments is a registration that names these fingerprints as its documents.
func withDocuments(shas ...string) map[string]any {
	d := audittest.RegData()
	docs := d["documents"].([]any)
	evidence := docs[len(docs)-1] // the file of item M-2
	var out []any
	for i, sha := range shas {
		out = append(out, map[string]any{"kind": "other", "name": fmt.Sprintf("f%02d.pdf", i), "sha256": sha, "alg": "SHA-256"})
	}
	d["documents"] = append(out, evidence)
	return d
}

func (s *fileSite) run(t *testing.T) map[string]auditor.FileResult {
	t.Helper()
	res, err := s.aud.CheckFiles(context.Background(), s.dir)
	if err != nil {
		t.Fatalf("CheckFiles: %v", err)
	}
	out := map[string]auditor.FileResult{}
	for _, f := range res.Files {
		if _, twice := out[f.SHA256]; twice {
			t.Errorf("%s read twice in one run", f.SHA256)
		}
		out[f.SHA256] = f
	}
	return out
}

// fileAlerts lists "fingerprint case what" for every difference of every file alert.
func (s *fileSite) fileAlerts(t *testing.T) []string {
	t.Helper()
	alerts, err := s.aud.Alerts(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, a := range ofKind(alerts, auditor.AlertFile) {
		for _, d := range a.Differences {
			if d.Table != "files" {
				t.Errorf("difference in table %q, want files", d.Table)
			}
			out = append(out, d.Key+" "+d.Case+" "+d.What)
		}
	}
	slices.Sort(out)
	return out
}

func (s *fileSite) wantAlerts(t *testing.T, want ...string) {
	t.Helper()
	slices.Sort(want)
	if got := s.fileAlerts(t); !slices.Equal(got, want) {
		t.Errorf("file alerts:\n%q\nwant\n%q", got, want)
	}
}

func TestCheckFiles_ReadsEveryFileThatTheBlocksName_FR_AUD_07(t *testing.T) {
	t.Parallel()
	s := newFileSite(t)
	s.caseAOnly(t)
	s.clk.advance(31 * day)
	got := s.run(t)
	for _, sha := range []string{audittest.PhotoABC, audittest.PhotoABCDBC, audittest.FileSHA} {
		if f := got[sha]; f.Result != "ok" || !slices.Equal(f.Cases, []string{caseA}) {
			t.Errorf("%s: %+v, want ok in case %s", sha, f, caseA)
		}
	}
	if len(got) != 3 {
		t.Errorf("%d files read, want 3", len(got))
	}
	s.wantAlerts(t)
}

func TestCheckFiles_AChangedMissingOrUnreadableFileRaisesAnAlertWithFileAndCase_FR_AUD_07(t *testing.T) {
	t.Parallel()
	for what, damage := range map[string]func(t *testing.T, path string){
		"changed": func(t *testing.T, path string) {
			if err := os.WriteFile(path+".new", []byte("abd"), 0o444); err != nil {
				t.Fatal(err)
			}
			if err := os.Rename(path+".new", path); err != nil {
				t.Fatal(err)
			}
		},
		"missing": func(t *testing.T, path string) {
			if err := os.Remove(path); err != nil {
				t.Fatal(err)
			}
		},
		// The tests may run as root, which reads a file of any mode: a folder in its place cannot be read.
		"unreadable": func(t *testing.T, path string) {
			if err := os.Remove(path); err != nil {
				t.Fatal(err)
			}
			if err := os.Mkdir(path, 0o700); err != nil {
				t.Fatal(err)
			}
		},
	} {
		t.Run(what, func(t *testing.T) {
			t.Parallel()
			s := newFileSite(t)
			s.caseAOnly(t)
			damage(t, filepath.Join(s.dir, audittest.PhotoABC))
			s.clk.advance(31 * day)
			got := s.run(t)
			if f := got[audittest.PhotoABC]; f.Result != what {
				t.Errorf("result %+v, want %s", f, what)
			}
			// The others are still read: one bad file does not stop the run.
			if got[audittest.PhotoABCDBC].Result != "ok" || got[audittest.FileSHA].Result != "ok" {
				t.Errorf("the other files: %+v", got)
			}
			s.wantAlerts(t, audittest.PhotoABC+" "+caseA+" "+what)
		})
	}
}

func TestCheckFiles_AFileOfTwoCasesIsNamedInBoth_FR_AUD_07(t *testing.T) {
	t.Parallel()
	s := newFileSite(t)
	s.c.Push(s.c.DSC(audittest.IO, caseB, "case.registered", withDocuments(shaLetterB, shaListB)))
	s.caseAOnly(t)
	s.put(t, shaLetterB, textLetterB)
	s.put(t, shaListB, "another text")
	s.put(t, audittest.FileSHA, "short")
	s.clk.advance(31 * day)
	got := s.run(t)
	cases := got[audittest.FileSHA].Cases
	slices.Sort(cases)
	if !slices.Equal(cases, []string{caseA, caseB}) { // "318/2026" sorts before "9/2026"
		t.Errorf("cases of the shared file: %v", cases)
	}
	s.wantAlerts(t, audittest.FileSHA+" "+caseA+" changed", audittest.FileSHA+" "+caseB+" changed",
		shaListB+" "+caseB+" changed")
}

// A file in the store that no block names yet (a draft's upload) is read too. What the storage writes while it
// takes a file in is not a stored file.
func TestCheckFiles_AStoredFileThatNoBlockNamesIsReadToo_FR_AUD_07(t *testing.T) {
	t.Parallel()
	s := newFileSite(t)
	s.caseAOnly(t)
	s.put(t, shaLetterB, "not the letter")
	s.put(t, ".put-123456", "half a file")
	s.clk.advance(31 * day)
	got := s.run(t)
	if f := got[shaLetterB]; f.Result != "changed" || len(f.Cases) != 0 {
		t.Errorf("the file without a case: %+v", f)
	}
	if len(got) != 4 {
		t.Errorf("%d files read, want 4: %+v", len(got), got)
	}
	s.wantAlerts(t, shaLetterB+"  changed")
}

// A device image stays on the laboratory's own storage: only its fingerprint is in the ledger (SDS §5.4).
func TestCheckFiles_ADeviceImageIsNotLookedForInTheStore_FR_AUD_07(t *testing.T) {
	t.Parallel()
	s := newFileSite(t)
	s.c.Case(caseA, audittest.Assigned)
	s.c.Push(s.c.DSC(audittest.AN, caseA, "items.received", map[string]any{"items": []any{"M-1"},
		"handed_over_by": map[string]any{"name": "SI Ravi Kumar"},
		"receipts":       []any{map[string]any{"mark": "M-1", "seal": map[string]any{"intact": true, "seen": "S-1001", "registered": "S-1001"}}}}))
	image := map[string]any{"alg": "SHA-256", "sha256": shaDeviceImage}
	s.c.Push(s.c.DSC(audittest.AN, caseA, "item.imaged", map[string]any{"items": []any{"M-1"}, "imaged": image, "verified": image}))
	s.load(t, s.c)
	s.put(t, audittest.PhotoABC, "abc")
	s.put(t, audittest.PhotoABCDBC, textABCDBC)
	s.put(t, audittest.FileSHA, strings.Repeat("a", 1000000))
	s.clk.advance(31 * day)
	if got := s.run(t); len(got) != 3 {
		t.Errorf("%d files read, want 3: %+v", len(got), got)
	}
	s.wantAlerts(t)
}

func TestCheckFiles_OneAlertForOneFaultAndANewOneAfterARepair_FR_AUD_07(t *testing.T) {
	t.Parallel()
	s := newFileSite(t)
	s.caseAOnly(t)
	next := func() {
		t.Helper()
		s.clk.advance(31 * day)
		s.run(t)
	}
	line := audittest.PhotoABC + " " + caseA + " changed"
	s.put(t, audittest.PhotoABC, "abd")
	next()
	next()
	s.wantAlerts(t, line)
	s.put(t, audittest.PhotoABC, "abc")
	next()
	s.wantAlerts(t, line)
	s.put(t, audittest.PhotoABC, "abd")
	next()
	s.wantAlerts(t, line, line)
}

// Run night after night, restarted every time: no file goes 30 days unread, also when files are added and when
// the server is off for some nights. After a run no file was read more than 29 days before, so that the next
// night is in time.
func TestCheckFiles_EveryFileIsReadWithin30Days_FR_AUD_07(t *testing.T) {
	t.Parallel()
	for name, off := range map[string]func(night int) bool{
		"every night":             func(int) bool { return false },
		"off for ten nights":      func(n int) bool { return n >= 25 && n < 35 },
		"off for forty nights":    func(n int) bool { return n >= 12 && n < 52 },
		"off every second night":  func(n int) bool { return n%2 == 0 },
		"off on six of each week": func(n int) bool { return n%7 != 0 },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := newFileSite(t)
			lastRead := map[string]time.Time{}
			add := func(ref string, from, to int) {
				t.Helper()
				var shas []string
				for i := from; i < to; i++ {
					text := fmt.Sprintf("evidence %d", i)
					sum := sha256.Sum256([]byte(text))
					sha := hex.EncodeToString(sum[:])
					s.put(t, sha, text)
					shas, lastRead[sha] = append(shas, sha), s.clk.Now()
				}
				b := s.c.Push(s.c.DSC(audittest.IO, ref, "case.registered", withDocuments(shas...)))
				if _, err := s.aud.Receive(context.Background(), b.Envelope, s.clk.Now()); err != nil {
					t.Fatal(err)
				}
			}
			s.load(t, s.c)
			add(caseA, 0, 60)
			s.put(t, audittest.PhotoABC, "abc")
			s.put(t, audittest.PhotoABCDBC, textABCDBC)
			s.put(t, audittest.FileSHA, strings.Repeat("a", 1000000))
			for _, sha := range []string{audittest.PhotoABC, audittest.PhotoABCDBC, audittest.FileSHA} {
				lastRead[sha] = s.clk.Now()
			}
			for night := 1; night <= 90; night++ {
				s.clk.advance(day)
				if night == 10 {
					add(caseB, 60, 80)
				}
				if off(night) {
					continue
				}
				s.aud = auditor.New(s.svc, s.key, s.clk.Now, s.pki.Pool) // the program was started again
				got := s.run(t)
				for sha, f := range got {
					if f.Result != "ok" {
						t.Fatalf("night %d: %+v", night, f)
					}
					lastRead[sha] = s.clk.Now()
				}
				for sha, at := range lastRead {
					if age := s.clk.Now().Sub(at); age > 29*day {
						t.Fatalf("night %d: %s was not read for %d days", night, sha, age/day)
					}
				}
				// The work is spread: an ordinary night does not read the whole store.
				if name == "every night" && night > 30 && len(got) >= len(lastRead) {
					t.Fatalf("night %d read all %d files", night, len(got))
				}
			}
			s.wantAlerts(t)
		})
	}
}

// Not parallel: it measures the memory that a run takes.
func TestCheckFiles_ReadsALargeFileInPieces_FR_AUD_07(t *testing.T) {
	s := newFileSite(t)
	s.sparse(t, shaLargeZeros, largeSize)
	s.clk.advance(31 * day)
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	got := s.run(t)
	runtime.ReadMemStats(&after)
	if got[shaLargeZeros].Result != "ok" {
		t.Fatalf("the large file: %+v", got)
	}
	if used := after.TotalAlloc - before.TotalAlloc; used > 64<<20 {
		t.Errorf("%d MiB allocated to read a file of %d MiB", used>>20, largeSize>>20)
	}
}

// While a large file is read the blocks still arrive. A run that is cut raises no alert for the file it had not
// finished, and does not count it as read.
func TestCheckFiles_DoesNotHoldTheBlockFeedAndACutRunIsNotCounted_FR_AUD_07(t *testing.T) {
	s := newFileSite(t)
	s.load(t, s.c)
	s.sparse(t, shaLargeZeros, 8<<30) // long to read
	s.clk.advance(31 * day)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() {
		_, err := s.aud.CheckFiles(ctx, s.dir)
		done <- err
	}()
	time.Sleep(200 * time.Millisecond) // the run is at the file
	b := s.c.Add("")
	received := make(chan error, 1)
	go func() {
		_, err := s.aud.Receive(context.Background(), b.Envelope, s.clk.Now())
		received <- err
	}()
	select {
	case err := <-received:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("a block is not taken while the files are read")
	}
	select {
	case err := <-done:
		t.Fatalf("the run ended at once (%v): the large file was not being read", err)
	default:
	}
	cancel()
	select {
	case err := <-done:
		if err == nil {
			t.Error("a cut run reported no error")
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the run does not stop when its context ends")
	}
	s.wantAlerts(t)
	s.sparse(t, shaLargeZeros, largeSize) // small enough to finish
	if got := s.run(t); got[shaLargeZeros].Result != "ok" {
		t.Errorf("the next run did not read the file that was cut off: %+v", got)
	}
}

// A store that is not there (not mounted) is one alert, not silence, and nothing counts as read.
func TestCheckFiles_AStoreThatCannotBeReadIsAlerted_FR_AUD_07(t *testing.T) {
	t.Parallel()
	s := newFileSite(t)
	s.caseAOnly(t)
	s.clk.advance(31 * day)
	gone := filepath.Join(t.TempDir(), "not-mounted")
	for range 2 {
		if _, err := s.aud.CheckFiles(context.Background(), gone); err == nil {
			t.Fatal("no error for a store that is not there")
		}
	}
	alerts, err := s.aud.Alerts(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if got := ofKind(alerts, auditor.AlertFile); len(got) != 1 || got[0].Reason == "" {
		t.Fatalf("alerts %+v, want one with its reason", alerts)
	}
	if got := s.run(t); len(got) != 3 {
		t.Errorf("%d files read once the store is back, want 3", len(got))
	}
}

func TestFileChecks_AreAddOnly_FR_AUD_07(t *testing.T) {
	t.Parallel()
	s := newFileSite(t)
	s.caseAOnly(t)
	s.clk.advance(31 * day)
	s.run(t)
	if n := count(t, s.admin, "file_checks"); n < 3 {
		t.Fatalf("%d rows in file_checks, want one for each file read", n)
	}
	for _, q := range []string{`UPDATE file_checks SET result = 'ok'`, `DELETE FROM file_checks`, `TRUNCATE file_checks`} {
		if _, err := s.admin.Exec(q); err == nil {
			t.Errorf("%s was allowed", q)
		}
	}
}

// Watch runs the check by itself, and again on later nights.
func TestWatch_ChecksTheStoredFilesEveryNight_FR_AUD_07(t *testing.T) {
	t.Parallel()
	s := newUnloadedSite(t)
	s.c.Case(caseA, audittest.Registered)
	s.loadMain(t)
	s.deliverFirst(t, len(s.c.Blocks))
	fs := &fileSite{env: s.env, clk: s.clk, aud: s.aud, dir: t.TempDir()}
	fs.put(t, audittest.PhotoABC, "abd") // changed
	fs.put(t, audittest.PhotoABCDBC, textABCDBC)
	fs.put(t, audittest.FileSHA, strings.Repeat("a", 1000000))
	s.clk.advance(31 * day)
	s.aud.FilesDir = fs.dir
	until := watch(t, s, s.ro)
	// The clock moves three hours at each tick, so that the hour chosen for the night run comes.
	alerted := func(n int) func() bool {
		return func() bool {
			if len(fs.fileAlerts(t)) >= n {
				return true
			}
			s.clk.advance(3 * time.Hour)
			return false
		}
	}
	until("the alert for the changed file", alerted(1))
	fs.put(t, audittest.PhotoABCDBC, "changed later")
	until("the alert of a later night", alerted(2))
}

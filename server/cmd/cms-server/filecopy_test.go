package main_test

// The nightly copy of the evidence files to the second write-once store (NFR-AVL-02).
//
// THE INTERFACE THESE TESTS ASSUME
//
//	cms-server filecopy -config <file>
//	    <file> is JSON, owner only: {"database": URL of cms_backup, "storage": folder, "second_storage": folder}.
//	    Copies each file of the table files that the second store does not have, under the same name (the
//	    fingerprint), reads the copy back and compares it, and leaves it read-only. A systemd timer on Server 1
//	    runs it every night. Exit code 0 only when every file of the table is in both stores (by name and size);
//	    else 1, with the full fingerprint of each file at fault on its output. One bad file does not stop the others.
//	    Nothing in either store is ever replaced or removed. A folder that is not there is not made.
//	cms-server filerestore -config <file> -sha256 <fingerprint>
//	    Puts one file that is missing from storage back from second_storage, after checking it against the
//	    fingerprint. It never replaces a file. It is run by hand; the nightly copy never repairs by itself.
//
// That the copy happens every night, and that a main server in wrong hands cannot hide that it did not, is the
// Auditor's check of the second store (internal/auditor/secondstore_test.go).

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db/dbtest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/storage"
)

var fingerprintName = regexp.MustCompile(`^[0-9a-f]{64}$`)

type copySite struct {
	*site
	second, config string
	store          *storage.Store
}

func newCopySite(t *testing.T) *copySite {
	t.Helper()
	s := newSite(t)
	c := &copySite{site: s, second: t.TempDir(), config: filepath.Join(t.TempDir(), "filecopy.json"),
		store: &storage.Store{Dir: s.storage, DB: s.app}}
	c.configure(t, c.second)
	return c
}

func (c *copySite) configure(t *testing.T, second string) {
	t.Helper()
	writeJSON(t, c.config, map[string]any{"database": appURL(t, c.dbURL, "cms_backup"), "storage": c.storage, "second_storage": second})
}

// put takes a file in as an upload does.
func (c *copySite) put(t *testing.T, content []byte) string {
	t.Helper()
	return c.putFrom(t, bytes.NewReader(content))
}

type zeros struct{}

func (zeros) Read(p []byte) (int, error) { clear(p); return len(p), nil }

// putLarge stores n zero bytes without holding them in memory.
func (c *copySite) putLarge(t *testing.T, n int64) string {
	t.Helper()
	return c.putFrom(t, io.LimitReader(zeros{}, n))
}

func (c *copySite) putFrom(t *testing.T, r io.Reader) string {
	t.Helper()
	f, err := c.store.Put(context.Background(), r, "application/octet-stream", 1<<30, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	return f.Path
}

func (c *copySite) copy(t *testing.T) (int, string) {
	t.Helper()
	code, out := runEnv(t, nil, "", "filecopy", "-config", c.config)
	if strings.Contains(out, "usage:") {
		t.Fatalf("filecopy is not a command of cms-server:\n%s", out)
	}
	return code, out
}

func (c *copySite) copied(t *testing.T) {
	t.Helper()
	if code, out := c.copy(t); code != 0 {
		t.Fatalf("filecopy: exit code %d:\n%s", code, out)
	}
}

// fails expects a run that says which files are at fault.
func (c *copySite) fails(t *testing.T, shas ...string) string {
	t.Helper()
	code, out := c.copy(t)
	if code == 0 {
		t.Errorf("filecopy reported success:\n%s", out)
	}
	for _, sha := range shas {
		if !strings.Contains(out, sha) {
			t.Errorf("the output does not name %s:\n%s", sha, out)
		}
	}
	return out
}

func hashOf(t testing.TB, path string) string {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		t.Fatal(err)
	}
	return hex.EncodeToString(h.Sum(nil))
}

// wantCopy is a complete, read-only copy.
func (c *copySite) wantCopy(t *testing.T, sha string) {
	t.Helper()
	p := filepath.Join(c.second, sha)
	fi, err := os.Lstat(p)
	if err != nil {
		t.Errorf("no copy of %s: %v", sha, err)
		return
	}
	if !fi.Mode().IsRegular() || fi.Mode().Perm()&0o222 != 0 {
		t.Errorf("%s: mode %v, want a read-only file", sha, fi.Mode())
	}
	if got := hashOf(t, p); got != sha {
		t.Errorf("the copy of %s has the fingerprint %s", sha, got)
	}
}

// noFalseCopy: whatever bears a fingerprint as its name in the second store is that file, whole.
func (c *copySite) noFalseCopy(t *testing.T) {
	t.Helper()
	for _, n := range names(t, c.second) {
		if fingerprintName.MatchString(n) && hashOf(t, filepath.Join(c.second, n)) != n {
			t.Errorf("%s in the second store looks complete and is not", n)
		}
	}
}

// overwrite stands for damage, or a person with full control of the storage.
func overwrite(t *testing.T, path string, content []byte) {
	t.Helper()
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, content, 0o444); err != nil {
		t.Fatal(err)
	}
}

func TestFileCopy_EveryNewFileIsCopiedAndNothingIsWrittenTwice_NFR_AVL_02(t *testing.T) {
	c := newCopySite(t)
	a, b := c.put(t, []byte("abc")), c.put(t, bytes.Repeat([]byte("evidence "), 1<<18))
	c.copied(t)
	c.wantCopy(t, a)
	c.wantCopy(t, b)
	want := []string{a, b}
	slices.Sort(want)
	if got := names(t, c.second); !slices.Equal(got, want) {
		t.Errorf("the second store holds %v, want %v", got, want)
	}

	first, err := os.Stat(filepath.Join(c.second, a))
	if err != nil {
		t.Fatal(err)
	}
	// The next night: one new file, the old ones untouched.
	d := c.put(t, []byte("a later upload"))
	c.copied(t)
	c.wantCopy(t, d)
	again, err := os.Stat(filepath.Join(c.second, a))
	if err != nil || !os.SameFile(first, again) || !first.ModTime().Equal(again.ModTime()) {
		t.Errorf("a file that was already copied was written again (%v)", err)
	}
}

func TestFileCopy_ReadsTheDatabaseOnly_NFR_AVL_02(t *testing.T) {
	c := newCopySite(t)
	sha := c.put(t, []byte("abc"))
	// cms_backup cannot write any table: the job works with reading alone.
	c.copied(t)
	c.wantCopy(t, sha)
	var rows int
	if err := dbtest.As(t, c.dbURL, "cms_backup").QueryRow(`SELECT count(*) FROM files`).Scan(&rows); err != nil || rows != 1 {
		t.Errorf("files: %d %v", rows, err)
	}
}

func TestFileCopy_NeverRemovesAndSaysThatAFileIsMissing_NFR_AVL_02(t *testing.T) {
	c := newCopySite(t)
	a, b := c.put(t, []byte("abc")), c.put(t, []byte("second file"))
	c.copied(t)
	const stray = "note-of-the-storage-person.txt"
	if err := os.WriteFile(filepath.Join(c.second, stray), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(c.storage, a)); err != nil {
		t.Fatal(err)
	}
	d := c.put(t, []byte("third file"))
	c.fails(t, a)
	c.wantCopy(t, a)
	c.wantCopy(t, b)
	c.wantCopy(t, d)
	if _, err := os.Stat(filepath.Join(c.second, stray)); err != nil {
		t.Errorf("a file of the second store was removed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(c.storage, a)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the nightly copy put a missing file back by itself (%v): the loss would go unseen", err)
	}
}

func TestFileCopy_AChangedFileIsNotCopied_NFR_AVL_02(t *testing.T) {
	c := newCopySite(t)
	a := c.put(t, []byte("abc"))
	c.copied(t)
	b, d := c.put(t, []byte("not yet copied")), c.put(t, []byte("honest file"))
	overwrite(t, filepath.Join(c.storage, a), []byte("abd"))               // after its copy
	overwrite(t, filepath.Join(c.storage, b), []byte("changed yet again")) // before its copy
	c.fails(t, b)
	c.wantCopy(t, a) // the good copy stays good
	c.wantCopy(t, d)
	if _, err := os.Lstat(filepath.Join(c.second, b)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a changed file was stored under the fingerprint of the true one (%v)", err)
	}
	c.noFalseCopy(t)
}

func TestFileCopy_AWrongCopyIsNeitherAcceptedNorReplaced_NFR_AVL_02(t *testing.T) {
	c := newCopySite(t)
	a, b := c.put(t, bytes.Repeat([]byte("0123456789"), 1000)), c.put(t, []byte("abc"))
	cut := filepath.Join(c.second, a)
	overwrite(t, cut, []byte("0123456789")) // a short file under the fingerprint of a long one
	before, err := os.Stat(cut)
	if err != nil {
		t.Fatal(err)
	}
	c.fails(t, a)
	c.wantCopy(t, b)
	after, err := os.Stat(cut)
	if err != nil || !os.SameFile(before, after) || after.Size() != 10 {
		t.Errorf("the file in the second store was replaced: %v (write-once)", err)
	}
	c.fails(t, a) // every night, until a person has looked
}

func TestFileCopy_ASecondStoreThatIsOffIsCaughtUp_NFR_AVL_02(t *testing.T) {
	c := newCopySite(t)
	away := filepath.Join(t.TempDir(), "not-mounted")
	c.configure(t, away)
	var shas []string
	for _, night := range []string{"Monday", "Tuesday", "Wednesday"} {
		shas = append(shas, c.put(t, []byte("uploaded on "+night)))
		if code, out := c.copy(t); code == 0 {
			t.Errorf("success with no second store:\n%s", out)
		}
	}
	if _, err := os.Stat(away); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("the folder of the absent store was made on the local disk")
	}
	c.configure(t, c.second)
	c.copied(t)
	for _, sha := range shas {
		c.wantCopy(t, sha)
	}
}

func TestFileCopy_ACopyCutHalfWayDoesNotLookComplete_NFR_AVL_02(t *testing.T) {
	c := newCopySite(t)
	big, small := c.put(t, bytes.Repeat([]byte("abcdefgh"), 1<<20)), c.put(t, []byte("abc")) // 8 MiB
	// A file-size limit stands for a full store: a write fails in the same way. bash counts in KiB.
	code, out := runEnv(t, nil, "ulimit -f 1024", "filecopy", "-config", c.config)
	if code == 0 || strings.Contains(out, "usage:") || !strings.Contains(out, big) {
		t.Errorf("exit code %d, want a failure that names %s:\n%s", code, big, out)
	}
	if _, err := os.Lstat(filepath.Join(c.second, big)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the cut copy bears the file's name (%v)", err)
	}
	c.noFalseCopy(t)
	c.copied(t)
	c.wantCopy(t, big)
	c.wantCopy(t, small)
}

// The program is killed while it writes. Meanwhile it holds no transaction, so the officers' work goes on.
func TestFileCopy_AKilledRunLeavesNoFalseCopyAndHoldsNoTransaction_NFR_AVL_02(t *testing.T) {
	c := newCopySite(t)
	big := c.putLarge(t, 256<<20)
	cmd := exec.Command(binary, "filecopy", "-config", c.config)
	var out output
	cmd.Stdout, cmd.Stderr = &out, &out
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	ended := make(chan struct{})
	go func() { _ = cmd.Wait(); close(ended) }()
	t.Cleanup(func() { _ = cmd.Process.Kill(); <-ended })
	for deadline := time.Now().Add(30 * time.Second); len(names(t, c.second)) == 0; time.Sleep(time.Millisecond) {
		select {
		case <-ended:
			t.Fatalf("filecopy ended and wrote nothing:\n%s", out.String())
		default:
		}
		if time.Now().After(deadline) {
			t.Fatal("nothing is written")
		}
	}
	time.Sleep(20 * time.Millisecond)
	select {
	case <-ended:
	default:
		if n := c.count(t, `SELECT count(*) FROM pg_stat_activity
			WHERE datname = current_database() AND usename = 'cms_backup' AND xact_start IS NOT NULL AND state = 'idle in transaction'`); n != 0 {
			t.Error("a transaction is held open while a file is copied")
		}
		c.put(t, []byte("an upload during the copy"))
	}
	_ = cmd.Process.Signal(syscall.SIGKILL)
	<-ended
	c.noFalseCopy(t)
	c.copied(t)
	c.wantCopy(t, big)
}

// Not parallel. A file is copied in pieces.
func TestFileCopy_StreamsALargeFile_NFR_AVL_02(t *testing.T) {
	c := newCopySite(t)
	big := c.putLarge(t, 256<<20)
	if kib := peakKiB(t, "filecopy", "-config", c.config); kib > 100<<10 {
		t.Errorf("%d MiB of memory for a file of 256 MiB", kib>>10)
	}
	c.wantCopy(t, big)
}

func TestFileCopy_TheSecondStoreMustBeAnotherFolder_NFR_AVL_02(t *testing.T) {
	c := newCopySite(t)
	c.put(t, []byte("abc"))
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(c.storage, link); err != nil {
		t.Fatal(err)
	}
	inside := filepath.Join(c.storage, "second")
	if err := os.Mkdir(inside, 0o700); err != nil {
		t.Fatal(err)
	}
	for what, second := range map[string]string{"the storage itself": c.storage, "a link to it": link, "a folder inside it": inside, "nothing": ""} {
		c.configure(t, second)
		if code, out := c.copy(t); code == 0 {
			t.Errorf("%s as second store was accepted:\n%s", what, out)
		}
	}
}

// SRS NFR-AVL-02: remove one file, and it is restored.
func TestFileRestore_PutsAMissingFileBackFromTheSecondStore_NFR_AVL_02(t *testing.T) {
	c := newCopySite(t)
	a, b := c.put(t, []byte("abc")), c.put(t, []byte("second file"))
	c.copied(t)
	restore := func(sha string) (int, string) {
		t.Helper()
		code, out := run(t, "filerestore", "-config", c.config, "-sha256", sha)
		if strings.Contains(out, "usage:") {
			t.Fatalf("filerestore is not a command of cms-server:\n%s", out)
		}
		return code, out
	}
	if err := os.Remove(filepath.Join(c.storage, a)); err != nil {
		t.Fatal(err)
	}
	if code, out := restore(a); code != 0 {
		t.Fatalf("filerestore: exit code %d:\n%s", code, out)
	}
	p := filepath.Join(c.storage, a)
	if fi, err := os.Stat(p); err != nil || fi.Mode().Perm() != 0o444 || hashOf(t, p) != a {
		t.Fatalf("the restored file: %v %v", fi, err)
	}
	if err := c.store.Verify(context.Background(), sha256.Sum256([]byte("abc"))); err != nil {
		t.Errorf("Verify: %v", err)
	}

	// A file that is there is never replaced, even a changed one: it is evidence of what happened.
	overwrite(t, filepath.Join(c.storage, b), []byte("changed"))
	if code, out := restore(b); code == 0 || string(read(t, filepath.Join(c.storage, b))) != "changed" {
		t.Errorf("a file that is there: exit code %d, or it was replaced:\n%s", code, out)
	}
	// A wrong copy is not put back.
	if err := os.Remove(filepath.Join(c.storage, b)); err != nil {
		t.Fatal(err)
	}
	overwrite(t, filepath.Join(c.second, b), []byte("also changed"))
	if code, out := restore(b); code == 0 {
		t.Errorf("a copy that does not match its fingerprint was restored:\n%s", out)
	}
	if got := names(t, c.storage); !slices.Equal(got, []string{a}) {
		t.Errorf("the storage holds %v, want only %s", got, a)
	}
	for what, sha := range map[string]string{"no such file": strings.Repeat("0", 64), "a path": "../" + a} {
		if code, out := restore(sha); code == 0 {
			t.Errorf("%s: accepted:\n%s", what, out)
		}
	}
}

package main_test

// F11.2 (FR-RET-02, ADR-037): the built command `cms-server erase` on two released cases that name the same files,
// both ordered erased, against a real Auditor.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/courtpkg/testdata/courttest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db/dbtest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/storage"
)

type eraseSite struct {
	*courttest.Site
	files    *site // the keys, certificates and configuration of the command
	second   string
	database string // the name of the main database
}

// newEraseSite has the files of both cases in the storage and in the second store. The orders are the caller's.
func newEraseSite(t *testing.T) *eraseSite {
	t.Helper()
	s := &eraseSite{Site: courttest.New(t), files: newFiles(t), second: t.TempDir()}
	// The mark of the store, which the server writes when it starts; the copy gives the second store one too.
	if err := os.WriteFile(filepath.Join(s.Dir, storage.MarkName), nil, 0o444); err != nil {
		t.Fatal(err)
	}
	copied, err := s.Guard.Files.CopyTo(context.Background(), s.second, func(sha string, err error) { t.Errorf("copy %s: %v", sha, err) })
	if err != nil || copied.Faults != 0 {
		t.Fatalf("copy: %+v, %v", copied, err)
	}
	if err := s.Super.QueryRow(`SELECT current_database()`).Scan(&s.database); err != nil {
		t.Fatal(err)
	}
	server := audittest.NewCert(t, "auditor")
	main := readCert(t, s.files.config["tls_cert"].(string))
	ts := audittest.ServeTLS(t, s.Auditor.Handler(), auditor.ServerTLS(server.TLS, sha256.Sum256(main)))
	f := s.files
	f.file(t, "crl/dsc.crl", s.PKI.CRL, 0o644)
	for key, value := range map[string]any{
		"database":            appURL(t, dbtest.WithDatabase(t, dbtest.AdminURL(t), s.database), "cms_app"),
		"root_certs":          f.file(t, "roots.pem", pemBytes("CERTIFICATE", s.PKI.Root()), 0o644),
		"auditor_url":         ts.URL,
		"auditor_fingerprint": hex.EncodeToString(server.FP[:]),
		"auditor_key":         f.file(t, "real-auditor.pub", publicPEM(t, &s.Key.PublicKey), 0o644),
		"storage":             s.Dir,
		"second_storage":      s.second,
	} {
		f.config[key] = value
	}
	return s
}

func (s *eraseSite) orderBoth(t *testing.T) {
	t.Helper()
	s.OrderErasure(t, courttest.CaseA)
	s.OrderErasure(t, courttest.CaseB)
}

func (s *eraseSite) erase(t *testing.T) (int, string) {
	t.Helper()
	return runEnv(t, nil, "", "erase", "-config", s.files.write(t))
}

// wantFiles counts the files of the two cases in dir.
func wantFiles(t *testing.T, dir string, want int, what string) {
	t.Helper()
	got := 0
	for _, h := range courttest.Erased {
		if _, err := os.Lstat(filepath.Join(dir, h)); err == nil {
			got++
		}
	}
	if got != want {
		t.Errorf("%s: %d files of the cases, want %d", what, got, want)
	}
}

// refusedErase expects exit code 1, the words and every file where it was.
func (s *eraseSite) refusedErase(t *testing.T, words ...string) string {
	t.Helper()
	code, out := s.erase(t)
	if code != 1 {
		t.Errorf("exit code %d, want 1:\n%s", code, out)
	}
	for _, w := range words {
		if !strings.Contains(out, w) {
			t.Errorf("the output does not say %q:\n%s", w, out)
		}
	}
	wantFiles(t, s.Dir, len(courttest.Erased), "storage")
	return out
}

func TestEraseRun_RemovesFromBothStoresAndEndsWithZero_FR_RET_02(t *testing.T) {
	s := newEraseSite(t)
	s.orderBoth(t)
	for run := range 2 {
		code, out := s.erase(t)
		if code != 0 || !strings.Contains(out, "nothing is left to remove") {
			t.Fatalf("run %d: exit code %d:\n%s", run+1, code, out)
		}
	}
	wantFiles(t, s.Dir, 0, "storage")
	wantFiles(t, s.second, 0, "second store")
}

func TestEraseRun_WithoutSecondStorageOrTheMarkNothingIsRemoved_FR_RET_02(t *testing.T) {
	s := newEraseSite(t)
	s.orderBoth(t)
	delete(s.files.config, "second_storage")
	s.refusedErase(t, `"second_storage" is missing`)

	s.files.config["second_storage"] = t.TempDir() // as a disk that is not mounted
	s.refusedErase(t, "does not hold the mark")

	s.files.config["second_storage"] = s.second
	if err := os.Rename(filepath.Join(s.Dir, storage.MarkName), filepath.Join(s.Dir, "mark.away")); err != nil {
		t.Fatal(err)
	}
	s.refusedErase(t, "does not hold the mark")
	wantFiles(t, s.second, len(courttest.Erased), "second store")
}

func TestEraseRun_WhileTheNightlyCopyRunsNothingIsRemoved_FR_RET_02_NFR_AVL_02(t *testing.T) {
	s := newEraseSite(t)
	s.orderBoth(t)
	mark, err := os.Open(filepath.Join(s.Dir, storage.MarkName))
	if err != nil {
		t.Fatal(err)
	}
	defer mark.Close()
	if err := syscall.Flock(int(mark.Fd()), syscall.LOCK_SH); err != nil { // as filecopy holds it
		t.Fatal(err)
	}
	s.refusedErase(t, "the nightly copy or an erasure is running")
}

// "Erased" is not said of files that stay: they are counted and named as staying, and a case that was refused is
// not said to have nothing left.
func TestEraseRun_SaysWhichFilesStayAndWhichCaseWasRefused_FR_RET_02(t *testing.T) {
	s := newEraseSite(t)
	s.OrderErasure(t, courttest.CaseA)
	code, out := s.erase(t)
	if code != 0 || !strings.Contains(out, "7 files stay because another case names them") {
		t.Errorf("exit code %d, want 0 and the files that stay for case B:\n%s", code, out)
	}
	wantFiles(t, s.Dir, len(courttest.Erased), "storage")

	s.OrderErasure(t, courttest.CaseB)
	s.Hold(t, courttest.CaseA)
	s.Hold(t, courttest.CaseB)
	out = s.refusedErase(t)
	for _, ref := range []string{courttest.CaseA, courttest.CaseB} {
		if !strings.Contains(out, "case "+ref+": nothing was removed") {
			t.Errorf("the output does not say that nothing was removed of case %s:\n%s", ref, out)
		}
	}
	if strings.Contains(out, "0 still to remove") {
		t.Errorf("a refused case is said to have nothing left:\n%s", out)
	}
}

// A second store that lacks a file is not the one the nightly copy fills, or the copy has not run: nothing is
// removed. A run that stopped between the two stores is finished by the next run.
func TestEraseRun_AWrongSecondStoreRemovesNothing_FR_RET_02_NFR_AVL_02(t *testing.T) {
	s := newEraseSite(t)
	s.orderBoth(t)
	other := t.TempDir() // a store with the mark, but another one
	if err := os.WriteFile(filepath.Join(other, storage.MarkName), nil, 0o444); err != nil {
		t.Fatal(err)
	}
	s.files.config["second_storage"] = other
	s.refusedErase(t, "not in the second store", "filecopy")

	// One file is missing from the right store: the copy has not run since it was taken in.
	s.files.config["second_storage"] = s.second
	if err := os.Remove(filepath.Join(s.second, courttest.Erased[0])); err != nil {
		t.Fatal(err)
	}
	s.refusedErase(t, courttest.Erased[0], "not in the second store")
	wantFiles(t, s.second, len(courttest.Erased)-1, "second store")
}

func TestEraseRun_ARunThatStoppedAfterTheSecondStoreIsFinished_FR_RET_02(t *testing.T) {
	s := newEraseSite(t)
	s.orderBoth(t)
	// As a run that stopped: it noted the file and removed it from the second store, not yet from the storage.
	sha, err := hex.DecodeString(courttest.Erased[0])
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.App.Exec(`INSERT INTO erased_files (sha256, alg, removed_at) VALUES ($1, 'SHA-256', now())`, sha); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(s.second, courttest.Erased[0])); err != nil {
		t.Fatal(err)
	}
	if code, out := s.erase(t); code != 0 {
		t.Fatalf("exit code %d:\n%s", code, out)
	}
	wantFiles(t, s.Dir, 0, "storage")
}

// The nightly copy says how many files it left out because they were erased (C9 of the M11 review).
func TestEraseRun_TheNightlyCopySaysHowManyFilesWereErased_FR_RET_02_NFR_AVL_02(t *testing.T) {
	s := newEraseSite(t)
	config := filepath.Join(t.TempDir(), "filecopy.json")
	writeJSON(t, config, map[string]any{"database": appURL(t, dbtest.WithDatabase(t, dbtest.AdminURL(t), s.database), "cms_backup"),
		"storage": s.Dir, "second_storage": s.second})
	copyNow := func(want string) {
		t.Helper()
		code, out := runEnv(t, nil, "", "filecopy", "-config", config)
		if code != 0 || !strings.Contains(out, want) {
			t.Errorf("filecopy: exit code %d, want 0 and %q:\n%s", code, want, out)
		}
	}
	copyNow(" 0 left out because they were erased")
	s.orderBoth(t)
	if code, out := s.erase(t); code != 0 {
		t.Fatalf("erase: exit code %d:\n%s", code, out)
	}
	copyNow(" 7 left out because they were erased")
}

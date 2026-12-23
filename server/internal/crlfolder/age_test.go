package crlfolder_test

// F8.6 (FR-SIG-03, ADR-008): both servers warn, in their log, when the newest list they hold of an issuer was
// issued more than 7 days ago. The newest one counts, wherever it came from: the folder, or (main server) the
// two-person import that stores it in the database.

import (
	"bytes"
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/crlfolder"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db/dbtest"
)

// The list of each case is good for a month, so that only its age can be warned about.
var (
	now   = audittest.Time
	month = now.Add(30 * 24 * time.Hour)
)

const week = 7 * 24 * time.Hour

func store(t *testing.T) *auth.RevocationLists {
	t.Helper()
	url, super := dbtest.New(t)
	if err := db.Migrate(context.Background(), super, db.Migrations); err != nil {
		t.Fatal(err)
	}
	return &auth.RevocationLists{DB: dbtest.As(t, url, "cms_app")}
}

// load reads a folder holding these lists, twice as the running server does, and returns the warnings that speak
// of 7 days.
func load(t *testing.T, s *auth.RevocationLists, lists ...[]byte) []string {
	t.Helper()
	dir := t.TempDir()
	for i, der := range lists {
		if err := os.WriteFile(filepath.Join(dir, string(rune('a'+i))+".crl"), der, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	var out bytes.Buffer
	before := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&out, nil)))
	defer slog.SetDefault(before)
	f := &crlfolder.Folder{Dir: dir, Program: "cms-test"}
	f.Load(context.Background(), s, now)
	f.Load(context.Background(), s, now)
	var warnings []string
	for _, line := range strings.Split(out.String(), "\n") {
		if strings.Contains(line, "level=WARN") && strings.Contains(line, "7 days") {
			warnings = append(warnings, line)
		}
	}
	return warnings
}

// The tests of this package share the default logger, so they do not run in parallel.
func TestLoad_WarnsOnceWhenTheNewestListIsOverSevenDaysOld_FR_SIG_03(t *testing.T) {
	p := audittest.NewPKI(t)
	got := load(t, store(t), p.ListUntil(now.Add(-week-time.Second), month))
	if len(got) != 1 || !strings.Contains(got[0], "Auditor Test Root") {
		t.Errorf("warnings %q, want one that names the issuer", got)
	}
}

func TestLoad_NoAgeWarningAtSevenDaysOrWithANewerList_FR_SIG_03(t *testing.T) {
	p := audittest.NewPKI(t)
	if got := load(t, store(t), p.ListUntil(now.Add(-week), month)); len(got) != 0 {
		t.Errorf("at exactly 7 days: %q", got)
	}
	if got := load(t, store(t), p.ListUntil(now.Add(-2*week), month), p.ListUntil(now.Add(-time.Hour), month)); len(got) != 0 {
		t.Errorf("with a newer list in the folder: %q", got)
	}
}

func TestLoad_ANewerListInTheDatabaseStopsTheAgeWarning_FR_SIG_03(t *testing.T) {
	p := audittest.NewPKI(t)
	s := store(t)
	if _, err := s.Store(context.Background(), p.ListUntil(now.Add(-time.Hour), month)); err != nil {
		t.Fatal(err)
	}
	if got := load(t, s, p.ListUntil(now.Add(-2*week), month)); len(got) != 0 {
		t.Errorf("the database holds a newer list: %q", got)
	}
}

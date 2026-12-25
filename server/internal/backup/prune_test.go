package backup_test

// M9 F9.7 (D-79): which old backups are removed. Kept are all of the last 90 days and the newest of each calendar
// month for a year, and never fewer than the 90 newest files.

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/backup"
)

var (
	job = backup.Job{Prefix: "cms-"}
	now = time.Date(2026, 12, 25, 23, 0, 0, 0, time.UTC)
)

func named(t time.Time) string { return "cms-" + t.Format("20060102T150405Z") + ".dump.enc" }

func put(t *testing.T, dir string, names ...string) {
	t.Helper()
	for _, n := range names {
		if err := os.WriteFile(filepath.Join(dir, n), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func left(t *testing.T, dir string) []string {
	t.Helper()
	es, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range es {
		out = append(out, e.Name())
	}
	return out
}

// daily is one backup a night for the given number of days, the newest at now.
func daily(t *testing.T, dir string, days int) {
	for i := range days {
		put(t, dir, named(now.AddDate(0, 0, -i)))
	}
}

func TestRemoveOld_Keeps90DaysAndOneOfEachMonthForAYear(t *testing.T) {
	dir := t.TempDir()
	daily(t, dir, 500)
	removed, err := job.RemoveOld(dir, now)
	if err != nil {
		t.Fatal(err)
	}
	var want []string
	for i := range 91 { // today and the 90 days before it
		want = append(want, named(now.AddDate(0, 0, -i)))
	}
	// The newest of each older month within the year. The 90 days reach back to 26 September.
	for _, day := range []string{"20251231", "20260131", "20260228", "20260331", "20260430", "20260531", "20260630",
		"20260731", "20260831"} {
		want = append(want, "cms-"+day+"T230000Z.dump.enc")
	}
	slices.Sort(want)
	if got := left(t, dir); !slices.Equal(got, want) {
		t.Errorf("kept %d files %v,\nwant %d %v", len(got), got, len(want), want)
	}
	if len(removed)+len(want) != 500 {
		t.Errorf("says %d removed, want %d", len(removed), 500-len(want))
	}
	for _, n := range removed {
		if slices.Contains(want, n) {
			t.Errorf("says %s was removed", n)
		}
	}
}

func TestRemoveOld_NeverBelowThe90Newest(t *testing.T) {
	// No backup was made for years, or the clock is far ahead: the newest 90 stay all the same.
	dir := t.TempDir()
	daily(t, dir, 100)
	if _, err := job.RemoveOld(dir, now.AddDate(10, 0, 0)); err != nil {
		t.Fatal(err)
	}
	var want []string
	for i := range 90 {
		want = append(want, named(now.AddDate(0, 0, -i)))
	}
	slices.Sort(want)
	if got := left(t, dir); !slices.Equal(got, want) {
		t.Errorf("kept %d files %v, want the 90 newest", len(got), got)
	}
}

func TestRemoveOld_ATimeInTheFutureRemovesNothing(t *testing.T) {
	dir := t.TempDir()
	daily(t, dir, 500)
	future := named(now.Add(time.Hour))
	put(t, dir, future)
	removed, err := job.RemoveOld(dir, now)
	if err == nil || !strings.Contains(err.Error(), future) {
		t.Errorf("error %v, want one that names %s", err, future)
	}
	if len(removed) != 0 || len(left(t, dir)) != 501 {
		t.Errorf("removed %v", removed)
	}
}

func TestRemoveOld_OnlyOwnPlainFiles(t *testing.T) {
	dir := t.TempDir()
	daily(t, dir, 90)
	old := named(now.AddDate(-3, 0, 0))
	others := []string{
		"cms-auditor-20200101T000000Z.dump.enc", // the other server's
		old + ".bak", "x" + old, ".backup-123", "cms-20200101T000000Z.dump",
		"cms-20200101T000000.5Z.dump.enc", "cms-20201399T000000Z.dump.enc",
	}
	put(t, dir, others...)
	target := filepath.Join(t.TempDir(), "elsewhere")
	put(t, filepath.Dir(target), "elsewhere")
	link := named(now.AddDate(-4, 0, 0))
	if err := os.Symlink(target, filepath.Join(dir, link)); err != nil {
		t.Fatal(err)
	}
	folder := named(now.AddDate(-5, 0, 0))
	if err := os.Mkdir(filepath.Join(dir, folder), 0o700); err != nil {
		t.Fatal(err)
	}
	put(t, dir, old)
	removed, err := job.RemoveOld(dir, now)
	if err != nil || !slices.Equal(removed, []string{old}) {
		t.Fatalf("removed %v, %v; want only %s", removed, err, old)
	}
	for _, n := range append(others, link, folder) {
		if !slices.Contains(left(t, dir), n) {
			t.Errorf("%s was removed", n)
		}
	}
	if _, err := os.Stat(target); err != nil {
		t.Errorf("the target of the link: %v", err)
	}
}

// A store that writes once refuses the removal. It is stood in for by the file attribute "immutable", which needs
// root and a file system that has it.
func TestRemoveOld_ARefusedRemovalIsToldAndTheOthersGoOn(t *testing.T) {
	dir := t.TempDir()
	daily(t, dir, 90)
	kept, gone := named(now.AddDate(-3, 0, 0)), named(now.AddDate(-4, 0, 0))
	put(t, dir, kept, gone)
	path := filepath.Join(dir, kept)
	if out, err := exec.Command("chattr", "+i", path).CombinedOutput(); err != nil {
		t.Skipf("no file can be made unremovable here: %v: %s", err, out)
	}
	t.Cleanup(func() {
		if out, err := exec.Command("chattr", "-i", path).CombinedOutput(); err != nil {
			t.Errorf("chattr -i: %v: %s", err, out)
		}
	})
	removed, err := job.RemoveOld(dir, now)
	if err == nil || !strings.Contains(err.Error(), kept) {
		t.Errorf("error %v, want one that names %s", err, kept)
	}
	if !slices.Equal(removed, []string{gone}) {
		t.Errorf("removed %v, want %s", removed, gone)
	}
}

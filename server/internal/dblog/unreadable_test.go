package dblog_test

// FR-GW-01: one recording that cannot be read holds back no other, and is alerted by name.

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor"
)

// unreadable puts a link to itself in place of a file of recording n, which nobody can open, root included.
func (g *gateway) unreadable(n, name string) {
	g.t.Helper()
	path := filepath.Join(g.io, "00", "00", n, name)
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		g.t.Fatal(err)
	}
	if err := os.Symlink(name, path); err != nil {
		g.t.Fatal(err)
	}
}

func TestRecordings_OneThatCannotBeReadHoldsBackNoOtherAndIsAlerted_FR_GW_01(t *testing.T) {
	for name, file := range map[string]string{"its log": "log", "what was shown": "ttyout"} {
		t.Run(name, func(t *testing.T) {
			g := newGateway(t)
			g.start("01", "1800000000", "one")
			g.start("02", "1800000050", "two")
			g.unreadable("01", file)
			r := g.recorder()
			for range 2 {
				if err := r.Forward(context.Background()); err == nil {
					t.Fatal("Forward = nil, want the fault of the recording")
				}
			}
			_, dir := g.export()
			g.wantFile(dir, "1800000050-000002", "ttyout", "two")
			// The session is named as far as it can be: without its log only its folder is known.
			want := "1800000000-000001"
			if file == "log" {
				want = "00/00/01"
			}
			if got := g.alerts(auditor.AlertLog); len(got) != 1 {
				t.Fatalf("%d alerts, want one: %+v", len(got), got)
			}
			g.wantAlerts(want)
		})
	}
}

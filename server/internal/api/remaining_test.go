package api

import (
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/workflow"
)

// D-76: a case of uploaded files only closes with the release, so its download is still ahead of it.
func TestRemaining_ACaseClosedByTheReleaseStillShowsTheDownload_D76(t *testing.T) {
	closed := &listedCase{status: string(workflow.CaseClosed), items: []listedItem{{mark: "M-2", kind: "digital_files"}}}
	got := remaining(closed, map[string]bool{}, false, workflow.State{})
	if len(got) != 1 || got[0]["step"] != 10 {
		t.Errorf("remaining = %v, want the download, step 10", got)
	}
	if got := remaining(closed, map[string]bool{"10": true}, false, workflow.State{}); len(got) != 0 {
		t.Errorf("after the download: remaining = %v, want nothing", got)
	}
}

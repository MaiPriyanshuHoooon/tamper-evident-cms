package courtpkg_test

// The Auditor's part of an export: what it records of the statement it signs, and the holds it states.

import (
	"context"
	"encoding/hex"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/courtpkg/testdata/courttest"
)

func TestExport_TheAuditorRecordsEachStatementItSigns_FR_LOG_01(t *testing.T) {
	t.Parallel()
	s := courttest.New(t)
	s.Export(t, caseA)
	log, err := s.Auditor.AuditLog(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	var found []auditor.AuditEntry
	for _, e := range log {
		if e.Action == "case.statement" {
			found = append(found, e)
		}
	}
	if len(found) != 1 {
		t.Fatalf("%d entries of a statement, want 1: %+v", len(found), found)
	}
	e, blocks := found[0], caseBlocks(s, caseA)
	last := blocks[len(blocks)-1].Code
	want := "ok: 10 blocks, newest code " + hex.EncodeToString(last[:16])
	if len(blocks) != 10 || e.Target != caseA || e.UserID != courttest.LM.ID || e.Role != "lab_manager" || e.No != 0 ||
		e.Result != want || e.IP == "" || !e.Time.Equal(s.Clock.Now().UTC().Truncate(time.Second)) {
		t.Errorf("entry %+v, want the case, %q, the time and who asked", e, want)
	}
}

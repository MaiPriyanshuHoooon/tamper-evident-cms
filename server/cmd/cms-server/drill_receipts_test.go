package main_test

// The report of the restore drill says how much of the restored ledger the Auditor has confirmed, and a backup
// without a record of the ledger does not pass (NFR-AVL-01).

import (
	"path/filepath"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
)

func TestRestoreDrill_SaysHowManyBlocksHaveNoReceipt_NFR_AVL_01(t *testing.T) {
	for noReceipt, want := range map[int]string{0: "0", 2: "1"} {
		d := newDrillSite(t, noReceipt)
		d.backup = d.take(t)
		wantLines(t, d.passes(t, nil), `^Blocks without a receipt: `+want+`$`)
	}
}

func TestRestoreDrill_FailsForALedgerWithoutARecord_NFR_AVL_01(t *testing.T) {
	d := &drillSite{backupSite: configureBackup(t, newSite(t)), report: filepath.Join(t.TempDir(), "drill.txt")}
	var target string
	target, d.restored = emptyDatabase(t)
	d.config = map[string]any{
		"database":    appURL(t, target, "postgres"),
		"auditor_key": d.file(t, "drill-auditor.pub", publicPEM(t, audittest.Key(t).Public()), 0o644),
	}
	d.backup = d.take(t)
	report := d.fails(t, nil, `no record`)
	wantLines(t, report, `^Last record: 0$`, `^Blocks without a receipt: 0$`)
}

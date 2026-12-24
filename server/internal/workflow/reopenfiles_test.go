package workflow_test

// M10 audit S1 (FR-WF-16, SDS 10.3): a file signed before the reopening is no amended report, neither the report of
// another item nor a tool log.

import (
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/workflow"
)

// amendedWith is amended with one file of the report of M-1 replaced.
func amendedWith(key, sha string) map[string]any {
	d := amended(changed)
	d["reports"].([]any)[0].(map[string]any)[key] = hashOf(sha)
	return d
}

func TestApply_AFileSignedBeforeTheReopeningIsNoNewReport_FR_WF_16(t *testing.T) {
	e := newEnv(t)
	e.releasedDevices(recvA, an, an2)
	e.mustApply(dsc(t, lm, recvA, "case.reopened", reopenData(reopenWhy, "M-1")))
	e.storeReport1v2()
	for name, d := range map[string]map[string]any{
		"the report of another item":     amendedWith("report", repSHA2),
		"the old tool log as the report": amendedWith("report", logSHA1),
		"the tool log of another item":   amendedWith("report", logSHA2),
		"an old report as the log":       amendedWith("log", repSHA1),
		"another item's report as log":   amendedWith("log", repSHA2),
	} {
		t.Run(name, func(t *testing.T) {
			e := e
			e.t = t
			e.refusedRows(dsc(t, an, recvA, "report.signed", d), workflow.ErrInvalid)
		})
	}
	// The Auditor and a rebuild judge it with the same code.
	e.seedAssigned(dsc(t, an, recvA, "report.signed", amendedWith("report", repSHA2)))
	e.refusedRebuildIs(workflow.ErrInvalid, "another item's report as the amended report")
}

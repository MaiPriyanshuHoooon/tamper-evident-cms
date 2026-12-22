package workflow_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/workflow"
)

// RULES UNDER TEST (F4.7; FR-WF-06, FR-WF-09, FR-LED-04, FR-ITEM-03; SDS 10.1 and 10.3 row report.signed; D-16, D-20).
//
// SRS FR-WF-06: "Analyst uploads the report for each assigned item, naming the tool and version used, with the tool's
// own log attached, and signs it with DSC". SDS 10.3, step 7: report.signed is DSC-signed by "The item's analyst"; what it
// records is "Tool and version". The SDS reports table (reports(case_ref, mark, version, kind, sha256, alg, tool,
// tool_version, author, block)) has one tool and one tool_version for one report file, so one tool for each item. The
// table is not in the migrations and this feature does not add it (see WORKING ROWS).
// "Done when" (phases/, M4 F4.7): "Report without tool/version is refused".
//
// API: no new exported name. report.signed is tested through Apply and Rebuild. The rules table row (analyst, DSC, item
// verified, case in examination, new item state "reported") is built (F4.1). What F4.7 adds is the data check, the
// analyst check, the stored-file check, and the working rows (the same hooks as F4.5/F4.6: checkContent, hasContentCheck,
// writeDecision, Rebuild).
//
// DATA SHAPE (decision 1; strict, as D-14/D-17/D-19/D-20/D-21). One block covers one or more items, as items.received and
// item.not_examined do. "items" keeps the F4.1 meaning (list of marks, at least one, no repeats), so StateOf and Next are
// unchanged. The report of each item is one entry of "reports", exactly one entry for each mark in "items", none for another
// mark, none twice:
//
//	report.signed
//	  {"items": ["M-1", "M-2"],
//	   "reports": [
//	     {"mark": "M-1",
//	      "report": {"alg": "SHA-256", "sha256": "<64 lower-case hex>"},   // the report file; must be a stored file
//	      "log":    {"alg": "SHA-256", "sha256": "<64 lower-case hex>"},   // the tool's own log file; must be a stored file
//	      "tool": "Autopsy",                                               // text, 1 to 500 characters, not blank, no control characters
//	      "tool_version": "4.21.0"}]}                                      // same rule as "tool"
//
// "tool" and "tool_version" are text as cases.Text reads it (as the reason of F4.6). The SDS says "Tool and version" (one of
// each, and one tool column in the reports table), so there is no list of tools: an analyst who used two tools for one item
// signs one block for each report file, or names the main tool. No findings or summary field: neither the SRS nor the SDS
// names one for P1 (the report file holds the findings). Missing, unknown and repeated keys, nulls, wrong types, blank text,
// a hash that is not {alg: SHA-256, sha256: 64 lower-case hex} and a "upload" key are ErrInvalid. The block holds the
// fingerprints, never the bytes of a file.
//
// STORED FILES (decision 2). The report and the log of every entry must each be a stored file (the files table, as the
// photographs of acceptance, cases.CheckStored). One that is not stored is ErrInvalid. The same check runs in Rebuild.
//
// WHO (decision 3). Only the analyst assigned to the item may sign its report, read from the case's blocks as in F4.5
// (checkAnalyst, never items.analyst): another analyst is ErrNotAssigned, another role is ErrRole. Every item of the block
// must be the actor's, else ErrNotAssigned and nothing is saved. The item must be verified (ErrOutOfOrder otherwise, from Next).
//
// CHECK ORDER. State (ErrOutOfOrder / ErrUnknownItem), role (ErrRole), shape (ErrInvalid), analyst (ErrNotAssigned), stored
// files (ErrInvalid), then the signature. A refusal saves no block and changes no row.
//
// WORKING ROWS (decision 4). There is no report column in items and the SDS reports table is not built, so nothing is added:
// through writeDecision each item named gets status = "reported" and last_block = the block number; the case gets the state
// Next gave (technical review once every item is reported or not examined, FR-WF-12) and last_block. items.analyst is not
// changed. The report is found through its block (and, in M5, the reports table, from the ledger). If the lab wants the
// reports table in P1, it is a later change that Rebuild fills from the same blocks.
//
// workflow.Rebuild writes the same rows from the stored blocks and, for this action too, repeats what Apply checked: a DSC
// block, signed by an analyst active at that block, who was the item's analyst by the earlier blocks, valid data, report and
// log stored, a valid signature. Nothing is written if one check fails.
//
// EXISTING TESTS CHANGED (setup only): apply_test.go TestApply_DSCActionAfterFullPathBuildsTheStateFromTheLedger_FR_LED_04;
// notexamined_test.go m1Reported and TestApply_NotExaminedIsOutOfOrderForAnItemThatIsNotInMismatch_FR_WF_17 (their
// report.signed data and the stored files it needs).

// The files of the fixture. The texts are written here; each digest was computed independently, with GNU coreutils 9.4
// `printf '%s' "<text>" | sha256sum` (not by the code under test), and is checked against the store in storeReportFiles.
const (
	repText1 = "Examination report for item M-1: acquisition verified, no anomalies recorded."
	logText1 = "Tool log for item M-1: acquisition started; acquisition finished; hashes verified."
	repText2 = "Examination report for item M-2: file set reviewed, no anomalies recorded."
	logText2 = "Tool log for item M-2: files enumerated; hashes computed; report generated."

	repSHA1 = "3c692c542f1e1296218c5dca6e4da2352622135df555d89f8a44d1fa6805eb98"
	logSHA1 = "1757b35c3068c442e8b6081fffb08c5ad575d10a720e59fc77898b34c8bd0683"
	repSHA2 = "76559c0e1fc977c3e8314a0882ff894fb03c534803fbdc1eb9aee3acb68ddb1f"
	logSHA2 = "6e6709d0a5afa9b4a2a7a7e9274f8c139d33ef5013d1db1ad6c6ae31ce58ff02"

	tool1, ver1 = "Autopsy", "4.21.0"
	tool2, ver2 = "FTK Imager", "4.7.1.2"
)

// storeReportFiles puts the four files into the write-once store, as the upload step stores a report and its log. Calling it
// twice is fine: a stored file is never replaced.
func (e env) storeReportFiles() {
	e.t.Helper()
	for _, f := range []struct{ text, media, want string }{
		{repText1, "application/pdf", repSHA1}, {logText1, "application/octet-stream", logSHA1},
		{repText2, "application/pdf", repSHA2}, {logText2, "application/octet-stream", logSHA2},
	} {
		got, err := e.store.Put(e.ctx, strings.NewReader(f.text), f.media, 1<<20, now)
		if err != nil {
			e.t.Fatal(err)
		}
		if hexOf(got.SHA256) != f.want {
			e.t.Fatalf("stored %s, want %s", hexOf(got.SHA256), f.want)
		}
	}
}

// repEntry is the report of one item (M-1 or M-2) with its own report file and log file.
func repEntry(mark, tool, version string) map[string]any {
	rep, log := repSHA1, logSHA1
	if mark == "M-2" {
		rep, log = repSHA2, logSHA2
	}
	return map[string]any{"mark": mark, "report": hashOf(rep), "log": hashOf(log), "tool": tool, "tool_version": version}
}

// reportData is the data of report.signed: the marks are those of the entries, in order.
func reportData(entries ...map[string]any) map[string]any {
	rs := []any{}
	for _, en := range entries {
		rs = append(rs, en)
	}
	return map[string]any{"items": marksOf(entries), "reports": rs}
}

// goodReport is valid report data for the marks, with the tool and version of the fixture. Used by the tests of other features.
func goodReport(marks ...string) map[string]any {
	var es []map[string]any
	for _, m := range marks {
		if m == "M-2" {
			es = append(es, repEntry(m, tool2, ver2))
		} else {
			es = append(es, repEntry(m, tool1, ver1))
		}
	}
	return reportData(es...)
}

// repWith is the data of one item (M-1), its entry changed by f.
func repWith(f func(en map[string]any)) map[string]any {
	en := repEntry("M-1", tool1, ver1)
	d := reportData(en) // items is "M-1"; f may then spoil the entry, which d holds
	f(en)
	return d
}

// verified readies case ref until both items are verified: M-1 (a device) is received and imaged by a1, M-2 (an uploaded
// file) is received by a2. The files of the report are stored.
func (e env) verified(ref string, a1, a2 actor) {
	e.t.Helper()
	e.ready(ref, a1, a2)
	e.storeReportFiles()
	e.mustApply(dsc(e.t, a1, ref, "items.received", recvData(false, devEntry("M-1"))))
	e.mustApply(dsc(e.t, a1, ref, "item.imaged", imagedData("M-1", photoABC, photoABC)))
	e.mustApply(dsc(e.t, a2, ref, "items.received", recvData(true, fileEntry("M-2", fileSHA))))
}

// ---------- the happy path ----------

func TestApply_AnalystSignsTheReportOfAnItemAndTheBlockHoldsToolVersionAndBothFingerprints_FR_WF_06(t *testing.T) {
	e := newEnv(t)
	e.verified(recvA, an, an)
	data := reportData(repEntry("M-1", tool1, ver1))
	b := e.applied(dsc(t, an, recvA, "report.signed", data), data)

	if env, _ := ledger.ParseEnvelope(b.Envelope); len(env.Signatures) != 1 || env.Signatures[0].By != an.ID || env.Session != 0 {
		t.Fatalf("envelope = %+v, want one DSC signature by the analyst", env)
	}
	en := signedData(t, b)["reports"].([]any)[0].(map[string]any)
	if en["tool"] != tool1 || en["tool_version"] != ver1 {
		t.Fatalf("entry = %v, want the tool and version the analyst named", en)
	}
	for key, want := range map[string]string{"report": repSHA1, "log": logSHA1} {
		h, _ := en[key].(map[string]any)
		if h["alg"] != "SHA-256" || h["sha256"] != want {
			t.Fatalf("%s = %v, want SHA-256 %s", key, en[key], want)
		}
	}
	e.wantItem(recvA, "M-1", "reported", an.ID, b.N)
	e.wantItem(recvA, "M-2", "verified", an.ID, e.itemRow(recvA, "M-2").lastBlock) // not named: unchanged
	if r := e.itemRow(recvA, "M-2"); r.lastBlock >= b.N {
		t.Fatalf("M-2 = %+v, changed by a block that does not name it", r)
	}
	if r := e.caseRow(recvA); r.status != "in_examination" || r.lastBlock != b.N {
		t.Fatalf("case row = %+v, want in_examination at block %d", r, b.N)
	}
	if got := e.stateOf(recvA); got.Items["M-1"] != workflow.ItemReported || got.Items["M-2"] != workflow.ItemVerified {
		t.Fatalf("state = %+v", got)
	}
}

func TestApply_OneBlockMayReportSeveralItemsEachWithItsOwnToolAndFiles_FR_WF_06(t *testing.T) {
	e := newEnv(t)
	e.verified(recvA, an, an)
	data := reportData(repEntry("M-1", tool1, ver1), repEntry("M-2", tool2, ver2))
	b := e.applied(dsc(t, an, recvA, "report.signed", data), data)
	e.wantItem(recvA, "M-1", "reported", an.ID, b.N)
	e.wantItem(recvA, "M-2", "reported", an.ID, b.N)
	// Every item is reported, so the case goes to technical review (FR-WF-12).
	want := workflow.State{Case: workflow.CaseTechReview, Items: both(workflow.ItemReported)}
	if got := e.stateOf(recvA); got.Case != want.Case || got.Items["M-1"] != workflow.ItemReported || got.Items["M-2"] != workflow.ItemReported {
		t.Fatalf("state = %+v, want %+v", got, want)
	}
	if r := e.caseRow(recvA); r.status != "tech_review" || r.lastBlock != b.N {
		t.Fatalf("case row = %+v, want tech_review at block %d", r, b.N)
	}
}

func TestApply_TwoAnalystsReportTheirOwnItemsInSeparateBlocks_FR_WF_06(t *testing.T) {
	e := newEnv(t)
	e.verified(recvA, an, an2) // M-1 is an's, M-2 is an2's
	b1 := e.mustApply(dsc(t, an, recvA, "report.signed", goodReport("M-1")))
	if r := e.caseRow(recvA); r.status != "in_examination" {
		t.Fatalf("case row = %+v after one of two reports", r)
	}
	b2 := e.mustApply(dsc(t, an2, recvA, "report.signed", goodReport("M-2")))
	e.wantItem(recvA, "M-1", "reported", an.ID, b1.N)
	e.wantItem(recvA, "M-2", "reported", an2.ID, b2.N)
	if r := e.caseRow(recvA); r.status != "tech_review" || r.lastBlock != b2.N {
		t.Fatalf("case row = %+v, want tech_review at block %d", r, b2.N)
	}
}

func TestApply_ReportAfterAnItemNotExaminedStillSendsTheCaseToTechnicalReview_FR_WF_12(t *testing.T) {
	e := newEnv(t)
	e.ready(recvA, an, an)
	e.storeReportFiles()
	e.mustApply(dsc(t, an, recvA, "item.mismatch", mismatchData(fileMis("M-2", photoABC))))
	e.mustApply(dsc(t, lm, recvA, "item.not_examined", notExaminedData(neReason("M-2", neWhy))))
	e.mustApply(dsc(t, an, recvA, "items.received", recvData(false, devEntry("M-1"))))
	e.mustApply(dsc(t, an, recvA, "item.imaged", imagedData("M-1", photoABC, photoABC)))
	b := e.mustApply(dsc(t, an, recvA, "report.signed", goodReport("M-1")))
	if r := e.caseRow(recvA); r.status != "tech_review" || r.lastBlock != b.N {
		t.Fatalf("case row = %+v, want tech_review", r)
	}
}

// ---------- "done when": a report without tool or version is refused ----------

func TestApply_ReportWithoutToolOrVersionIsRefusedAndSavesNothing_FR_WF_06(t *testing.T) {
	e := newEnv(t)
	e.verified(recvA, an, an)
	long := strings.Repeat("a", 501)
	for name, f := range map[string]func(en map[string]any){
		"no tool":           func(en map[string]any) { delete(en, "tool") },
		"no tool_version":   func(en map[string]any) { delete(en, "tool_version") },
		"neither":           func(en map[string]any) { delete(en, "tool"); delete(en, "tool_version") },
		"empty tool":        func(en map[string]any) { en["tool"] = "" },
		"blank tool":        func(en map[string]any) { en["tool"] = "   \t " },
		"empty version":     func(en map[string]any) { en["tool_version"] = "" },
		"blank version":     func(en map[string]any) { en["tool_version"] = "  " },
		"tool is a bool":    func(en map[string]any) { en["tool"] = true },
		"version is a map":  func(en map[string]any) { en["tool_version"] = map[string]any{"major": "4"} },
		"version is a list": func(en map[string]any) { en["tool_version"] = []any{"4.21.0"} },
		"tool with newline": func(en map[string]any) { en["tool"] = "Auto\npsy" },
		"tool too long":     func(en map[string]any) { en["tool"] = long },
		"version too long":  func(en map[string]any) { en["tool_version"] = long },
		// The SDS names one tool and one version for a report: a list of tools is an unknown key.
		"a list of tools": func(en map[string]any) {
			delete(en, "tool")
			en["tools"] = []any{map[string]any{"name": tool1, "version": ver1}}
		},
	} {
		t.Run(name, func(t *testing.T) {
			e := e
			e.t = t
			e.refusedRows(dsc(t, an, recvA, "report.signed", repWith(f)), workflow.ErrInvalid)
		})
	}
	// The same case, with both given, is accepted: the refusals above are about the tool and the version only.
	e.mustApply(dsc(t, an, recvA, "report.signed", repWith(func(map[string]any) {})))
}

// ---------- bad data: refused, no block, no row ----------

func TestApply_ReportWithBadDataIsInvalidAndSavesNothing_FR_WF_06(t *testing.T) {
	e := newEnv(t)
	e.verified(recvA, an, an)
	good := func() map[string]any { return goodReport("M-1", "M-2") }
	entries := func(d map[string]any) []any { return d["reports"].([]any) }
	entry := func(d map[string]any, i int) map[string]any { return entries(d)[i].(map[string]any) }
	cases := map[string]map[string]any{
		"no reports key":   func() map[string]any { d := good(); delete(d, "reports"); return d }(),
		"unknown key":      func() map[string]any { d := good(); d["findings"] = "none"; return d }(),
		"upload key":       func() map[string]any { d := good(); d["upload"] = true; return d }(),
		"reports is a map": func() map[string]any { d := good(); d["reports"] = map[string]any{}; return d }(),
		"empty reports":    map[string]any{"items": []any{"M-1"}, "reports": []any{}},
		"mark twice in items": func() map[string]any {
			d := good()
			d["items"] = []any{"M-1", "M-1"}
			return d
		}(),
		"blank mark": func() map[string]any { return repWith(func(en map[string]any) { en["mark"] = " " }) }(),
		"no entry for the second item": func() map[string]any {
			d := good()
			d["reports"] = entries(d)[:1]
			return d
		}(),
		"an entry for a mark not in items": func() map[string]any {
			d := goodReport("M-1")
			d["reports"] = append(entries(d), repEntry("M-2", tool2, ver2))
			return d
		}(),
		"mark twice in reports": func() map[string]any {
			d := good()
			entry(d, 1)["mark"] = "M-1"
			return d
		}(),
		"entry has an unknown key": repWith(func(en map[string]any) { en["summary"] = "ok" }),
		"entry has no mark":        repWith(func(en map[string]any) { delete(en, "mark") }),
		"entry has no report":      repWith(func(en map[string]any) { delete(en, "report") }),
		"entry has no log":         repWith(func(en map[string]any) { delete(en, "log") }),
		"report is a bare string":  repWith(func(en map[string]any) { en["report"] = repSHA1 }),
		"log is a bare string":     repWith(func(en map[string]any) { en["log"] = logSHA1 }),
		"report has no alg":        repWith(func(en map[string]any) { en["report"] = map[string]any{"sha256": repSHA1} }),
		"log has no alg":           repWith(func(en map[string]any) { en["log"] = map[string]any{"sha256": logSHA1} }),
		"report has no sha256":     repWith(func(en map[string]any) { en["report"] = map[string]any{"alg": "SHA-256"} }),
		"report with another alg": repWith(func(en map[string]any) {
			en["report"] = map[string]any{"alg": "SHA-512", "sha256": repSHA1}
		}),
		"log with another alg": repWith(func(en map[string]any) {
			en["log"] = map[string]any{"alg": "MD5", "sha256": logSHA1}
		}),
		"alg in lower case": repWith(func(en map[string]any) {
			en["report"] = map[string]any{"alg": "sha-256", "sha256": repSHA1}
		}),
		"report in upper case hex": repWith(func(en map[string]any) { en["report"] = hashOf(strings.ToUpper(repSHA1)) }),
		"log with a short hash":    repWith(func(en map[string]any) { en["log"] = hashOf(logSHA1[:62]) }),
		"log is not hex":           repWith(func(en map[string]any) { en["log"] = hashOf(strings.Repeat("z", 64)) }),
		"report has an unknown key": repWith(func(en map[string]any) {
			en["report"] = map[string]any{"alg": "SHA-256", "sha256": repSHA1, "name": "r.pdf"}
		}),
	}
	for name, data := range cases {
		t.Run(name, func(t *testing.T) {
			e := e
			e.t = t
			e.refusedRows(dsc(t, an, recvA, "report.signed", data), workflow.ErrInvalid)
		})
	}
}

// A block that names no item cannot be placed in a state, so the state machine refuses it before the data is read.
func TestApply_ReportThatNamesNoItemIsRefused_FR_WF_06(t *testing.T) {
	e := newEnv(t)
	e.verified(recvA, an, an)
	e.refusedRows(dsc(t, an, recvA, "report.signed", map[string]any{"items": []any{}, "reports": []any{}}), workflow.ErrUnknownItem)
	e.refusedRows(dsc(t, an, recvA, "report.signed", map[string]any{"reports": []any{}}), workflow.ErrUnknownItem)
}

func TestApply_ReportOrLogThatIsNotAStoredFileIsRefusedAndSavesNothing_FR_WF_06(t *testing.T) {
	e := newEnv(t)
	e.verified(recvA, an, an)
	for name, f := range map[string]func(en map[string]any){
		"report not stored": func(en map[string]any) { en["report"] = hashOf(photoAbsent) },
		"log not stored":    func(en map[string]any) { en["log"] = hashOf(photoAbsent) },
		"neither stored": func(en map[string]any) {
			en["report"], en["log"] = hashOf(photoAbsent), hashOf(strings.Repeat("2", 64))
		},
	} {
		t.Run(name, func(t *testing.T) {
			e := e
			e.t = t
			e.refusedRows(dsc(t, an, recvA, "report.signed", repWith(f)), workflow.ErrInvalid)
		})
	}
	// The second item's log is not stored: the block is all-or-nothing, so the first item's report is not saved either.
	d := goodReport("M-1", "M-2")
	d["reports"].([]any)[1].(map[string]any)["log"] = hashOf(photoAbsent)
	e.refusedRows(dsc(t, an, recvA, "report.signed", d), workflow.ErrInvalid)
	if r := e.itemRow(recvA, "M-1"); r.status != "verified" {
		t.Fatalf("M-1 = %+v after a refused block", r)
	}
}

func TestApply_ReportFilesTheStoreHoldsAreAccepted_FR_WF_06(t *testing.T) {
	// Any stored file may be named; here the photographs of the fixture stand in for a report and a log.
	e := newEnv(t)
	e.verified(recvA, an, an)
	e.mustApply(dsc(t, an, recvA, "report.signed", repWith(func(en map[string]any) {
		en["report"], en["log"] = hashOf(photoABC), hashOf(photoABCDBC)
	})))
}

// ---------- who ----------

func TestApply_OnlyTheAnalystAssignedToTheItemMaySignItsReport_FR_WF_06(t *testing.T) {
	e := newEnv(t)
	e.verified(recvA, an, an2) // M-1 is an's, M-2 is an2's
	t.Run("another analyst signs the report of M-1", func(t *testing.T) {
		e := e
		e.t = t
		e.refusedRows(dsc(t, an2, recvA, "report.signed", goodReport("M-1")), workflow.ErrNotAssigned)
	})
	t.Run("the analyst signs the report of the other analyst's item", func(t *testing.T) {
		e := e
		e.t = t
		e.refusedRows(dsc(t, an, recvA, "report.signed", goodReport("M-2")), workflow.ErrNotAssigned)
	})
	t.Run("one block names an item of each: nothing is saved", func(t *testing.T) {
		e := e
		e.t = t
		e.refusedRows(dsc(t, an, recvA, "report.signed", goodReport("M-1", "M-2")), workflow.ErrNotAssigned)
	})
	for name, a := range map[string]actor{"team lead": tl, "lab manager": lm, "investigating officer": io,
		"super admin": sa, "auditor": au} {
		if a.Role == auth.Analyst {
			t.Fatal("test setup")
		}
		t.Run(name, func(t *testing.T) {
			e := e
			e.t = t
			e.refusedRows(dsc(t, a, recvA, "report.signed", goodReport("M-1")), workflow.ErrRole)
		})
	}
	// Each analyst can sign the report of their own item.
	e.mustApply(dsc(t, an, recvA, "report.signed", goodReport("M-1")))
	e.mustApply(dsc(t, an2, recvA, "report.signed", goodReport("M-2")))
}

// The analyst of an item is the one the ledger names. items.analyst is a working copy: changing it changes nobody's right.
func TestApply_TheAssignedAnalystOfAReportIsReadFromTheLedgerNotTheWorkingTable_FR_WF_06(t *testing.T) {
	e := newEnv(t)
	e.verified(recvA, an, an)
	for _, set := range []string{`'u-an2'`, `NULL`} {
		if _, err := e.super.Exec(`UPDATE items SET analyst = `+set+` WHERE case_ref = $1 AND mark = 'M-1'`, recvA); err != nil {
			t.Fatal(err)
		}
		e.refused(dsc(t, an2, recvA, "report.signed", goodReport("M-1")), workflow.ErrNotAssigned)
	}
	e.refusedRows(dsc(t, an, recvA, "report.signed", goodReport("M-1")), workflow.ErrCheckFailed)
	if _, err := e.super.Exec(`UPDATE items SET analyst = $2 WHERE case_ref = $1 AND mark = 'M-1'`, recvA, an.ID); err != nil {
		t.Fatal(err)
	}
	e.mustApply(dsc(t, an, recvA, "report.signed", goodReport("M-1"))) // the ledger says an
	if r := e.itemRow(recvA, "M-1"); r.status != "reported" {
		t.Fatalf("M-1 = %+v", r)
	}
}

// ---------- only a verified item ----------

func TestApply_ReportIsOutOfOrderForAnItemThatIsNotVerified_FR_WF_06(t *testing.T) {
	e := newEnv(t)
	e.ready(recvA, an, an) // M-1 and M-2 assigned
	e.storeReportFiles()
	run := func(name string, s ledger.Signed, want error) {
		t.Run(name, func(t *testing.T) {
			e := e
			e.t = t
			e.refusedRows(s, want)
		})
	}
	run("assigned", dsc(t, an, recvA, "report.signed", goodReport("M-1")), workflow.ErrOutOfOrder)

	e.mustApply(dsc(t, an, recvA, "items.received", recvData(false, devEntry("M-1")))) // the case is in examination
	run("an item that is not in the case", dsc(t, an, recvA, "report.signed",
		reportData(repEntry("M-9", tool1, ver1))), workflow.ErrUnknownItem)
	run("received, not yet imaged", dsc(t, an, recvA, "report.signed", goodReport("M-1")), workflow.ErrOutOfOrder)
	e.mustApply(dsc(t, an, recvA, "item.imaged", imagedData("M-1", photoABC, photoABC)))
	e.mustApply(dsc(t, an, recvA, "item.mismatch", mismatchData(fileMis("M-2", photoABC))))
	run("mismatch", dsc(t, an, recvA, "report.signed", goodReport("M-2")), workflow.ErrOutOfOrder)
	run("one of two items is not verified", dsc(t, an, recvA, "report.signed", goodReport("M-1", "M-2")), workflow.ErrOutOfOrder)
	e.mustApply(dsc(t, lm, recvA, "item.not_examined", notExaminedData(neReason("M-2", neWhy))))
	run("not examined", dsc(t, an, recvA, "report.signed", goodReport("M-2")), workflow.ErrOutOfOrder)

	e.mustApply(dsc(t, an, recvA, "report.signed", goodReport("M-1")))
	run("reported already", dsc(t, an, recvA, "report.signed", goodReport("M-1")), workflow.ErrOutOfOrder)
}

func TestApply_ReportBeforeAcceptanceOrOnASubmittedCaseIsOutOfOrder_FR_WF_06(t *testing.T) {
	e := newEnv(t)
	e.storeReportFiles()
	e.registerReal(caseP, "urgent") // submitted
	e.refusedRows(dsc(t, an, caseP, "report.signed", goodReport("M-1")), workflow.ErrOutOfOrder)
	e.accept(caseP, "urgent") // accepted, nothing assigned
	e.refusedRows(dsc(t, an, caseP, "report.signed", goodReport("M-1")), workflow.ErrOutOfOrder)
}

// ---------- the order of the checks ----------

func TestApply_ReportChecksRunInTheDocumentedOrder_FR_WF_06(t *testing.T) {
	e := newEnv(t)
	e.verified(recvA, an, an)
	noTool := repWith(func(en map[string]any) { delete(en, "tool") })
	notStored := repWith(func(en map[string]any) { en["report"] = hashOf(photoAbsent) })

	// Role before data.
	e.refusedRows(dsc(t, tl, recvA, "report.signed", noTool), workflow.ErrRole)
	// Shape before the analyst: another analyst with bad data gets the data error.
	e.refusedRows(dsc(t, an2, recvA, "report.signed", noTool), workflow.ErrInvalid)
	// The analyst before the stored files.
	e.refusedRows(dsc(t, an2, recvA, "report.signed", notStored), workflow.ErrNotAssigned)
	// The stored files after the analyst: the right analyst gets the data error.
	e.refusedRows(dsc(t, an, recvA, "report.signed", notStored), workflow.ErrInvalid)
}

func TestApply_ReportStateIsCheckedBeforeTheData_FR_WF_06(t *testing.T) {
	e := newEnv(t)
	e.ready(recvA, an, an) // assigned, not verified
	e.storeReportFiles()
	e.refusedRows(dsc(t, an, recvA, "report.signed", repWith(func(en map[string]any) { delete(en, "tool") })), workflow.ErrOutOfOrder)
}

// ---------- the signature and the kind ----------

func TestApply_ReportNeedsTheAnalystsOwnDSCSignatureOverTheBlock_FR_WF_09(t *testing.T) {
	e := newEnv(t)
	e.verified(recvA, an, an)
	t.Run("session block", func(t *testing.T) {
		e := e
		e.t = t
		e.refusedRows(sess(t, an, recvA, "report.signed", goodReport("M-1")), workflow.ErrWrongKind)
	})
	t.Run("signature over other content", func(t *testing.T) {
		e := e
		e.t = t
		s := dsc(t, an, recvA, "report.signed", goodReport("M-1"))
		other := content(t, an, recvA, "report.signed", goodReport("M-1", "M-2"))
		s.Signatures = []ledger.Signature{sign(t, an.Cert, an.ID, other)}
		e.refusedRows(s, nil)
	})
	t.Run("another officer's key under the analyst's name", func(t *testing.T) {
		e := e
		e.t = t
		s := dsc(t, an, recvA, "report.signed", goodReport("M-1"))
		s.Signatures = []ledger.Signature{sign(t, an2.Cert, an.ID, s.Content)}
		e.refusedRows(s, nil)
	})
	t.Run("a changed tool after signing", func(t *testing.T) {
		e := e
		e.t = t
		s := dsc(t, an, recvA, "report.signed", goodReport("M-1"))
		forged := content(t, an, recvA, "report.signed", repWith(func(en map[string]any) { en["tool"] = "Another tool" }))
		s.Content = forged // the signature was made over the first content
		e.refusedRows(s, nil)
	})
}

// ---------- rebuild ----------

func TestRebuild_GivesTheSameRowsAsTheLiveReports_FR_LED_04(t *testing.T) {
	e := newEnv(t)
	e.verified(recvA, an, an2)
	e.verified(recvB, an, an)
	e.mustApply(dsc(t, an, recvA, "report.signed", goodReport("M-1")))
	e.mustApply(dsc(t, an2, recvA, "report.signed", goodReport("M-2")))
	e.mustApply(dsc(t, an, recvB, "report.signed", goodReport("M-1"))) // B: only M-1 reported
	live := e.dump()
	// Without this the comparison would prove nothing.
	if r := e.itemRow(recvA, "M-2"); r.status != "reported" {
		t.Fatalf("live rows do not hold the reports: %+v", r)
	}
	if r := e.caseRow(recvA); r.status != "tech_review" {
		t.Fatalf("case A = %+v", r)
	}
	if r := e.itemRow(recvB, "M-2"); r.status != "verified" {
		t.Fatalf("live rows of case B: %+v", r)
	}
	e.dropRows()
	if err := e.rebuild(); err != nil {
		t.Fatalf("Rebuild: %v", err)
	}
	if got := e.dump(); !reflect.DeepEqual(got, live) {
		t.Fatalf("rebuilt rows differ from the live rows\nlive:    %v\nrebuilt: %v", live, got)
	}
}

// The analyst is judged as at the block: deactivated later, a report that was valid stays valid.
func TestRebuild_AcceptsAReportByAnAnalystDeactivatedLater_FR_LED_04(t *testing.T) {
	e := newEnv(t)
	e.verified(recvA, an, an2)
	e.mustApply(dsc(t, an2, recvA, "report.signed", goodReport("M-2")))
	e.deactivate(an2, "Analyst Two")
	live := e.dump()
	if r := e.itemRow(recvA, "M-2"); r.status != "reported" {
		t.Fatalf("live rows do not hold the report: %+v", r)
	}
	e.dropRows()
	if err := e.rebuild(); err != nil {
		t.Fatalf("Rebuild refused a report made while the analyst was active: %v", err)
	}
	if got := e.dump(); !reflect.DeepEqual(got, live) {
		t.Fatalf("rebuilt rows differ from the live rows\nlive:    %v\nrebuilt: %v", live, got)
	}
}

func TestRebuild_RefusesAReportByAnAnalystWhoWasNotTheItemsAnalystAtTheBlock_FR_LED_04(t *testing.T) {
	e := newEnv(t)
	e.verified(recvA, an, an)
	e.seedAssigned(dsc(t, an2, recvA, "report.signed", goodReport("M-1")))
	e.refusedRebuild("a report by an analyst the item was not assigned to")
}

func TestRebuild_RefusesAReportWithoutToolOrVersionOrWithFilesNotStored_FR_LED_04(t *testing.T) {
	for name, data := range map[string]map[string]any{
		"no tool":           repWith(func(en map[string]any) { delete(en, "tool") }),
		"blank version":     repWith(func(en map[string]any) { en["tool_version"] = " " }),
		"report not stored": repWith(func(en map[string]any) { en["report"] = hashOf(photoAbsent) }),
		"log not stored":    repWith(func(en map[string]any) { en["log"] = hashOf(photoAbsent) }),
		"another alg":       repWith(func(en map[string]any) { en["log"] = map[string]any{"alg": "SHA-512", "sha256": logSHA1} }),
		"unknown key":       repWith(func(en map[string]any) { en["summary"] = "ok" }),
	} {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t)
			e.verified(recvA, an, an)
			e.seedAssigned(dsc(t, an, recvA, "report.signed", data))
			e.refusedRebuild("a report with " + name)
		})
	}
}

func TestRebuild_RefusesAReportWithAWrongSignatureOrAsASessionBlockOrByTheWrongRole_FR_LED_04(t *testing.T) {
	t.Run("wrong signature", func(t *testing.T) {
		e := newEnv(t)
		e.verified(recvA, an, an)
		s := dsc(t, an, recvA, "report.signed", goodReport("M-1"))
		s.Signatures = []ledger.Signature{sign(t, an2.Cert, an.ID, s.Content)} // the analyst's name, another key
		e.seedAssigned(s)
		e.refusedRebuild("a report with a wrong signature")
	})
	t.Run("session block", func(t *testing.T) {
		e := newEnv(t)
		e.verified(recvA, an, an)
		e.seedAssigned(sess(t, an, recvA, "report.signed", goodReport("M-1")))
		e.refusedRebuild("a report saved as a session block")
	})
	t.Run("wrong role", func(t *testing.T) {
		e := newEnv(t)
		e.verified(recvA, an, an)
		e.seedAssigned(dsc(t, tl, recvA, "report.signed", goodReport("M-1")))
		e.refusedRebuild("a report by a team lead")
	})
}

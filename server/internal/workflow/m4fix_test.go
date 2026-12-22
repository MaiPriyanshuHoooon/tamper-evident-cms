package workflow_test

// Tests of the fixes of the M4 code review and security audit (docs/08-reviews/M4-workflow.md, B1-B5, N1-N6, S1-S11) and
// decision D-29 (REVIEW.md). New names: workflow.ErrNotBuilt, workflow.ErrStale (and ledger.ErrTooLarge, in package ledger).

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/cases"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/workflow"
)

// ---------- helpers ----------

func comment(text string) map[string]any { return map[string]any{"text": text} }

func download(entries ...map[string]any) map[string]any { return releaseData(entries...) }

// seedChain puts a registration (M-1, M-2) and then one block for each name, unchecked, so that the case is in a chosen state.
// Every item action names both items.
func (e env) seedChain(ref string, names ...string) {
	e.t.Helper()
	e.register(ref, "M-1", "M-2")
	for _, n := range names {
		e.seedAssigned(dsc(e.t, lm, ref, n, itemsData("M-1", "M-2")))
	}
}

// chainFor is the shortest chain after which the action is in order.
func chainFor(action string) []string {
	assigned := []string{"case.accepted", "items.assigned"}
	received := append(slices.Clone(assigned), "items.received")
	verified := append(slices.Clone(received), "item.imaged")
	reported := append(slices.Clone(verified), "report.signed")
	final := append(slices.Clone(reported), "review.approved")
	released := append(slices.Clone(final), "report.released")
	switch action {
	case "case.resubmitted":
		return []string{"case.rejected"}
	case "items.assigned":
		return []string{"case.accepted"}
	case "item.reassigned", "items.received", "item.mismatch":
		return assigned
	case "item.imaged", "secret.revealed":
		return received
	case "item.not_examined":
		return append(slices.Clone(assigned), "item.mismatch")
	case "report.signed":
		return verified
	case "review.approved", "review.returned":
		return reported
	case "report.released", "final.returned":
		return final
	case "report.downloaded", "item.reseal_assigned", "items.resealed", "item.kept":
		return released
	case "items.returned":
		return append(slices.Clone(released), "items.resealed")
	}
	return nil // case.rejected, case.accepted, case.io_changed, comment.added, record.corrected: submitted
}

// blockOfKind is a block of the right kind for the action, by actor a.
func blockOfKind(t testing.TB, a actor, ref, action string, data map[string]any) ledger.Signed {
	t.Helper()
	k, err := workflow.KindOf(action)
	if err != nil {
		t.Fatal(err)
	}
	if k == workflow.Session {
		return sess(t, a, ref, action, data)
	}
	if action == "case.io_changed" {
		return jointly(t, ref, action, data, a, io)
	}
	return dsc(t, a, ref, action, data)
}

func contentAt(t testing.TB, a actor, ref, action string, data map[string]any, at time.Time) []byte {
	t.Helper()
	id, err := ledger.NewID()
	if err != nil {
		t.Fatal(err)
	}
	c, err := ledger.Content{Action: action, Actor: a.ID, Case: ref, Data: data, ID: id, Role: string(a.Role), Time: at}.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func dscAt(t testing.TB, a actor, ref, action string, data map[string]any, at time.Time) ledger.Signed {
	t.Helper()
	c := contentAt(t, a, ref, action, data, at)
	return ledger.Signed{Content: c, Signatures: []ledger.Signature{sign(t, a.Cert, a.ID, c)}}
}

func (e env) applyAt(s ledger.Signed, savedAt time.Time) (ledger.Block, error) {
	return workflow.Apply(e.ctx, e.app, s, savedAt, pki().pool, e.lists)
}

func (e env) mustApplyAt(s ledger.Signed, savedAt time.Time) {
	e.t.Helper()
	if _, err := e.applyAt(s, savedAt); err != nil {
		e.t.Fatalf("Apply at %s: %v", savedAt, err)
	}
}

func (e env) staleAt(s ledger.Signed, savedAt time.Time) {
	e.t.Helper()
	n, rows := e.countBlocks(), e.dump()
	if _, err := e.applyAt(s, savedAt); !errors.Is(err, workflow.ErrStale) {
		e.t.Fatalf("Apply at %s: err = %v, want ErrStale", savedAt, err)
	}
	if e.countBlocks() != n || !reflect.DeepEqual(e.dump(), rows) {
		e.t.Fatal("a stale block was saved or changed rows")
	}
}

// seedAt is seedAssigned with a chosen time of saving.
func (e env) seedAt(s ledger.Signed, savedAt time.Time) {
	e.t.Helper()
	if _, err := ledger.AppendChecked(e.ctx, e.app, s, savedAt,
		func(context.Context, *sql.Tx, ledger.Block) error { return nil }); err != nil {
		e.t.Fatalf("seed block: %v", err)
	}
}

// rebuildsAsLive drops the working rows and expects Rebuild to give the same ones.
func (e env) rebuildsAsLive() {
	e.t.Helper()
	live := e.dump()
	e.dropRows()
	if err := e.rebuild(); err != nil {
		e.t.Fatalf("Rebuild: %v", err)
	}
	if got := e.dump(); !reflect.DeepEqual(got, live) {
		e.t.Fatalf("rebuilt rows differ from the live rows\nlive:    %v\nrebuilt: %v", live, got)
	}
}

// ---------- 1. deny by default (B2, S1) ----------

func TestCheckRole_SuperAdminAuditorAndUnlistedRolesRefusedForEveryAction_FR_AUTH_03(t *testing.T) {
	for _, name := range workflow.Actions() {
		for _, r := range []auth.Role{auth.SuperAdmin, auth.Auditor, auth.Role("clerk"), auth.Role("")} {
			if err := workflow.CheckRole(name, r); !errors.Is(err, workflow.ErrRole) {
				t.Errorf("%s for %q: err = %v, want ErrRole", name, r, err)
			}
		}
	}
}

func TestApply_SuperAdminAndAuditorRefusedForEveryActionThatIsInOrder_FR_AUTH_03(t *testing.T) {
	e := newEnv(t)
	for i, name := range workflow.Actions() {
		if name == "case.registered" {
			continue // never written by Apply (ErrUnknownAction); cases.Register refuses other roles
		}
		ref := fmt.Sprintf("%d/2026", 600+i)
		e.seedChain(ref, chainFor(name)...)
		data := itemsData("M-1")
		if name == "comment.added" {
			data = comment("note")
		}
		for _, a := range []actor{sa, au} {
			before := e.countBlocks()
			_, err := e.apply(blockOfKind(t, a, ref, name, data))
			if !errors.Is(err, workflow.ErrRole) {
				t.Errorf("%s by %s: err = %v, want ErrRole", name, a.Role, err)
			}
			if after := e.countBlocks(); after != before {
				t.Errorf("%s by %s saved a block", name, a.Role)
			}
		}
	}
}

// ---------- 2. actions that are not built (B2, B3, B4) ----------

func TestApply_ActionsThatAreNotBuiltAreRefusedAndSaveNothing_FR_WF_01(t *testing.T) {
	e := newEnv(t)
	for i, c := range []struct {
		action string
		data   map[string]any
		by     []actor
	}{
		{"case.resubmitted", map[string]any{}, []actor{io}},
		{"item.reassigned", itemsData("M-1"), []actor{tl, an}},
		{"record.corrected", map[string]any{}, []actor{io, lm, tl, an}},
		{"secret.revealed", itemsData("M-1"), []actor{an}},
	} {
		ref := fmt.Sprintf("%d/2026", 700+i)
		e.seedChain(ref, chainFor(c.action)...)
		for _, a := range c.by {
			before := e.countBlocks()
			_, err := e.apply(dsc(t, a, ref, c.action, c.data))
			if !errors.Is(err, workflow.ErrNotBuilt) {
				t.Errorf("%s by %s: err = %v, want ErrNotBuilt", c.action, a.Role, err)
			}
			if after := e.countBlocks(); after != before {
				t.Errorf("%s by %s saved a block", c.action, a.Role)
			}
		}
	}
}

func TestRebuild_RefusesStoredBlocksOfActionsThatAreNotBuilt_FR_LED_04(t *testing.T) {
	for _, c := range []struct {
		action string
		setup  func(e env)
		by     actor
		data   map[string]any
	}{
		{"case.resubmitted", func(e env) {
			e.registerReal(recvA, "urgent")
			e.mustApply(dsc(e.t, lm, recvA, "case.rejected", rejectData()))
		}, io, map[string]any{}},
		{"item.reassigned", func(e env) {
			e.acceptedCase(recvA)
			e.mustApply(dsc(e.t, tl, recvA, "items.assigned", assignData("M-1", an.ID, "M-2", an.ID)))
		}, tl, itemsData("M-1")},
		{"record.corrected", func(e env) { e.registerReal(recvA, "urgent") }, io, map[string]any{}},
		{"secret.revealed", func(e env) {
			e.ready(recvA, an, an)
			e.mustApply(dsc(e.t, an, recvA, "items.received", recvData(false, devEntry("M-1"))))
		}, an, itemsData("M-1")},
	} {
		t.Run(c.action, func(t *testing.T) {
			e := newEnv(t)
			c.setup(e)
			e.rebuildsAsLive() // the control: without the seeded block the ledger rebuilds
			e.seedAssigned(dsc(t, c.by, recvA, c.action, c.data))
			e.refusedRebuildIs(workflow.ErrNotBuilt, c.action)
		})
	}
}

// ---------- 3. comments (B2, S1) ----------

func TestApply_CommentIsForTheFourCaseRolesOfThatCase_FR_WF_09(t *testing.T) {
	e := newEnv(t)
	e.addUser(io2, "Second IO")
	e.acceptedCase(recvA)
	say := func(a actor) ledger.Signed { return sess(t, a, recvA, "comment.added", comment("note")) }

	e.refusedRows(say(an), workflow.ErrNotAssigned) // nobody is assigned yet
	e.refusedRows(say(io2), workflow.ErrNotIO)
	for _, a := range []actor{sa, au} {
		e.refusedRows(say(a), workflow.ErrRole)
	}
	e.mustApply(say(io))
	e.mustApply(say(lm))
	e.mustApply(say(tl))
	e.mustApply(dsc(t, tl, recvA, "items.assigned", assignData("M-1", an.ID, "M-2", an.ID)))
	e.mustApply(say(an))
	e.refusedRows(say(an2), workflow.ErrNotAssigned) // no item of this case
	// After a change of IO only the new IO comments.
	e.mustApply(ioChange(t, recvA, io2))
	e.refusedRows(say(io), workflow.ErrNotIO)
	e.mustApply(say(io2))
}

func TestApply_AnAnalystNamedForResealingMayComment_FR_WF_18(t *testing.T) {
	e := newEnv(t)
	e.addUser(an3, "Third Analyst")
	e.releasedDevices(recvA, an, an)
	s := sess(t, an3, recvA, "comment.added", comment("note"))
	e.refusedRows(s, workflow.ErrNotAssigned)
	e.mustApply(dsc(t, tl, recvA, "item.reseal_assigned", rsaData(an3.ID, "M-1")))
	e.mustApply(sess(t, an3, recvA, "comment.added", comment("note")))
}

func TestApply_CommentDataIsExactlyANonBlankText_FR_WF_09(t *testing.T) {
	e := newEnv(t)
	e.acceptedCase(recvA)
	for name, d := range map[string]map[string]any{
		"empty":         {},
		"blank text":    comment("  \t "),
		"empty text":    comment(""),
		"a number":      {"text": int64(5)},
		"extra key":     {"text": "x", "by": "y"},
		"another key":   {"comment": "x"},
		"a list":        {"text": []any{"x"}},
		"items as well": {"text": "x", "items": []any{"M-1"}},
	} {
		t.Run(name, func(t *testing.T) {
			e.t = t
			e.refusedRows(sess(t, io, recvA, "comment.added", d), workflow.ErrInvalid)
		})
	}
}

// ---------- 4. the download of the report (B2, S3) ----------

func TestApply_DownloadIsForTheCurrentIOAndListsWhatWasReleased_FR_WF_08(t *testing.T) {
	e := newEnv(t)
	e.addUser(io2, "Second IO")
	e.finalReviewReReported(recvA)
	e.mustApply(dsc(t, lm, recvA, "report.released", releaseData(relEntry("M-1", repSHA1v2), relEntry("M-2", repSHA2))))
	dl := func(a actor, d map[string]any) ledger.Signed { return sess(t, a, recvA, "report.downloaded", d) }
	good := download(relEntry("M-1", repSHA1v2), relEntry("M-2", repSHA2))

	e.refusedRows(dl(io2, good), workflow.ErrNotIO)
	e.refusedRows(dl(io, download(relEntry("M-1", repSHA1), relEntry("M-2", repSHA2))), workflow.ErrMismatch) // the older report
	e.refusedRows(dl(io, download(relEntry("M-1", repSHA1v2), relEntry("M-2", logSHA2))), workflow.ErrMismatch)
	for _, d := range []map[string]any{
		{}, {"items": []any{}},
		download(relEntry("M-1", repSHA1v2)), // M-2 is missing
		download(relEntry("M-1", repSHA1v2), relEntry("M-1", repSHA1v2)),
		download(relEntry("M-1", repSHA1v2), relEntry("M-9", repSHA2)),
		download(relEntry("M-1", repSHA1v2), relEntry("M-2", repSHA2), relEntry("M-3", repSHA2)),
		{"items": []any{"M-1", "M-2"}},
		{"items": good["items"], "note": "x"},
	} {
		e.refusedRows(dl(io, d), workflow.ErrInvalid)
	}
	e.mustApply(dl(io, good))
	e.mustApply(ioChange(t, recvA, io2))
	e.refusedRows(dl(io, good), workflow.ErrNotIO)
	e.mustApply(dl(io2, good))
	e.rebuildsAsLive()
}

func TestApply_DownloadListsAnItemNotExaminedWithItsMarker_FR_WF_08(t *testing.T) {
	e := newEnv(t)
	e.releasedNotExamined(recvA)
	e.refusedRows(sess(t, io, recvA, "report.downloaded", download(relEntry("M-1", repSHA1))), workflow.ErrInvalid)
	e.mustApply(sess(t, io, recvA, "report.downloaded", download(relEntry("M-1", repSHA1), relNotExamined("M-2"))))
}

// ---------- 5. Rebuild checks every case block (B2, S4) ----------

// acceptedActions is every action Apply accepts: how to reach it and one good block for it.
var acceptedActions = []struct {
	action string
	setup  func(e env)
	good   func(e env) ledger.Signed
}{
	{"case.rejected", func(e env) { e.registerReal(recvA, "urgent") },
		func(e env) ledger.Signed { return dsc(e.t, lm, recvA, "case.rejected", rejectData()) }},
	{"case.accepted", func(e env) { e.registerReal(recvA, "urgent") },
		func(e env) ledger.Signed { return dsc(e.t, lm, recvA, "case.accepted", acceptData("M-1", "M-2")) }},
	{"items.assigned", func(e env) { e.acceptedCase(recvA) },
		func(e env) ledger.Signed { return dsc(e.t, tl, recvA, "items.assigned", assignData("M-1", an.ID)) }},
	{"items.received", func(e env) { e.ready(recvA, an, an) },
		func(e env) ledger.Signed {
			return dsc(e.t, an, recvA, "items.received", recvData(false, devEntry("M-1")))
		}},
	{"item.imaged", func(e env) {
		e.ready(recvA, an, an)
		e.mustApply(dsc(e.t, an, recvA, "items.received", recvData(false, devEntry("M-1"))))
	}, func(e env) ledger.Signed {
		return dsc(e.t, an, recvA, "item.imaged", imagedData("M-1", photoABC, photoABC))
	}},
	{"item.mismatch", func(e env) { e.ready(recvA, an, an) },
		func(e env) ledger.Signed {
			return dsc(e.t, an, recvA, "item.mismatch", mismatchData(sealMis("M-1", "S-9999")))
		}},
	{"item.not_examined", func(e env) { e.bothMismatched(recvA) },
		func(e env) ledger.Signed {
			return dsc(e.t, lm, recvA, "item.not_examined", notExaminedData(neReason("M-2", neWhy)))
		}},
	{"report.signed", func(e env) { e.verified(recvA, an, an2) },
		func(e env) ledger.Signed { return dsc(e.t, an, recvA, "report.signed", goodReport("M-1")) }},
	{"review.approved", func(e env) { e.reported(recvA, an, an2) },
		func(e env) ledger.Signed { return dsc(e.t, tl, recvA, "review.approved", approveData()) }},
	{"review.returned", func(e env) { e.reported(recvA, an, an2) },
		func(e env) ledger.Signed {
			return dsc(e.t, tl, recvA, "review.returned", returnData(returnReason("M-1", retWhy1)))
		}},
	{"report.released", func(e env) { e.finalReview(recvA) },
		func(e env) ledger.Signed { return dsc(e.t, lm, recvA, "report.released", goodRelease()) }},
	{"final.returned", func(e env) { e.finalReview(recvA) },
		func(e env) ledger.Signed {
			return dsc(e.t, lm, recvA, "final.returned", returnData(returnReason("M-1", retWhy1)))
		}},
	{"report.downloaded", func(e env) { e.releasedFiles(recvA) },
		func(e env) ledger.Signed { return sess(e.t, io, recvA, "report.downloaded", goodRelease()) }},
	{"item.reseal_assigned", func(e env) { e.releasedDevices(recvA, an, an2) },
		func(e env) ledger.Signed {
			return dsc(e.t, tl, recvA, "item.reseal_assigned", rsaData(an2.ID, "M-1"))
		}},
	{"items.resealed", func(e env) { e.releasedDevices(recvA, an, an2) },
		func(e env) ledger.Signed { return dsc(e.t, an, recvA, "items.resealed", goodReseal1()) }},
	{"item.kept", func(e env) { e.releasedDevices(recvA, an, an2) },
		func(e env) ledger.Signed {
			return dsc(e.t, lm, recvA, "item.kept", keptData(neReason("M-1", keepWhy)))
		}},
	{"items.returned", func(e env) { e.resealedDevices(recvA) },
		func(e env) ledger.Signed { return dsc(e.t, io, recvA, "items.returned", goodReturn1()) }},
	{"case.io_changed", func(e env) {
		e.addUser(io2, "Second IO")
		e.releasedDevices(recvA, an, an2)
	}, func(e env) ledger.Signed { return ioChange(e.t, recvA, io2) }},
	{"comment.added", func(e env) { e.registerReal(recvA, "urgent") },
		func(e env) ledger.Signed { return sess(e.t, io, recvA, "comment.added", comment("note")) }},
}

func TestRebuild_RefusesAForgedBlockOfEveryActionApplyAccepts_FR_LED_04(t *testing.T) {
	for _, c := range acceptedActions {
		t.Run(c.action, func(t *testing.T) {
			e := newEnv(t)
			c.setup(e)
			e.rebuildsAsLive() // the control: without the forged block the ledger rebuilds
			s := c.good(e)
			want := cases.ErrRefused
			if len(s.Signatures) == 0 { // a session action: the wrong kind is a DSC signature instead of the session
				s = ledger.Signed{Content: s.Content, Signatures: []ledger.Signature{sign(t, io.Cert, io.ID, s.Content)}}
				want = workflow.ErrWrongKind
			} else {
				s.Signatures = slices.Clone(s.Signatures)
				s.Signatures[len(s.Signatures)-1].Sig = "AAAA"
			}
			e.seedAssigned(s)
			e.refusedRebuildIs(want, "a forged "+c.action)
		})
	}
}

func TestRebuild_RefusesBlocksThatApplyWouldRefuseForTheUncheckedActions_FR_LED_04(t *testing.T) {
	released := func(e env) {
		e.addUser(io2, "Second IO")
		e.releasedFiles(recvA)
	}
	registered := func(e env) {
		e.addUser(io2, "Second IO")
		e.registerReal(recvA, "urgent")
	}
	for _, c := range []struct {
		name  string
		setup func(e env)
		bad   func(e env) ledger.Signed
		want  error
	}{
		{"a comment by the super admin", registered, func(e env) ledger.Signed { return sess(e.t, sa, recvA, "comment.added", comment("x")) }, workflow.ErrRole},
		{"a comment with no text", registered, func(e env) ledger.Signed { return sess(e.t, io, recvA, "comment.added", map[string]any{}) }, workflow.ErrInvalid},
		{"a comment by another IO", registered, func(e env) ledger.Signed { return sess(e.t, io2, recvA, "comment.added", comment("x")) }, workflow.ErrNotIO},
		{"a comment by an unassigned analyst", registered, func(e env) ledger.Signed { return sess(e.t, an, recvA, "comment.added", comment("x")) }, workflow.ErrNotAssigned},
		{"a download by an analyst", released, func(e env) ledger.Signed { return sess(e.t, an, recvA, "report.downloaded", goodRelease()) }, workflow.ErrRole},
		{"a download by another IO", released, func(e env) ledger.Signed { return sess(e.t, io2, recvA, "report.downloaded", goodRelease()) }, workflow.ErrNotIO},
		{"a download of another fingerprint", released, func(e env) ledger.Signed {
			return sess(e.t, io, recvA, "report.downloaded", download(relEntry("M-1", logSHA1), relEntry("M-2", repSHA2)))
		}, workflow.ErrMismatch},
		{"a download that leaves an item out", released, func(e env) ledger.Signed {
			return sess(e.t, io, recvA, "report.downloaded", download(relEntry("M-1", repSHA1)))
		}, workflow.ErrInvalid},
		{"two signatures on a one-signer action", registered, func(e env) ledger.Signed {
			return jointly(e.t, recvA, "case.rejected", rejectData(), lm, io)
		}, workflow.ErrWrongKind},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := newEnv(t)
			c.setup(e)
			e.seedAssigned(c.bad(e))
			e.refusedRebuildIs(c.want, c.name)
		})
	}
}

// ---------- 6. old signatures (S5; SDS 3.6) ----------

func TestApply_SignedTimeBeforeTheLastBlockOfTheCaseIsStale_FR_WF_09(t *testing.T) {
	e := newEnv(t)
	e.registerReal(recvA, "urgent")
	e.registerReal(recvB, "urgent")
	m := time.Minute
	accept := func(ref string, at time.Time) ledger.Signed {
		return dscAt(t, lm, ref, "case.accepted", acceptData("M-1", "M-2"), at)
	}
	e.staleAt(accept(recvA, now.Add(-time.Second)), now.Add(m))
	// A session action too.
	c := contentAt(t, io, recvA, "comment.added", comment("x"), now.Add(-time.Second))
	e.staleAt(ledger.Signed{Content: c, Session: 7}, now.Add(m))
	// Equal to the saved time of the last block is accepted, and a later block of another case does not matter.
	e.mustApplyAt(accept(recvB, now), now.Add(10*m))
	e.mustApplyAt(accept(recvA, now), now.Add(m))
	e.rebuildsAsLive()
}

func TestApply_SignedTimeMoreThanElevenMinutesFromSavingIsStale_FR_WF_09(t *testing.T) {
	e := newEnv(t)
	for _, ref := range []string{recvA, recvB} {
		e.registerReal(ref, "urgent")
	}
	accept := func(ref string, at time.Time) ledger.Signed {
		return dscAt(t, lm, ref, "case.accepted", acceptData("M-1", "M-2"), at)
	}
	saved := now.Add(20 * time.Minute)
	limit := 11 * time.Minute
	e.staleAt(accept(recvA, saved.Add(-limit-time.Second)), saved)
	e.staleAt(accept(recvA, saved.Add(limit+time.Second)), saved)
	e.mustApplyAt(accept(recvA, saved.Add(-limit)), saved) // exactly 11 minutes before
	e.mustApplyAt(accept(recvB, saved.Add(limit)), saved)  // exactly 11 minutes after
	e.rebuildsAsLive()
}

func TestRebuild_RefusesAStaleSignedTime_FR_LED_04(t *testing.T) {
	for _, c := range []struct {
		name           string
		signed, saved  time.Duration // from now; the registration is saved at now
		earlierSavedAt time.Duration // when not zero, a comment saved then comes first
	}{
		{"before the last block of the case", 14 * time.Minute, 21 * time.Minute, 20 * time.Minute},
		{"eleven minutes and a second before saving", 9*time.Minute - time.Second, 20 * time.Minute, 0},
		{"eleven minutes and a second after saving", 31*time.Minute + time.Second, 20 * time.Minute, 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := newEnv(t)
			e.registerReal(recvA, "urgent")
			if c.earlierSavedAt != 0 {
				at := now.Add(c.earlierSavedAt)
				s := ledger.Signed{Content: contentAt(t, io, recvA, "comment.added", comment("x"), at), Session: 7}
				e.seedAt(s, at)
			}
			e.seedAt(dscAt(t, lm, recvA, "case.accepted", acceptData("M-1", "M-2"), now.Add(c.signed)), now.Add(c.saved))
			e.refusedRebuildIs(workflow.ErrStale, c.name)
		})
	}
}

// The held-approval attack: the Team Lead signs an approval, it is not sent; the item is returned and reported again with the
// same file; the old approval is then sent. Only its signed time tells that it is old.
func TestApply_AHeldApprovalIsRefusedAfterTheItemWasReturnedAndReportedAgain_FR_WF_07(t *testing.T) {
	for name, sameFile := range map[string]bool{"same report again": true, "a second version of the report": false} {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t)
			e.reported(recvA, an, an2)
			held := dsc(t, tl, recvA, "review.approved", approveData()) // signed now, not sent
			m := time.Minute
			e.mustApplyAt(dscAt(t, tl, recvA, "review.returned", returnData(returnReason("M-1", retWhy1)), now.Add(m)), now.Add(m))
			rep := goodReport("M-1")
			if !sameFile {
				e.storeReport1v2()
				en := repEntry("M-1", tool1, ver1)
				en["report"] = hashOf(repSHA1v2)
				rep = reportData(en)
			}
			e.mustApplyAt(dscAt(t, an, recvA, "report.signed", rep, now.Add(2*m)), now.Add(2*m))
			before := e.countBlocks()
			_, err := e.applyAt(held, now.Add(3*m))
			if sameFile && !errors.Is(err, workflow.ErrStale) {
				t.Fatalf("err = %v, want ErrStale", err)
			}
			if !errors.Is(err, workflow.ErrStale) && !errors.Is(err, workflow.ErrInvalid) {
				t.Fatalf("err = %v, want ErrStale or ErrInvalid", err)
			}
			if e.countBlocks() != before {
				t.Fatal("the held approval was saved")
			}
		})
	}
}

// ---------- 7. the approval names what it approves (S5) ----------

func TestApply_ApprovalListsEveryItemWithItsLatestReport_FR_WF_07(t *testing.T) {
	e := newEnv(t)
	e.reported(recvA, an, an2)
	e.mustApply(dsc(t, tl, recvA, "review.returned", returnData(returnReason("M-1", retWhy1))))
	e.storeReport1v2()
	en := repEntry("M-1", tool1, ver1)
	en["report"] = hashOf(repSHA1v2)
	e.mustApply(dsc(t, an, recvA, "report.signed", reportData(en)))
	for name, d := range map[string]map[string]any{
		"no data":            {},
		"no item":            releaseData(),
		"item missing":       releaseData(relEntry("M-1", repSHA1v2)),
		"extra item":         releaseData(relEntry("M-1", repSHA1v2), relEntry("M-2", repSHA2), relEntry("M-3", repSHA2)),
		"item twice":         releaseData(relEntry("M-1", repSHA1v2), relEntry("M-1", repSHA1v2)),
		"older report":       releaseData(relEntry("M-1", repSHA1), relEntry("M-2", repSHA2)),
		"not examined claim": releaseData(relEntry("M-1", repSHA1v2), relNotExamined("M-2")),
		"marks only":         {"items": []any{"M-1", "M-2"}},
		"unknown key":        {"items": releaseData(relEntry("M-1", repSHA1v2), relEntry("M-2", repSHA2))["items"], "note": "x"},
	} {
		t.Run(name, func(t *testing.T) {
			e.t = t
			e.refusedRows(dsc(t, tl, recvA, "review.approved", d), workflow.ErrInvalid)
		})
	}
	e.t = t
	good := releaseData(relEntry("M-2", repSHA2), relEntry("M-1", repSHA1v2)) // the order of entries is free
	e.applied(dsc(t, tl, recvA, "review.approved", good), good)
	e.rebuildsAsLive()
}

func TestRebuild_RefusesAnApprovalThatDoesNotNameTheReports_FR_LED_04(t *testing.T) {
	for name, d := range map[string]map[string]any{
		"no data":      {},
		"item missing": releaseData(relEntry("M-1", repSHA1)),
		"wrong report": releaseData(relEntry("M-1", logSHA1), relEntry("M-2", repSHA2)),
	} {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t)
			e.reported(recvA, an, an2)
			e.seedAssigned(dsc(t, tl, recvA, "review.approved", d))
			e.refusedRebuildIs(workflow.ErrInvalid, name)
		})
	}
}

// ---------- 8. assigning until release (B1, S8) ----------

func TestApply_AnItemCanBeAssignedAfterAnotherWasReceivedAndTheCaseFinishes_FR_WF_04(t *testing.T) {
	e := newEnv(t)
	e.storeEvidenceFile()
	e.registerRecv(recvA)
	e.storeReportFiles()
	e.accept(recvA, "urgent")
	e.mustApply(dsc(t, tl, recvA, "items.assigned", assignData("M-1", an.ID)))
	e.mustApply(dsc(t, an, recvA, "items.received", recvData(false, devEntry("M-1"))))
	b := e.mustApply(dsc(t, tl, recvA, "items.assigned", assignData("M-2", an2.ID)))
	e.wantItem(recvA, "M-2", "assigned", an2.ID, b.N)
	e.wantCase(recvA, "in_examination", b.N)
	e.mustApply(dsc(t, an, recvA, "item.imaged", imagedData("M-1", photoABC, photoABC)))
	e.mustApply(dsc(t, an, recvA, "report.signed", goodReport("M-1")))
	e.mustApply(dsc(t, an2, recvA, "items.received", recvData(true, fileEntry("M-2", fileSHA))))
	e.mustApply(dsc(t, an2, recvA, "report.signed", goodReport("M-2")))
	e.wantCaseState(recvA, workflow.CaseTechReview, workflow.ItemReported, workflow.ItemReported)
	e.rebuildsAsLive()
}

func TestApply_AnItemCanBeAssignedAfterTheOtherIsFinished_FR_WF_04(t *testing.T) {
	e := newEnv(t)
	e.storeEvidenceFile()
	e.registerRecv(recvA)
	e.storeReportFiles()
	e.accept(recvA, "urgent")
	e.mustApply(dsc(t, tl, recvA, "items.assigned", assignData("M-1", an.ID)))
	e.m1Reported(recvA)
	e.mustApply(dsc(t, tl, recvA, "items.assigned", assignData("M-2", an.ID)))
	e.wantCaseState(recvA, workflow.CaseInExamination, workflow.ItemReported, workflow.ItemAssigned)
}

// ---------- 9. "Not examined" after release (B5) ----------

func TestNext_AnItemNotExaminedIsResealedOrKeptAfterReleaseAndHoldsTheCaseOpen_FR_WF_14(t *testing.T) {
	ne, rep, res, k := workflow.ItemNotExamined, workflow.ItemReported, workflow.ItemResealed, workflow.ItemKept
	released, resealed, closed := workflow.CaseReleased, workflow.CaseResealed, workflow.CaseClosed
	for _, c := range []struct {
		name string
		from workflow.State
		act  workflow.Action
		want workflow.State
	}{
		{"reseal it first", st(released, two(rep, ne)), act("items.resealed", "M-2"), st(released, two(rep, res))},
		{"reseal it last", st(released, two(res, ne)), act("items.resealed", "M-2"), st(resealed, two(res, res))},
		{"keep it first", st(released, two(rep, ne)), act("item.kept", "M-2"), st(released, two(rep, k))},
		{"keep it last", st(released, two(k, ne)), act("item.kept", "M-2"), st(closed, two(k, k))},
		{"the other resealed: not yet resealed", st(released, two(rep, ne)), act("items.resealed", "M-1"), st(released, two(res, ne))},
		{"the other kept: not yet closed", st(released, two(rep, ne)), act("item.kept", "M-1"), st(released, two(k, ne))},
		{"name another analyst", st(released, two(rep, ne)), act("item.reseal_assigned", "M-2"), st(released, two(rep, ne))},
	} {
		t.Run(c.name, func(t *testing.T) {
			got, err := workflow.Next(c.from, c.act)
			if err != nil || !reflect.DeepEqual(got, c.want) {
				t.Fatalf("Next = %+v, %v; want %+v", got, err, c.want)
			}
		})
	}
	// Before release "Not examined" still counts as finished for the technical review.
	got, err := workflow.Next(st(workflow.CaseInExamination, two(ne, workflow.ItemVerified)), act("report.signed", "M-2"))
	if err != nil || got.Case != workflow.CaseTechReview {
		t.Fatalf("Next = %+v, %v; want technical review", got, err)
	}
}

// releasedDeviceNotExamined readies case ref (two devices) as released: M-1 reported by an; M-2 of an2 has a seal mismatch and
// is signed "Not examined".
func (e env) releasedDeviceNotExamined(ref string) {
	e.t.Helper()
	e.registerReal(ref, "urgent")
	e.accept(ref, "urgent")
	e.mustApply(dsc(e.t, tl, ref, "items.assigned", assignData("M-1", an.ID, "M-2", an2.ID)))
	e.m1Reported(ref)
	e.mustApply(dsc(e.t, an2, ref, "item.mismatch", mismatchData(sealMis("M-2", "S-9999"))))
	e.mustApply(dsc(e.t, lm, ref, "item.not_examined", notExaminedData(neReason("M-2", neWhy))))
	d := releaseData(relEntry("M-1", repSHA1), relNotExamined("M-2"))
	e.mustApply(dsc(e.t, tl, ref, "review.approved", d))
	e.mustApply(dsc(e.t, lm, ref, "report.released", d))
}

func TestApply_ADeviceNotExaminedIsResealedAndReturnedBeforeTheCaseCloses_FR_WF_14(t *testing.T) {
	e := newEnv(t)
	e.releasedDeviceNotExamined(recvA)
	e.mustApply(dsc(t, an, recvA, "items.resealed", goodReseal1()))
	e.wantCaseState(recvA, workflow.CaseReleased, workflow.ItemResealed, workflow.ItemNotExamined)
	e.refusedRows(dsc(t, io, recvA, "items.returned", goodReturn1()), workflow.ErrOutOfOrder)
	e.refusedRows(dsc(t, an, recvA, "items.resealed", goodReseal2()), workflow.ErrNotAssigned)
	b := e.mustApply(dsc(t, an2, recvA, "items.resealed", goodReseal2()))
	e.wantItem(recvA, "M-2", "resealed", an2.ID, b.N)
	e.wantCase(recvA, "resealed", b.N)
	e.mustApply(dsc(t, io, recvA, "items.returned", goodReturn1()))
	e.wantCaseState(recvA, workflow.CaseResealed, workflow.ItemReturned, workflow.ItemResealed)
	r := e.mustApply(dsc(t, io, recvA, "items.returned", goodReturn2()))
	e.wantCase(recvA, "closed", r.N)
	e.rebuildsAsLive()
}

func TestApply_AnotherAnalystMayBeNamedToResealADeviceNotExamined_FR_WF_18(t *testing.T) {
	e := newEnv(t)
	e.addUser(an3, "Third Analyst")
	e.releasedDeviceNotExamined(recvA)
	e.mustApply(dsc(t, tl, recvA, "item.reseal_assigned", rsaData(an3.ID, "M-2")))
	e.refusedRows(dsc(t, an2, recvA, "items.resealed", goodReseal2()), workflow.ErrNotAssigned)
	e.mustApply(dsc(t, an3, recvA, "items.resealed", goodReseal2()))
	e.wantCaseState(recvA, workflow.CaseReleased, workflow.ItemReported, workflow.ItemResealed)
}

func TestApply_AnItemNotExaminedMayBeKeptAndTheCaseClosesOnlyThen_FR_WF_14(t *testing.T) {
	e := newEnv(t)
	e.releasedDeviceNotExamined(recvA)
	b := e.mustApply(dsc(t, lm, recvA, "item.kept", keptData(neReason("M-1", keepWhy))))
	e.wantCase(recvA, "released", b.N)
	b = e.mustApply(dsc(t, lm, recvA, "item.kept", keptData(neReason("M-2", keepWhy))))
	e.wantItem(recvA, "M-2", "kept", an2.ID, b.N)
	e.wantCase(recvA, "closed", b.N)
	e.rebuildsAsLive()
}

func TestApply_AnUploadedFileNotExaminedCannotBeResealedOnlyKept_FR_WF_13(t *testing.T) {
	e := newEnv(t)
	e.releasedNotExamined(recvA)
	e.refusedRows(dsc(t, an, recvA, "items.resealed", goodReseal2()), workflow.ErrInvalid)
	b := e.mustApply(dsc(t, lm, recvA, "item.kept", keptData(neReason("M-2", keepWhy))))
	e.wantItem(recvA, "M-2", "kept", an.ID, b.N)
	e.wantCase(recvA, "released", b.N)
}

// ---------- 10. own work (S9; FR-WF-11) ----------

func TestApply_TheAnalystWhoSignedAMismatchMayNotSignNotExaminedForThatItem_FR_WF_11(t *testing.T) {
	e := newEnv(t)
	e.ready(recvA, an, an2)
	e.mustApply(dsc(t, an, recvA, "item.mismatch", mismatchData(sealMis("M-1", "S-9999"))))
	e.mustApply(dsc(t, an2, recvA, "item.mismatch", mismatchData(fileMis("M-2", photoABC))))
	anLM := e.promote(an, auth.LabManager, "Analyst")
	for _, d := range []map[string]any{
		notExaminedData(neReason("M-1", neWhy)),
		notExaminedData(neReason("M-2", neWhy), neReason("M-1", neWhy)),
	} {
		e.refusedRows(dsc(t, anLM, recvA, "item.not_examined", d), workflow.ErrSelfReview)
	}
	e.mustApply(dsc(t, anLM, recvA, "item.not_examined", notExaminedData(neReason("M-2", neWhy)))) // not his mismatch
	e.seedAssigned(dsc(t, anLM, recvA, "item.not_examined", notExaminedData(neReason("M-1", neWhy))))
	e.refusedRebuildIs(workflow.ErrSelfReview, "not examined by the analyst who signed the mismatch")
}

func TestApply_TheRegisteringIOMayNotAcceptOrRejectTheCase_FR_WF_11(t *testing.T) {
	e := newEnv(t)
	e.addUser(io2, "Second IO")
	e.registerReal(recvA, "urgent")
	if _, err := cases.Register(e.ctx, e.app, dsc(t, io2, recvB, "case.registered", regReal("urgent")), now, pki().pool, e.lists); err != nil {
		t.Fatal(err)
	}
	ioLM := e.promote(io, auth.LabManager, "Investigating Officer")
	e.refusedRows(dsc(t, ioLM, recvA, "case.accepted", acceptData("M-1", "M-2")), workflow.ErrSelfReview)
	e.refusedRows(dsc(t, ioLM, recvA, "case.rejected", rejectData()), workflow.ErrSelfReview)
	e.mustApply(dsc(t, ioLM, recvB, "case.accepted", acceptData("M-1", "M-2"))) // another officer's case
	e.seedAssigned(dsc(t, ioLM, recvA, "case.accepted", acceptData("M-1", "M-2")))
	e.refusedRebuildIs(workflow.ErrSelfReview, "an acceptance by the registering officer")
}

// A former IO and the current IO of a case may not take its technical review.
func TestApply_WhoeverIsOrWasTheIOMayNotTakeTheTechnicalReview_FR_WF_11(t *testing.T) {
	e := newEnv(t)
	e.addUser(io2, "Second IO")
	e.addUser(io3, "Third IO")
	e.reported(recvA, an, an2)
	e.mustApply(ioChange(t, recvA, io2))
	e.mustApply(ioChange(t, recvA, io3))
	for name, who := range map[string]actor{"registered it": io, "was its IO": io2, "is its IO": io3} {
		tlx := e.promote(who, auth.TeamLead, name)
		e.refusedRows(dsc(t, tlx, recvA, "review.approved", approveData()), workflow.ErrSelfReview)
		e.refusedRows(dsc(t, tlx, recvA, "review.returned", returnData(returnReason("M-1", retWhy1))), workflow.ErrSelfReview)
	}
	e.mustApply(dsc(t, tl, recvA, "review.approved", approveData()))
}

func TestApply_WhoeverIsOrWasTheIOMayNotTakeTheFinalReview_FR_WF_11(t *testing.T) {
	e := newEnv(t)
	e.addUser(io2, "Second IO")
	e.finalReview(recvA)
	e.mustApply(ioChange(t, recvA, io2))
	for name, who := range map[string]actor{"registered it": io, "is its IO": io2} {
		lmx := e.promote(who, auth.LabManager, name)
		e.refusedRows(dsc(t, lmx, recvA, "final.returned", returnData(returnReason("M-1", retWhy1))), workflow.ErrSelfReview)
		e.refusedRows(dsc(t, lmx, recvA, "report.released", goodRelease()), workflow.ErrSelfReview)
	}
	e.mustApply(dsc(t, lm, recvA, "report.released", goodRelease()))
}

// ---------- 11. seal numbers at re-seal (N6, S10) ----------

func TestApply_ResealRefusesASealNumberWithOtherCharacters_FR_WF_13(t *testing.T) {
	e := newEnv(t)
	e.releasedDevices(recvA, an, an2)
	for _, seal := range []string{"S 2001", " S-2001", "S-2001 ", "S 1001", "S#2001", "S:2001", `S\2001`, "S,2001", "S(2001)"} {
		e.refusedRows(dsc(t, an, recvA, "items.resealed", resealData(resealEntry("M-1", seal, photoABCDBC, photoABC))), workflow.ErrInvalid)
	}
	e.mustApply(dsc(t, an, recvA, "items.resealed", resealData(resealEntry("M-1", "ab/20.0_1-z", photoABCDBC, photoABC))))
}

func TestApply_ResealSealNumberIsNewWithoutRegardToLetterCaseAndUsedOnce_FR_WF_13(t *testing.T) {
	e := newEnv(t)
	d := regReal("urgent")
	d["items"].([]any)[1].(map[string]any)["seal_no"] = "S-3003"
	if _, err := cases.Register(e.ctx, e.app, dsc(t, io, recvA, "case.registered", d), now, pki().pool, e.lists); err != nil {
		t.Fatal(err)
	}
	e.accept(recvA, "urgent")
	e.mustApply(dsc(t, tl, recvA, "items.assigned", assignData("M-1", an.ID, "M-2", an.ID)))
	e.storeReportFiles()
	e.mustApply(dsc(t, an, recvA, "items.received", recvData(false, devEntry("M-1"))))
	m2 := devEntry("M-2")
	m2["seal"] = map[string]any{"intact": true, "seen": "S-3003", "registered": "S-3003"}
	e.mustApply(dsc(t, an, recvA, "items.received", recvData(false, m2)))
	for _, m := range []string{"M-1", "M-2"} {
		e.mustApply(dsc(t, an, recvA, "item.imaged", imagedData(m, photoABC, photoABC)))
		e.mustApply(dsc(t, an, recvA, "report.signed", goodReport(m)))
	}
	e.mustApply(dsc(t, tl, recvA, "review.approved", approveData()))
	e.mustApply(dsc(t, lm, recvA, "report.released", goodRelease()))

	one := func(mark, seal string) map[string]any {
		return resealData(resealEntry(mark, seal, photoABCDBC, photoABC))
	}
	for name, data := range map[string]map[string]any{
		"own registered, other case of letters": one("M-1", "s-1001"),
		"registered number of another item":     one("M-1", "S-3003"),
		"that number in small letters":          one("M-1", "s-3003"),
		"one number twice in a block": resealData(resealEntry("M-1", newSeal1, photoABCDBC, photoABC),
			resealEntry("M-2", newSeal1, photoABC, photoABCDBC)),
		"twice in a block, other case of letters": resealData(resealEntry("M-1", newSeal1, photoABCDBC, photoABC),
			resealEntry("M-2", "s-2001", photoABC, photoABCDBC)),
	} {
		t.Run(name, func(t *testing.T) {
			e.t = t
			e.refusedRows(dsc(t, an, recvA, "items.resealed", data), workflow.ErrInvalid)
		})
	}
	e.t = t
	e.mustApply(dsc(t, an, recvA, "items.resealed", one("M-1", newSeal1)))
	e.refusedRows(dsc(t, an, recvA, "items.resealed", one("M-2", newSeal1)), workflow.ErrInvalid)
	e.refusedRows(dsc(t, an, recvA, "items.resealed", one("M-2", "s-2001")), workflow.ErrInvalid)
	e.mustApply(dsc(t, an, recvA, "items.resealed", one("M-2", newSeal2)))
}

// ---------- 12. report and log are different files (N3) ----------

func TestApply_ReportAndLogMustBeDifferentFiles_FR_WF_06(t *testing.T) {
	e := newEnv(t)
	e.verified(recvA, an, an)
	same := repEntry("M-1", tool1, ver1)
	same["log"] = hashOf(repSHA1)
	e.refusedRows(dsc(t, an, recvA, "report.signed", reportData(same)), workflow.ErrInvalid)
	e.refusedRows(dsc(t, an, recvA, "report.signed", reportData(repEntry("M-2", tool2, ver2), same)), workflow.ErrInvalid)
	e.seedAssigned(dsc(t, an, recvA, "report.signed", reportData(same)))
	e.refusedRebuildIs(workflow.ErrInvalid, "a report that is its own log")
}

// ---------- 13. which mismatch from which state (N5) ----------

func TestApply_AnImageMismatchNeedsAReceivedItemAndTheOthersAnAssignedOne_FR_WF_05(t *testing.T) {
	e := newEnv(t)
	e.ready(recvA, an, an)
	image := dsc(t, an, recvA, "item.mismatch", mismatchData(imageMis("M-1", photoABC, photoABCDBC)))
	e.refusedRows(image, workflow.ErrOutOfOrder) // never received
	e.mustApply(dsc(t, an, recvA, "items.received", recvData(false, devEntry("M-1"))))
	e.refusedRows(dsc(t, an, recvA, "item.mismatch", mismatchData(sealMis("M-1", "S-9999"))), workflow.ErrOutOfOrder)
	// One block with each kind in its own state.
	e.mustApply(dsc(t, an, recvA, "item.mismatch",
		mismatchData(imageMis("M-1", photoABC, photoABCDBC), fileMis("M-2", photoABC))))
	e.wantCaseState(recvA, workflow.CaseInExamination, workflow.ItemMismatch, workflow.ItemMismatch)
}

func TestRebuild_RefusesAMismatchOfTheWrongKindForTheItemState_FR_LED_04(t *testing.T) {
	for name, received := range map[string]bool{"image before receipt": false, "seal after receipt": true} {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t)
			e.ready(recvA, an, an)
			m := imageMis("M-1", photoABC, photoABCDBC)
			if received {
				e.mustApply(dsc(t, an, recvA, "items.received", recvData(false, devEntry("M-1"))))
				m = sealMis("M-1", "S-9999")
			}
			e.seedAssigned(dsc(t, an, recvA, "item.mismatch", mismatchData(m)))
			e.refusedRebuildIs(workflow.ErrOutOfOrder, name)
		})
	}
}

// ---------- 14. a database error is not "invalid data" (N1) ----------

func TestApply_ADatabaseErrorInTheStoredFileCheckIsNotInvalidData_FR_WF_06(t *testing.T) {
	for _, c := range []struct {
		name  string
		setup func(e env) ledger.Signed
	}{
		{"report.signed", func(e env) ledger.Signed {
			e.verified(recvA, an, an)
			return dsc(e.t, an, recvA, "report.signed", goodReport("M-1"))
		}},
		{"case.accepted photographs", func(e env) ledger.Signed {
			e.registerReal(recvA, "urgent")
			return dsc(e.t, lm, recvA, "case.accepted", acceptData("M-1", "M-2"))
		}},
		{"items.resealed photographs", func(e env) ledger.Signed {
			e.releasedDevices(recvA, an, an)
			return dsc(e.t, an, recvA, "items.resealed", goodReseal1())
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := newEnv(t)
			s := c.setup(e)
			if _, err := e.super.Exec(`REVOKE SELECT ON files FROM cms_app`); err != nil {
				t.Fatal(err)
			}
			before := e.countBlocks()
			_, err := e.apply(s)
			var pg *pgconn.PgError
			if !errors.As(err, &pg) || pg.Code != "42501" { // insufficient_privilege
				t.Fatalf("err = %v, want the database's refusal", err)
			}
			if errors.Is(err, workflow.ErrInvalid) {
				t.Fatalf("a database error is reported as invalid data: %v", err)
			}
			if e.countBlocks() != before {
				t.Fatal("a block was saved")
			}
		})
	}
}

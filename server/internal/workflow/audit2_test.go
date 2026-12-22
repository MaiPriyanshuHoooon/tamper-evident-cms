package workflow_test

// Second security audit of M4 (docs/08-reviews/M4-workflow.md T1, T2, T3, T12; D-43) through the public actions.
//
//	T1: the main server and a rebuild on it still refuse a block that names a revocation list they do not hold.
//	    Only the Auditor keeps such a block, marked late.
//	T2: a signed time more than 60 seconds after the saving is refused; exactly 60 seconds passes.
//	T3: a reason or text needs a visible letter or digit; serial number, UIN, UID and cloud ID are ASCII.
//	T12: at most 500 items in one case.

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/cases"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/workflow"
)

// ---------- T1 ----------

// namingUnknownList makes the first signature name a list that is not stored.
func namingUnknownList(s ledger.Signed) ledger.Signed {
	h := sha256.Sum256([]byte("a newer list that was never stored"))
	s.Signatures[0].CRLs = []string{hex.EncodeToString(h[:])}
	return s
}

func TestApply_ARevocationListNotStoredIsRefusedByTheMainServer_FR_SIG_01(t *testing.T) {
	e := newEnv(t)
	n := e.countBlocks()
	_, err := cases.Register(e.ctx, e.app, namingUnknownList(dsc(t, io, recvA, "case.registered", regReal("urgent"))),
		now, pki().pool, e.lists)
	if !errors.Is(err, cases.ErrRefused) || e.countBlocks() != n {
		t.Fatalf("Register = %v, want ErrRefused and no block", err)
	}
	e.registerReal(recvA, "urgent")
	accept := namingUnknownList(dsc(t, lm, recvA, "case.accepted", acceptData("M-1", "M-2")))
	e.refusedRows(accept, cases.ErrRefused)

	// The same block already in the ledger is refused by a rebuild.
	e.seedAt(accept, now)
	e.refusedRebuildIs(cases.ErrRefused, "a block that names a list not stored")
}

// ---------- T2 ----------

func TestApply_SignedTimeMoreThanSixtySecondsAheadIsRefused_FR_WF_09(t *testing.T) {
	e := newEnv(t)
	e.registerReal(recvA, "urgent")
	accept := func(signed time.Time) ledger.Signed {
		return dscAt(t, lm, recvA, "case.accepted", acceptData("M-1", "M-2"), signed)
	}
	for _, ahead := range []time.Duration{61 * time.Second, 11 * time.Minute} {
		n, rows := e.countBlocks(), e.dump()
		_, err := e.applyAt(accept(now.Add(ahead)), now)
		if !errors.Is(err, workflow.ErrStale) || !errors.Is(err, ledger.ErrClockSkew) {
			t.Fatalf("signed %s ahead: err = %v, want ErrStale and ErrClockSkew", ahead, err)
		}
		if e.countBlocks() != n || fmt.Sprint(e.dump()) != fmt.Sprint(rows) {
			t.Fatal("a refused action saved a block or changed rows")
		}
	}
	e.mustApplyAt(accept(now.Add(60*time.Second)), now)
	e.rebuildsAsLive()
}

func TestRebuild_RefusesASignedTimeMoreThanSixtySecondsAhead_FR_LED_04(t *testing.T) {
	e := newEnv(t)
	e.registerReal(recvA, "urgent")
	e.seedAt(dscAt(t, lm, recvA, "case.accepted", acceptData("M-1", "M-2"), now.Add(61*time.Second)), now)
	e.refusedRebuildIs(ledger.ErrClockSkew, "signed 61 seconds ahead")
}

// ---------- T3: reasons and texts ----------

// Invisible characters and punctuation alone say nothing.
var emptyTexts = map[string]string{
	"zero width space":   "\u200b",
	"zero width joiners": "\u200c\u200d",
	"hangul filler":      "\u3164",
	"blank braille":      "\u2800",
	"punctuation":        " ... - ",
}

func TestApply_AReasonNeedsAVisibleLetterOrDigit_FR_WF_02(t *testing.T) {
	reject := func(t *testing.T, why string) ledger.Signed {
		return dsc(t, lm, recvA, "case.rejected", map[string]any{"reason": why})
	}
	refused := map[string]string{"reading order override": "Seal \u202egnorw"}
	for name, why := range emptyTexts {
		refused[name] = why
	}
	for name, why := range refused {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t)
			e.registerReal(recvA, "urgent")
			e.refusedRows(reject(t, why), workflow.ErrInvalid)
		})
	}
	// Hindi, with the joiners it needs.
	e := newEnv(t)
	e.registerReal(recvA, "urgent")
	e.mustApply(reject(t, "कागज़ात अधूरे हैं; रक्\u200dत और उन\u200cके नमूने"))
}

func TestApply_EveryTextOfAnActionNeedsAVisibleLetterOrDigit_FR_WF_02(t *testing.T) {
	e := newEnv(t)
	e.addUser(io9, "Another IO")
	reg, _ := e.correctable(corrA)
	const hidden = "\u200b"
	e.refusedRows(sess(t, io, corrA, "comment.added", comment(hidden)), workflow.ErrInvalid)
	e.refusedRows(jointly(t, corrA, "case.io_changed", iocData(io9.ID, hidden), lm, io9), workflow.ErrInvalid)
	noReason := corr(reg, chg("offence", "Forgery"))
	noReason["reason"] = hidden
	e.refusedRows(fix(t, io, corrA, noReason), workflow.ErrInvalid)
	e.refusedRows(fix(t, io, corrA, corr(reg, chg("offence", hidden))), workflow.ErrInvalid)
}

// ---------- T3: ASCII identity numbers ----------

func TestApply_ResubmissionTakesOnlyASCIIIdentityNumbers_FR_ITEM_04(t *testing.T) {
	e := newEnv(t)
	e.rejectedCase(recvA)
	for _, field := range []string{"serial_no", "uin", "uid", "cloud_id"} {
		d := version(func(d map[string]any) { itemOf(d, 0)[field] = "SN-\u0410\u0031" }) // Cyrillic A
		e.refusedRows(resubmit(t, io, recvA, d), workflow.ErrInvalid)
	}
	e.mustApply(resubmit(t, io, recvA, version(nil)))
}

func TestApply_ACorrectionTakesOnlyASCIIIdentityNumbers_FR_LED_05(t *testing.T) {
	e := newEnv(t)
	reg, _ := e.correctable(corrA)
	for field, mark := range map[string]string{"serial_no": "M-1", "uin": "M-2", "uid": "M-2", "cloud_id": "M-2"} {
		d := approvedBy(corr(reg, chgItem(mark, field, "SN-\u0410\u0031")), lm) // Cyrillic A
		e.refusedRows(fixTwo(t, corrA, d, io, lm), workflow.ErrInvalid)
	}
	e.identity(corrA, approvedBy(corr(reg, chgItem("M-1", "serial_no", "SN-2/A_b.c")), lm), io, lm)
}

// ---------- T12 ----------

// manyItems is regReal with n items, marks M-1 to M-n.
func manyItems(n int) map[string]any {
	d := regReal("urgent")
	items := make([]any, n)
	for i := range items {
		items[i] = newItem(fmt.Sprintf("M-%d", i+1), "S-1001")
	}
	d["items"] = items
	return d
}

func TestApply_AResubmissionHasAtMost500Items_FR_CASE_03(t *testing.T) {
	e := newEnv(t)
	e.rejectedCase(recvA)
	e.refusedRows(resubmit(t, io, recvA, manyItems(501)), workflow.ErrInvalid)
	e.mustApply(resubmit(t, io, recvA, manyItems(500)))
	if got := len(e.items(recvA)); got != 500 {
		t.Fatalf("%d items, want 500", got)
	}
}

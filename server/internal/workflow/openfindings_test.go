package workflow_test

// Open findings of the M4 audits (docs/08-reviews/M4-workflow.md).
//
// N3 (REVIEW.md D-48): a correction cannot add only a character that nobody sees.
//
// S13 and T7 (SDS §3.3 step 4): under the ledger lock the working rows that an action relies on are compared with
// what the blocks give. A row changed by hand makes the action refuse with ErrCheckFailed, the sentinel that
// opening a case uses (SDS §5.1, ADR-020). No block is saved and no row is written: the application never repairs a
// row.

import (
	"errors"
	"reflect"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/workflow"
)

// ---------- N3: corrections ----------

func TestApply_ACorrectionThatOnlyAddsAnInvisibleCharacterIsRefused_FR_LED_05(t *testing.T) {
	e := newEnv(t)
	reg, _ := e.correctable(corrA)
	for name, c := range map[string]map[string]any{
		"zero width space":    chg("offence", "Cheating by\u200b personation"),
		"soft hyphen":         chg("offence", "Cheat\u00ading by personation"),
		"word joiner":         chg("offence", "Cheating by personation\u2060"),
		"byte order mark":     chg("offence", "\ufeffCheating by personation"),
		"tag character":       chgItem("M-1", "colour", "blu\U000e0041"),
		"line separator":      chgItem("M-1", "colour", "blu\u2028"),
		"paragraph separator": chgItem("M-1", "damage", "scrtch\u2029 on back"),
		// The joiners are for Hindi. In a text with none of its letters they only hide.
		"joiner in English text":     chg("offence", "Cheating by person\u200dation"),
		"non-joiner in English text": chgItem("M-1", "colour", "bl\u200cu"),
	} {
		t.Run(name, func(t *testing.T) {
			e := e
			e.t = t
			e.refusedRows(fix(t, io, corrA, corr(reg, c)), workflow.ErrInvalid)
		})
	}
	// Hindi with the joiners it needs is a real change.
	e.free(corrA, io, corr(reg, chg("offence", "रक्\u200dत और उन\u200cके नमूने")))
}

// ---------- S13 and T7 ----------

// column names one value of a working row.
type column struct{ table, name, mark string }

// setByHand writes v into the column as the database owner, and returns what was there.
func (e env) setByHand(ref string, c column, v any) (old any) {
	e.t.Helper()
	where, args := ` WHERE case_ref = $1`, []any{ref}
	if c.mark != "" {
		where, args = where+` AND mark = $2`, append(args, c.mark)
	}
	if err := e.super.QueryRow(`SELECT `+c.name+` FROM `+c.table+where, args...).Scan(&old); err != nil {
		e.t.Fatalf("read %+v: %v", c, err)
	}
	set := ` SET ` + c.name + ` = $` + map[bool]string{true: "3", false: "2"}[c.mark != ""]
	if _, err := e.super.Exec(`UPDATE `+c.table+set+where, append(args, v)...); err != nil {
		e.t.Fatalf("change %+v by hand: %v", c, err)
	}
	return old
}

// workingRows is every working row, the documents and users included.
func (e env) workingRows() []string {
	e.t.Helper()
	d := e.dump()
	out := append(append([]string{}, d[0]...), d[1]...)
	for _, q := range []string{
		`SELECT row_to_json(f)::text FROM case_files f ORDER BY case_ref, sha256`,
		`SELECT row_to_json(u)::text FROM users u ORDER BY user_id`,
	} {
		rows, err := e.app.Query(q)
		if err != nil {
			e.t.Fatal(err)
		}
		defer rows.Close()
		for rows.Next() {
			var s string
			if err := rows.Scan(&s); err != nil {
				e.t.Fatal(err)
			}
			out = append(out, s)
		}
		if err := rows.Err(); err != nil {
			e.t.Fatal(err)
		}
	}
	return out
}

// refusedForRows applies s and expects ErrCheckFailed, no block and no row written.
func (e env) refusedForRows(s ledger.Signed) {
	e.t.Helper()
	blocks, rows := e.countBlocks(), e.workingRows()
	if _, err := e.apply(s); !errors.Is(err, workflow.ErrCheckFailed) {
		e.t.Errorf("err = %v, want ErrCheckFailed", err)
	}
	if n := e.countBlocks() - blocks; n != 0 {
		e.t.Fatalf("a refused action saved %d block(s)", n)
	}
	if got := e.workingRows(); !reflect.DeepEqual(got, rows) {
		e.t.Fatal("a refused action wrote over working rows")
	}
}

// Every action that writes working rows. The case is built by real actions, one value of its rows is changed by
// hand, and the action is refused. With the value put back, the same signed block is saved.
func TestApply_AWorkingRowChangedByHandRefusesTheActionAndStaysAsItIs_FR_AUD_05(t *testing.T) {
	const ref = recvA
	offence := column{table: "cases", name: "offence"}
	caseStatus := column{table: "cases", name: "status"}
	colour := column{table: "items", name: "colour", mark: "M-1"}
	status := column{table: "items", name: "status", mark: "M-1"}
	analyst := column{table: "items", name: "analyst", mark: "M-1"}

	type act func(t *testing.T, e env) ledger.Signed
	signed := func(by actor, action string, data map[string]any) act {
		return func(t *testing.T, _ env) ledger.Signed { return dsc(t, by, ref, action, data) }
	}
	accepted := func(e env) { e.acceptedCase(ref) }
	ready := func(e env) { e.ready(ref, an, an) }
	received := func(e env) {
		e.ready(ref, an, an)
		e.mustApply(dsc(e.t, an, ref, "items.received", recvData(false, devEntry("M-1"))))
	}
	mismatched := func(e env) {
		e.ready(ref, an, an)
		e.mustApply(dsc(e.t, an, ref, "item.mismatch", mismatchData(fileMis("M-2", photoABC))))
	}
	verified := func(e env) { e.verified(ref, an, an) }
	reported := func(e env) { e.reported(ref, an, an2) }
	finalReview := func(e env) { e.finalReview(ref) }
	released := func(e env) { e.releasedDevices(ref, an, an2) }
	resealed := func(e env) { e.resealedDevices(ref) }

	for name, v := range map[string]struct {
		setup  func(e env)
		action act
		where  column
		value  any
	}{
		"case.accepted":  {func(e env) { e.registerReal(ref, "urgent") }, signed(lm, "case.accepted", acceptData("M-1", "M-2")), caseStatus, "closed"},
		"case.rejected":  {func(e env) { e.registerReal(ref, "urgent") }, signed(lm, "case.rejected", rejectData()), offence, "Theft"},
		"resubmitted":    {func(e env) { e.rejectedCase(ref) }, signed(io, "case.resubmitted", version(nil)), colour, "red"},
		"items.assigned": {accepted, signed(tl, "items.assigned", assignData("M-1", an.ID, "M-2", an2.ID)), analyst, an2.ID},
		"case.io_changed": {func(e env) { e.addUser(io2, "Second IO"); e.acceptedCase(ref) },
			func(t *testing.T, _ env) ledger.Signed { return ioChange(t, ref, io2) }, column{table: "cases", name: "io"}, io2.ID},
		"item.reassigned": {ready, func(t *testing.T, _ env) ledger.Signed {
			return reassign(t, ref, reassignData(an2.ID, "M-1"), tl)
		}, analyst, an2.ID},
		"items.received":    {ready, signed(an, "items.received", recvData(false, devEntry("M-1"))), status, "received"},
		"item.imaged":       {received, signed(an, "item.imaged", imagedData("M-1", photoABC, photoABC)), status, "verified"},
		"item.mismatch":     {ready, signed(an, "item.mismatch", mismatchData(fileMis("M-2", photoABC))), offence, "Theft"},
		"item.not_examined": {mismatched, signed(lm, "item.not_examined", notExaminedData(neReason("M-2", neWhy))), column{table: "items", name: "status", mark: "M-2"}, "not_examined"},
		"report.signed":     {verified, signed(an, "report.signed", goodReport("M-1")), status, "reported"},
		"review.approved":   {reported, signed(tl, "review.approved", approveData()), caseStatus, "final_review"},
		"review.returned":   {reported, signed(tl, "review.returned", returnData(returnReason("M-1", retWhy1))), status, "verified"},
		"report.released":   {finalReview, signed(lm, "report.released", goodRelease()), caseStatus, "released"},
		"final.returned":    {finalReview, signed(lm, "final.returned", returnData(returnReason("M-1", retWhy1))), status, "verified"},
		"item.reseal_assigned": {func(e env) { e.addUser(an3, "Analyst Three"); e.releasedDevices(ref, an, an2) },
			signed(tl, "item.reseal_assigned", rsaData(an3.ID, "M-1")), analyst, an3.ID},
		"items.resealed": {released, signed(an, "items.resealed", goodReseal1()), column{table: "items", name: "new_seal_no", mark: "M-1"}, "S-9999"},
		"item.kept": {released, signed(lm, "item.kept", keptData(neReason("M-2", keepWhy))),
			column{table: "items", name: "kept_reason", mark: "M-2"}, "Written by hand"},
		"items.returned": {resealed, signed(io, "items.returned", goodReturn1()), column{table: "items", name: "seal_no", mark: "M-1"}, "S-9999"},
		// A row of the same case that the action does not itself write.
		"a document name": {accepted, signed(tl, "items.assigned", assignData("M-1", an.ID, "M-2", an2.ID)),
			column{table: "case_files", name: "name"}, "Other.pdf"},
	} {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t)
			v.setup(e)
			if v.where.table == "case_files" {
				e.oneFileByHand(ref, v.action(t, e))
				return
			}
			s := v.action(t, e)
			old := e.setByHand(ref, v.where, v.value)
			e.refusedForRows(s)
			e.setByHand(ref, v.where, old)
			e.mustApply(s)
		})
	}
}

// oneFileByHand renames one document of the case by hand, expects s to be refused, and puts the name back.
// case_files refuses changes by a trigger, which the database owner can switch off.
func (e env) oneFileByHand(ref string, s ledger.Signed) {
	e.t.Helper()
	exec := func(q string, args ...any) {
		if _, err := e.super.Exec(q, args...); err != nil {
			e.t.Fatalf("%s: %v", q, err)
		}
	}
	exec(`ALTER TABLE case_files DISABLE TRIGGER USER`)
	exec(`UPDATE case_files SET name = 'Other.pdf' WHERE case_ref = $1 AND name = 'Request letter.pdf'`, ref)
	e.refusedForRows(s)
	exec(`UPDATE case_files SET name = 'Request letter.pdf' WHERE case_ref = $1 AND name = 'Other.pdf'`, ref)
	e.mustApply(s)
}

func TestApply_ACorrectionDoesNotWriteOverAValueChangedByHand_FR_LED_05(t *testing.T) {
	e := newEnv(t)
	reg, _ := e.correctable(corrA)
	s := fix(t, io, corrA, corr(reg, chg("offence", "Forgery")))
	old := e.setByHand(corrA, column{table: "cases", name: "offence"}, "Theft")
	e.refusedForRows(s)
	e.setByHand(corrA, column{table: "cases", name: "offence"}, old)
	e.mustApply(s)
}

// A row taken away or put in by hand is a changed row too.
func TestApply_AWorkingRowRemovedOrAddedByHandRefusesTheAction_FR_AUD_05(t *testing.T) {
	for name, q := range map[string]string{
		"an item removed": `DELETE FROM items WHERE case_ref = $1 AND mark = 'M-2'`,
		"an item added": `INSERT INTO items SELECT (jsonb_populate_record(i, '{"mark":"M-9"}')).* FROM items i
			WHERE case_ref = $1 AND mark = 'M-1'`,
	} {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t)
			e.acceptedCase(recvA)
			if _, err := e.super.Exec(q, recvA); err != nil {
				t.Fatal(err)
			}
			e.refusedForRows(dsc(t, tl, recvA, "items.assigned", assignData("M-1", an.ID, "M-2", an2.ID)))
		})
	}
}

// A case that has blocks and no row at all has lost its rows: that is a failed check, also for an action that writes
// none. The application never writes them again by itself.
func TestApply_ACaseWithBlocksAndNoRowsRefusesEveryAction_FR_AUD_05(t *testing.T) {
	for name, s := range map[string]func(t *testing.T) ledger.Signed{
		"an action that writes rows": func(t *testing.T) ledger.Signed {
			return dsc(t, tl, recvA, "items.assigned", assignData("M-1", an.ID, "M-2", an2.ID))
		},
		"an action that writes no row": func(t *testing.T) ledger.Signed {
			return sess(t, io, recvA, "comment.added", comment("note"))
		},
	} {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t)
			e.acceptedCase(recvA)
			// case_files refuses changes by a trigger, which the database owner can switch off.
			for _, q := range []string{`ALTER TABLE case_files DISABLE TRIGGER USER`, `DELETE FROM case_files`,
				`DELETE FROM items`, `DELETE FROM cases`} {
				if _, err := e.super.Exec(q); err != nil {
					t.Fatalf("%s: %v", q, err)
				}
			}
			e.refusedForRows(s(t))
		})
	}
}

// One click for two cases is all or nothing (FR-WF-04): a changed row in one refuses both.
func TestApplyAll_ARowChangedByHandInOneCaseRefusesTheWholeClick_FR_AUD_05(t *testing.T) {
	e := newEnv(t)
	e.acceptedCase(caseP)
	e.acceptedCase(caseQ)
	e.setByHand(caseQ, column{table: "items", name: "colour", mark: "M-1"}, "red")
	data := assignData("M-1", an.ID, "M-2", an2.ID)
	e.refusedAll(workflow.ErrCheckFailed, dsc(t, tl, caseP, "items.assigned", data), dsc(t, tl, caseQ, "items.assigned", data))
}

// The users table is a working copy too (SDS §2.3): who may act, and with which certificate, is relied on.
func TestApply_AUserRowChangedByHandRefusesTheAction_FR_AUTH_03(t *testing.T) {
	change := func(e env, q string, args ...any) {
		e.t.Helper()
		if _, err := e.super.Exec(q, args...); err != nil {
			e.t.Fatal(err)
		}
	}
	// Another officer's certificate put on the Lab Manager's row: that officer's token would sign as Lab Manager.
	t.Run("a certificate swapped", func(t *testing.T) {
		e := newEnv(t)
		e.registerReal(recvA, "urgent")
		change(e, `UPDATE users u SET cert_sha256 = o.cert_sha256 FROM users o WHERE u.user_id = $1 AND o.user_id = $2`, lm.ID, io.ID)
		c := content(t, lm, recvA, "case.accepted", acceptData("M-1", "M-2"))
		e.refusedForRows(ledger.Signed{Content: c, Signatures: []ledger.Signature{sign(t, io.Cert, lm.ID, c)}})
	})
	t.Run("a switched-off officer switched on", func(t *testing.T) {
		e := newEnv(t)
		e.reported(recvA, an, an2)
		e.deactivate(tl, "Team Lead")
		change(e, `UPDATE users SET active = true WHERE user_id = $1`, tl.ID)
		e.refusedForRows(dsc(t, tl, recvA, "review.approved", approveData()))
	})
	t.Run("a switched-off analyst named in an assignment", func(t *testing.T) {
		e := newEnv(t)
		e.acceptedCase(recvA)
		e.deactivate(an2, "Analyst Two")
		change(e, `UPDATE users SET active = true WHERE user_id = $1`, an2.ID)
		e.refusedForRows(dsc(t, tl, recvA, "items.assigned", assignData("M-1", an.ID, "M-2", an2.ID)))
	})
}

// T7: a reveal read the analyst from the working row after its block was saved, so a row changed by hand left a
// block that says the secret was revealed although nothing was shown.
func TestRevealSecret_AChangedItemRowRefusesBeforeAnyBlock_FR_ITEM_05(t *testing.T) {
	for name, v := range map[string]struct {
		column string
		value  any
	}{"analyst changed": {"analyst", an2.ID}, "analyst removed": {"analyst", nil}, "another value": {"colour", "red"}} {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t)
			k := secretsKey(t)
			e.registerLocked(k, recvA)
			e.examine(recvA)
			s := revealBlock(t, an, recvA, "M-1")
			c := column{table: "items", name: v.column, mark: "M-1"}
			old := e.setByHand(recvA, c, v.value)

			blocks, rows := e.countBlocks(), e.workingRows()
			secret, _, err := e.reveal(k, s)
			if !errors.Is(err, workflow.ErrCheckFailed) || secret != nil {
				t.Errorf("RevealSecret = %d bytes, %v; want no secret and ErrCheckFailed", len(secret), err)
			}
			if e.countBlocks() != blocks || !reflect.DeepEqual(e.workingRows(), rows) {
				t.Fatal("a refused reveal saved a block or wrote a row")
			}

			e.setByHand(recvA, c, old)
			if got, _, err := e.reveal(k, s); err != nil || string(got) != lockPIN {
				t.Fatalf("RevealSecret with the row put back = %d bytes, %v", len(got), err)
			}
		})
	}
}

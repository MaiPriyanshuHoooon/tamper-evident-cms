// The IO's own cases (F5.3): sending a returned case again, correcting a record
// and opening a saved draft.
import { renderToString } from "react-dom/server";
import { describe, expect, it } from "vitest";
import { correctionData, correctionErrors, correctionFields, CorrectionView, emptyCorrection } from "./correct";
import { LockField, registration } from "./intake";
import { fromDraft, fromRecord, incomplete, stillToAttach, type Draft } from "./reopen";
import type { CaseRecord } from "./record";
import { MyCasesView } from "./mycases";
import { HASH, HASH2, submitted } from "./testRecord";

const html = (el: React.ReactElement) => renderToString(el).replaceAll("<!-- -->", "");
const noop = () => {};
const returned: CaseRecord = { ...submitted, status: "rejected", returned: [{ mark: "", reason: "Seal photograph missing" }] };

describe("a returned case", () => {
  const start = fromRecord(returned);

  it("starts from what was signed, and asks again for every file and every device lock", () => {
    expect(start.details).toMatchObject({ case_ref: "318/2026", offence: "Threat messages", pending: "no" });
    expect(start.docs).toEqual([]);
    expect(start.items.map((i) => [i.mark, i.photographs.length, i.lock_held])).toEqual([["A", 0, false], ["B", 0, false]]);
    expect(start.locksToType).toEqual(["A"]);
    expect(start.again.map((f) => f.what)).toEqual(["Request letter", "Photograph of item A", "Photograph of item B"]);
  });

  it("is signed as one case.resubmitted block with the three keys the server reads", () => {
    const a = registration(start.details, start.items, [], "case.resubmitted");
    expect([a.action, a.case_ref, Object.keys(a.data as object)]).toEqual(["case.resubmitted", "318/2026", ["case", "documents", "items"]]);
  });

  it("cannot be reviewed until each item is complete and each earlier file is attached or left out", () => {
    const [a] = start.items;
    expect(incomplete(a!, [], ["A"])).toContain("Type the device lock PIN or pattern again.");
    expect(incomplete(a!, [], [])).toEqual(["Attach at least one photograph."]);
    const done = { ...a!, photographs: [{ name: "f.jpg", size: 1, sha256: HASH }], lock_held: true };
    expect(incomplete(done, [], ["A"])).toEqual([]);
    const letter = { kind: "request_letter" as const, name: "letter.pdf", size: 1, sha256: HASH };
    expect(stillToAttach(start.again, [letter], [], [])).toEqual([]);
    expect(stillToAttach(start.again, [], [], [HASH])).toEqual([]);
    expect(stillToAttach(start.again, [], [], [])).toHaveLength(3);
  });

  it("shows the message at the lock field", () => {
    const page = html(<LockField held={false} lock={{ kind: "pin", value: "" }} set={noop} error="Type the device lock PIN or pattern again." />);
    expect(page).toMatch(/class="field-error">Type the device lock/);
  });
});

describe("a saved draft", () => {
  const draft: Draft = {
    id: "d1", case_ref: "320/2026", locked: ["A"],
    case: { unit: "Cyber Cell", sections: ["BNS 351"], priority_requested: "", priority_reason: "" },
    documents: [{ kind: "request_letter", name: "letter.pdf", sha256: HASH2, alg: "SHA-256" }],
    items: [
      { mark: "A", type: "mobile", seal_no: "S-1", seized_at: "2026-12-07T16:05:00+05:30", lock_held: true },
      { mark: "B", type: "computer", seal_no: "S-2", seized_at: "", lock_held: true },
    ],
  };

  it("keeps what was typed, keeps a lock the server holds, and asks for one it does not hold", () => {
    const start = fromDraft(draft);
    expect(start.draftId).toBe("d1");
    expect(start.details).toMatchObject({ case_ref: "320/2026", unit: "Cyber Cell", sections: "BNS 351", offence: "" });
    expect(start.items.map((i) => [i.mark, i.lock_held, i.seized_at])).toEqual([["A", true, "2026-12-07T16:05"], ["B", false, ""]]);
    expect(start.locksToType).toEqual(["B"]);
    expect(start.again.map((f) => f.name)).toEqual(["letter.pdf"]);
  });

  it("is listed with a link that opens it", () => {
    const page = html(<MyCasesView cases={[{ case_ref: "318/2026", title: "Threats", status: "rejected", on_hold: false }, { case_ref: "311/2026", title: "Fraud", status: "in_examination", on_hold: false }]}
      drafts={[{ id: "d1", case_ref: "320/2026", saved_at: "2026-12-09T05:00:00Z" }, { id: "d2", case_ref: "318/2026", saved_at: "2026-12-09T05:00:00Z" }]} />);
    expect(page).toContain('href="#/new-case/d1"');
    expect(page).toContain("Correct and send again");
    expect(page).toContain("Correct a record");
    // A draft of a returned case is opened on the page of that case.
    expect(page).not.toContain('href="#/new-case/d2"');
    expect(page).toContain("09 Dec 2026 10:30:00");
  });
});

describe("a correction after acceptance", () => {
  const data: CaseRecord = {
    ...submitted, status: "in_examination", registration: { ...submitted.registration, mine: true },
    acceptance: { block: 9, mine: true, data: { checks: { notes: "Box dented" }, items: [{ mark: "A", condition_arrived: { power: "off", isolation: "none", damage: "Scratch", photographs: [] } }] } },
  };

  it("offers only the free-text values that were recorded, each with its old value", () => {
    const fields = correctionFields(data, "registration");
    expect(fields.map((f) => f.key)).toEqual(["offence", "exam_required", "priority_reason", "A.seized_place", "B.seized_place"]);
    expect(fields[0]!.value).toBe("Threat messages");
    expect(correctionFields(data, "acceptance").map((f) => [f.key, f.value])).toEqual([["notes", "Box dented"], ["A.damage", "Scratch"]]);
  });

  it("needs a field, a different value and a reason", () => {
    expect(Object.keys(correctionErrors(data, "registration", emptyCorrection()))).toEqual(["field", "value", "reason"]);
    const form = { field: "offence", value: "Threat messages", reason: "Typing error" };
    expect(correctionErrors(data, "registration", form).value).toContain("same");
    const good = { ...form, value: " Abusive messages " };
    expect(correctionErrors(data, "registration", good)).toEqual({});
    expect(correctionData(data, "registration", good)).toEqual({ block: 7, reason: "Typing error", changes: [{ field: "offence", value: "Abusive messages" }] });
    expect(correctionData(data, "acceptance", { field: "A.damage", value: "Dent", reason: "r" })).toEqual({ block: 9, reason: "r", changes: [{ mark: "A", field: "damage", value: "Dent" }] });
  });

  it("shows the old value beside the new one before signing", () => {
    const page = html(<CorrectionView data={data} which="registration" form={{ field: "offence", value: "Abusive messages", reason: "Typing error" }} set={noop} shown={false} onShow={noop} />);
    expect(page).toContain("Threat messages");
    expect(page).toContain("Abusive messages");
    expect(page).toContain("Old value");
  });
});

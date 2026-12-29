import { renderToString } from "react-dom/server";
import { describe, expect, it } from "vitest";
import type { Receiving, Returning } from "./api";
import { CaseDetails, fileProblems, isTyped, ItemEditor, ItemsTable, LockField, NewCaseScreen } from "./intake";
import { atLeft, detailsData, detailsFieldProblems, detailsProblems, EMPTY_DETAILS, itemData, itemFieldProblems, itemProblems, newItem, nextMark, type DetailsForm, type ItemForm } from "./intakeData";
import { EMPTY_RECEIPT, receiveData, ReceiveView, returnData, ReturnView, seenDiffers, type Receipt } from "./signing";

const noop = () => {};
const html = (el: React.ReactElement) => renderToString(el).replaceAll("<!-- -->", "");
const hash = "ab".repeat(32);

const details: DetailsForm = {
  ...EMPTY_DETAILS, case_ref: "318/2026", registered_on: "2026-12-08", unit: "Cyber Cell", offence: "Threats", exam_required: "Messages",
  priority_requested: "critical", priority_reason: "Threat", fir_no: "31", fir_date: "2026-12-01", police_station: "Sector 17",
  sections: "BNS 351; IT Act 66", court: "JMIC", pending: "no",
};
const item: ItemForm = {
  ...newItem("mobile", "A"), make: "Samsung", model: "M34", seal_no: "S-1", seized_by: "R. Sharma", seized_at: "2026-12-07T16:05",
  seized_place: "Flat 4", power: "off", isolation: "shielded_bag", battery: "40", sim_present: "yes",
  photographs: [{ name: "front.jpg", size: 2048, sha256: hash }],
};

describe("registration data", () => {
  it("uses the names the server reads, and leaves empty optional values out", () => {
    const d = detailsData(details);
    expect(d.sections).toEqual(["BNS 351", "IT Act 66"]);
    expect(d.pending_before_2024_07_01).toBe(false);
    expect(d.fir).toEqual({ no: "31", date: "2026-12-01" });
    expect(JSON.parse(JSON.stringify(d))).not.toHaveProperty("gd");
    expect(d).not.toHaveProperty("due_date");

    const i = itemData(item);
    expect(i.seized_at).toBe("2026-12-07T16:05:00+05:30");
    expect(i.condition_seized).toEqual({ power: "off", isolation: "shielded_bag", battery: 40, sim_present: true, photographs: [{ alg: "SHA-256", sha256: hash }] });
    expect(i).not.toHaveProperty("colour");
  });

  it("asks for what is missing, and accepts a complete case and item", () => {
    expect(detailsProblems(details)).toEqual([]);
    expect(itemProblems(item)).toEqual([]);
    expect(detailsProblems({ ...details, fir_date: "" }).length).toBeGreaterThan(0);
    expect(detailsProblems({ ...details, due_date: "2027-01-01" })[0]).toContain("legal due date");
    expect(itemProblems({ ...item, photographs: [] })).toEqual(["Attach at least one photograph."]);
    expect(itemProblems({ ...item, battery: "101" })[0]).toContain("Battery");
  });

  it("marks items A, B, C", () => {
    expect(nextMark([])).toBe("A");
    expect(nextMark(["A", "C"])).toBe("B");
  });
});

describe("what would be lost if the sign-in ended", () => {
  it("is nothing on an untouched form, and anything typed, attached or added", () => {
    expect(isTyped(EMPTY_DETAILS, [], [], null)).toBe(false);
    expect(isTyped({ ...EMPTY_DETAILS, unit: "C" }, [], [], null)).toBe(true);
    expect(isTyped(EMPTY_DETAILS, [{ kind: "request_letter", name: "a.pdf", size: 1, sha256: hash }], [], null)).toBe(true);
    expect(isTyped(EMPTY_DETAILS, [], [item], null)).toBe(true);
    expect(isTyped(EMPTY_DETAILS, [], [], newItem("sim", "A"))).toBe(true);
  });
});

describe("leaving step 1", () => {
  const required = ["case_ref", "registered_on", "unit", "offence", "exam_required", "priority_requested", "priority_reason", "police_station", "sections", "court", "pending"] as const;

  it("asks for every field the server requires, each at its own field", () => {
    const empty = detailsFieldProblems(EMPTY_DETAILS);
    expect(Object.keys(empty).sort()).toEqual([...required, "fir_no"].sort());
    for (const key of required) {
      const blank = key === "sections" ? " ; " : key === "priority_requested" || key === "pending" ? "" : "  ";
      expect(Object.keys(detailsFieldProblems({ ...details, [key]: blank }))).toEqual([key]);
    }
    expect(detailsFieldProblems(details)).toEqual({});
  });

  it("marks the missing half of a pair, and a case reference the server would refuse", () => {
    expect(Object.keys(detailsFieldProblems({ ...details, fir_date: "" }))).toContain("fir_date");
    expect(Object.keys(detailsFieldProblems({ ...details, gd_date: "2026-12-01" }))).toEqual(["gd_no"]);
    expect(Object.keys(detailsFieldProblems({ ...details, due_date: "2027-01-01" }))).toEqual(["due_reason"]);
    expect(detailsFieldProblems({ ...details, case_ref: "318-2026" }).case_ref).toContain("311/2026");
  });

  it("refuses in every box what the server refuses at the signature", () => {
    for (const key of ["unit", "offence", "exam_required", "priority_reason", "police_station", "court", "sections", "fir_no"] as const) {
      expect([key, Object.keys(detailsFieldProblems({ ...details, [key]: "-" }))]).toEqual([key, [key]]);
    }
    expect(detailsFieldProblems({ ...details, exam_required: "Chats\nPhotographs" }).exam_required).toContain("one line");
    expect(detailsFieldProblems({ ...details, unit: "a".repeat(501) }).unit).toContain("500");
    expect(detailsFieldProblems({ ...details, due_date: "2027-01-01", due_reason: "-" })).toHaveProperty("due_reason");
    expect(detailsFieldProblems({ ...details, sections: "BNS 351; BNS 351" }).sections).toContain("twice");
    expect(detailsFieldProblems({ ...details, registered_on: "2999-01-01" })).toHaveProperty("registered_on");
    expect(detailsFieldProblems({ ...details, fir_date: "2026-12-09" })).toHaveProperty("fir_date");
    expect(detailsFieldProblems({ ...details, due_date: "20270-01-01", due_reason: "Court" })).toHaveProperty("due_date");
    for (const key of ["make", "model", "colour", "serial_no", "seal_no", "seized_by", "seized_place", "damage"] as const) {
      expect([key, Object.keys(itemFieldProblems({ ...item, [key]: "-" }))]).toEqual([key, [key]]);
    }
    expect(itemFieldProblems({ ...item, seized_at: "2999-01-01T10:00" })).toHaveProperty("seized_at");
  });

  it("refuses one file attached in two places", () => {
    const file = { name: "scan.pdf", size: 1, sha256: hash };
    expect(fileProblems([{ ...file, kind: "request_letter" }])).toEqual([]);
    expect(fileProblems([{ ...file, kind: "request_letter" }, { ...file, kind: "source_part_a", mark: "A" }])[0]).toContain("scan.pdf");
  });

  it("shows the message at the field, and opens the folded part that holds one", () => {
    const form = { ...details, unit: "", gd_date: "2026-12-01" };
    const page = html(<CaseDetails form={form} set={noop} officer="R. Sharma" docs={[]} addDoc={noop} errors={detailsFieldProblems(form)} />);
    expect(page).toMatch(/Unit<input[^>]*aria-invalid="true"[^>]*\/><span class="field-error">Enter the unit\./);
    expect(page.match(/class="field-error"/g)).toHaveLength(2);
    expect(page).toContain('<details class="more wide" open="">');
    expect(html(<CaseDetails form={details} set={noop} officer="R. Sharma" docs={[]} addDoc={noop} />)).not.toContain("field-error");
  });
});

describe("intake screens", () => {
  const forms = [
    html(<NewCaseScreen me={{ user_id: "rs", role: "io" }} />),
    html(<CaseDetails form={details} set={noop} officer="R. Sharma" docs={[]} addDoc={noop} />),
    html(<ItemEditor item={item} lock={{ kind: "pin", value: "" }} partA={[]} set={noop} setLock={noop} addPartA={noop} onSave={noop} problems={[]} />),
  ];

  it("marks the mandatory fields, and the FIR only while no other reference is given", () => {
    const marked = (name: string, page: string) => new RegExp(`class="[^"]*must"[^>]*>${name}`).test(page);
    const only = html(<CaseDetails form={{ ...details, fir_no: "", fir_date: "", gd_no: "12" }} set={noop} officer="R. Sharma" docs={[]} addDoc={noop} />);
    expect(["Unit", "Priority requested", "FIR number", "General Diary date", "Legal due date"].map((n) => marked(n, forms[1]))).toEqual([true, true, true, false, false]);
    expect(["FIR number", "General Diary date"].map((n) => marked(n, only))).toEqual([false, true]);
  });

  it("never has a DSC PIN field, and a file field only behind the button Attach (ADR-063)", () => {
    for (const page of forms) {
      const fields = page.match(/<input[^>]*type="file"[^>]*>/g) ?? [];
      expect(fields.length).toBe(page.match(/<span class="pick">/g)?.length ?? 0);
      for (const f of fields) expect(f).toContain("hidden");
      expect(page).not.toMatch(/DSC (token )?PIN<input/);
    }
    expect(forms[1]).toContain('aria-label="Attach request letter"');
    expect(forms[2]).toContain("Attach photograph");
  });

  it("shows a held lock only as hidden", () => {
    const held = html(<LockField held lock={{ kind: "pattern", value: "" }} set={noop} />);
    expect(held).toContain("Held, hidden");
    expect(html(<ItemsTable items={[{ ...item, lock_held: true }]} docs={[]} onEdit={noop} />)).toContain("Held, hidden");
    // A typed lock is masked.
    expect(html(<LockField held={false} lock={{ kind: "pin", value: "1234" }} set={noop} />)).toContain('type="password"');
  });
});

const receiving: Receiving = { case_ref: "318/2026", title: "Threats", priority: "critical", handed_over_by: "Case property clerk", items: [{ mark: "A", description: "Phone", seal_no: "S-1" }] };
const returning: Returning = { case_ref: "296/2026", title: "Fraud", released_at: "2026-12-09T06:00:00Z", items: [{ mark: "A", description: "Phone", seal_no: "L-9", resealed_by: "P. Rao", condition: "Good", examination: "Extraction", photographs: 2 }] };

describe("receiving items", () => {
  it("can be signed only when the officer typed the registered seal and found it intact", () => {
    expect(receiveData(receiving, {})).toBeNull();
    expect(receiveData(receiving, { A: { seal: "S-1", intact: "" } })).toBeNull();
    expect(receiveData(receiving, { A: { seal: "S-2", intact: "yes" } })).toBeNull();
    expect(receiveData(receiving, { A: { seal: "S-1", intact: "no" } })).toBeNull();
    expect(receiveData(receiving, { A: { seal: "S-1", intact: "yes" } })).toEqual({
      items: ["A"], handed_over_by: { name: "Case property clerk" }, receipts: [{ mark: "A", seal: { intact: true, seen: "S-1", registered: "S-1" } }],
    });
  });

  it("chooses nothing for the officer and shows a difference at once", () => {
    const blank = html(<ReceiveView data={receiving} seen={{}} onSeen={noop} />);
    expect(blank).not.toContain("checked=");
    expect(blank).toContain('aria-label="Seal number on item A" value=""');
    expect(blank).toMatch(/<button[^>]*disabled[^>]*>/);
    expect(html(<ReceiveView data={receiving} seen={{ A: { seal: "S-2", intact: "" } }} onSeen={noop} />)).toContain("Does not match");
    expect(seenDiffers("S-1", { seal: "", intact: "" })).toBe(false);
  });
});

describe("receipt for returned items", () => {
  const full: Receipt = { by: "Clerk", seen: { A: { seal: "L-9", intact: "yes" } }, condition: { A: "as_described" }, confirmed: true };

  it("needs every check and the confirmation", () => {
    expect(returnData(returning, EMPTY_RECEIPT)).toBeNull();
    expect(returnData(returning, { ...full, confirmed: false })).toBeNull();
    expect(returnData(returning, { ...full, condition: { A: "different" } })).toBeNull();
    expect(returnData(returning, { ...full, seen: { A: { seal: "L-8", intact: "yes" } } })).toBeNull();
    expect(returnData(returning, full)).toEqual({ items: ["A"], handed_over_by: { name: "Clerk" }, returns: [{ mark: "A", seal_no: "L-9" }] });
  });

  it("shows the re-sealed item and does not tick the box for the officer", () => {
    const page = html(<ReturnView data={returning} form={EMPTY_RECEIPT} set={noop} />);
    expect(page).toContain("Re-sealed by P. Rao");
    expect(page).toContain("I have received the item with the laboratory seal intact.");
    expect(page).not.toContain("checked=");
  });
});

describe("a broken seal with the right number (F4.21)", () => {
  const seen = { A: { seal: "S-1", intact: "no" as const, note: " Tape cut ", photos: [{ name: "p.jpg", size: 1, sha256: "a".repeat(64) }] } };

  it("is received with the note and the photographs, and waits", () => {
    expect(receiveData(receiving, seen)?.receipts).toEqual([
      { mark: "A", seal: { intact: false, seen: "S-1", registered: "S-1", note: "Tape cut", photographs: [{ alg: "SHA-256", sha256: "a".repeat(64) }] } },
    ]);
    expect(receiveData(receiving, { A: { ...seen.A, photos: [] } })).toBeNull();
    expect(receiveData(receiving, { A: { ...seen.A, note: " " } })).toBeNull();
    const page = renderToString(<ReceiveView data={receiving} seen={seen} onSeen={() => {}} />);
    expect(page).toContain("waits until the Lab Manager decides");
    expect(page).not.toContain("Do not receive this item");
  });
});

describe("a field that was left (F5.37)", () => {
  it("has its message only when it holds something wrong", () => {
    const form = { ...EMPTY_DETAILS, case_ref: "318-2026", unit: "-" };
    expect(Object.keys(atLeft(detailsFieldProblems(form), { ...form }, new Set(["case_ref", "offence"])))).toEqual(["case_ref"]);
  });
});

// D-76: the legal details of the case form are corrected with the Lab Manager's second signature, and the pages
// show the old and the new value.
import { renderToString } from "react-dom/server";
import { describe, expect, it } from "vitest";
import { correctionData, correctionErrors, CorrectionsCard, fieldsOf } from "./correct";
import { submitted } from "./testRecord";

const data = { ...submitted, status: "accepted" };
const form = (field: string, value: string) => ({ field, value, reason: "Misread" });

describe("correcting the legal details", () => {
  it("offers each recorded one, and never the reference, the unit or the registration day", () => {
    const keys = fieldsOf(data, "registration").map((f) => f.key);
    expect(keys).toEqual(expect.arrayContaining(["fir_no", "fir_date", "sections", "court", "police_station"]));
    for (const never of ["case_ref", "unit", "registered_on", "gd_no", "order_no"]) expect(keys).not.toContain(never);
  });

  it("needs the Lab Manager, and sends the sections as a list", () => {
    expect(Object.keys(correctionErrors(data, "registration", form("court", "Sessions Court")))).toEqual(["manager"]);
    expect(correctionData(data, "registration", { ...form("sections", "BNS 319; IT Act 66D"), manager: "u-lm" })).toEqual({
      block: 7, reason: "Misread", lab_manager: "u-lm", changes: [{ mark: undefined, field: "sections", value: ["BNS 319", "IT Act 66D"] }],
    });
  });

  it("shows the old and the new value of each correction", () => {
    const page = renderToString(<CorrectionsCard data={{ ...data, corrections: [{ corrects: 7, reason: "Misread", by: "SI Rao", at: "2026-12-09T05:00:00Z",
      changes: [{ field: "fir_no", old: "31", new: "32" }, { field: "model", mark: "A", old: "X1", new: "X2" }] }] }} />).replaceAll("<!-- -->", "");
    for (const want of ["FIR number: was <q>31</q>, now <q>32</q>", "Item A, Model: was <q>X1</q>, now <q>X2</q>", "Misread", "SI Rao"]) expect(page).toContain(want);
    expect(renderToString(<CorrectionsCard data={data} />)).toBe("");
  });

  it("says which correction sent the case back to the Team Lead (D-77)", () => {
    const one = { corrects: 7, reason: "Misread", by: "SI Rao", at: "2026-12-09T05:00:00Z", changes: [{ field: "exam_required", old: "a", new: "b" }] };
    const show = (sent_back: boolean) => renderToString(<CorrectionsCard data={{ ...data, corrections: [{ ...one, sent_back }] }} />);
    expect(show(true)).toContain("sent the case back to the Team Lead");
    expect(show(false)).not.toContain("sent the case back");
  });
});

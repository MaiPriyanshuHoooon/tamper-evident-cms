// Rules of the server, checked at the page before the officer signs (M5 C7). The values are the server's own
// (server/internal/cases/testdata/rules.json), so that the two cannot disagree on them.
import { describe, expect, it } from "vitest";
import raw from "../../server/internal/cases/testdata/rules.json?raw";
import { errorFor } from "./api";
import { detailsFieldProblems, EMPTY_DETAILS, itemProblems, newItem } from "./intakeData";

const rules = JSON.parse(raw) as Record<"case_ref" | "seal_no" | "serial_no" | "imei" | "mac" | "text", { good: string[]; bad: string[] }>;
const item = {
  ...newItem("mobile", "A"), make: "Acme", model: "X1", seal_no: "S-1", seized_by: "SI", seized_at: "2026-12-07T16:05", seized_place: "Home",
  power: "off" as const, isolation: "none" as const, photographs: [{ name: "a.jpg", size: 1, sha256: "cd".repeat(32) }],
};
const taken = {
  case_ref: (v: string) => !detailsFieldProblems({ ...EMPTY_DETAILS, case_ref: v }).case_ref,
  seal_no: (v: string) => itemProblems({ ...item, seal_no: v }).length === 0,
  serial_no: (v: string) => itemProblems({ ...item, serial_no: v }).length === 0,
  imei: (v: string) => itemProblems({ ...item, imei: v }).length === 0,
  mac: (v: string) => itemProblems({ ...item, mac: v }).length === 0,
  text: (v: string) => !detailsFieldProblems({ ...EMPTY_DETAILS, unit: v }).unit,
};

describe("the page and the server agree", () => {
  it.each(Object.keys(taken) as (keyof typeof taken)[])("on %s", (name) => {
    for (const v of rules[name].good) expect([v, taken[name](v)]).toEqual([v, true]);
    for (const v of rules[name].bad) expect([v, taken[name](v)]).toEqual([v, false]);
  });
});

describe("a refused form", () => {
  it("is shown in the server's words when they name the field", () => {
    const words = 'Check "IMEI" of item A: it is missing or not in the expected form.';
    expect(errorFor(422, `${words}\n`, null, "invalid").message).toBe(words);
    expect(errorFor(422, "", null, "invalid").message).toBe("Something in the record is missing or not in the expected form.");
  });
});

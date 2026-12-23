// F8.3 and F8.4 (FR-CRT-01, FR-CRT-02, FR-CRT-04; ui-spec and mockup court-package.png): the "Court packages"
// page of the Lab Manager and of the case's IO.
//
// INTERFACE UNDER TEST
//   ./courtpackage  CourtPackageView({ record }: { record: CaseRecord }), record from GET /api/cases/record
//   SCREENS["court-packages"] in ./screens (the menu entry "Court packages" exists).
//   The two links are plain links to the server, with no "download" attribute, so that a refusal is shown in
//   its own words and is not saved as a file.
import { renderToString } from "react-dom/server";
import { describe, expect, it } from "vitest";
import { errorFor } from "./api";
import { CourtPackageView } from "./courtpackage";
import type { CaseRecord } from "./record";
import { SCREENS } from "./screens";
import { HASH, submitted } from "./testRecord";

const released = (pending: boolean, more: Partial<CaseRecord> = {}): CaseRecord => ({
  ...submitted,
  status: "released",
  registration: {
    ...submitted.registration,
    data: { ...submitted.registration.data, case: { ...submitted.registration.data.case, pending_before_2024_07_01: pending } },
  },
  items: submitted.items.map((i) => ({ ...i, status: "released", analyst: "prao", report: { sha256: HASH, log: HASH, tool: "Autopsy", tool_version: "4.21.0", by: "prao" } })),
  ...more,
});
const show = (record: CaseRecord) => renderToString(<CourtPackageView record={record} />).replaceAll("<!-- -->", "");

describe("court package page", () => {
  it("has a screen", () => {
    expect(SCREENS["court-packages"]).toBeDefined();
  });

  it("links to the package and to the certificate of the case", () => {
    const html = show(released(false));
    expect(html).toContain('href="/api/cases/court-package?case=318%2F2026"');
    expect(html).toContain('href="/api/cases/certificate?case=318%2F2026"');
    expect(html).not.toMatch(/<a[^>]*\sdownload/);
    expect(html).toContain("Case 318/2026");
    expect(html).toContain("If any check fails, the export is refused.");
  });

  it("describes the record as approved and claims nothing more", () => {
    const html = show(released(false));
    expect(html).toContain("hash-chained, add-only ledger with an independent auditor");
    expect(html.toLowerCase()).not.toMatch(/tamper.?proof|blockchain|immutable|cannot be (changed|altered)/);
  });

  it("shows the law that applies from the recorded answer", () => {
    const bsa = show(released(false));
    expect(bsa).toContain("Law that applies");
    expect(bsa).toContain("BSA Section 63");
    expect(bsa).toContain("confirmed by the Lab Manager");
    expect(bsa).not.toContain("65B");
    const old = show(released(true));
    expect(old).toContain("65B");
    expect(old).not.toContain("BSA Section 63");
  });

  it("lists who has to sign the certificate, and marks the wording as a draft", () => {
    const html = show(released(false));
    for (const want of ["Signatures needed", "Part A", "Part B", "The party", "prao", "Lab Manager", "The expert", "Awaiting",
      "Draft wording, to be approved by the law officer"]) {
      expect(html).toContain(want);
    }
  });

  it("offers no export for a case that is not released or is on hold", () => {
    const early = show(released(false, { status: "final_review" }));
    expect(early).not.toContain("/api/cases/court-package");
    expect(early).toContain("released");
    const held = show(released(false, { on_hold: true }));
    expect(held).not.toContain("/api/cases/court-package");
    expect(held.toLowerCase()).toContain("on hold");
  });

  it("has plain words for the refusals of an export", () => {
    expect(errorFor(409, "", null, "not_checked").message).toMatch(/try again/i);
    expect(errorFor(409, "", null, "not_released").message).toContain("released");
    expect(errorFor(409, "", null, "no_auditor").message).toContain("court package");
  });
});

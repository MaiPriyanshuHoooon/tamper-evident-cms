// The technical review (step 8), the final review (step 9) and "Not examined" (F5.3).
import { renderToString } from "react-dom/server";
import { describe, expect, it } from "vitest";
import { CaseItemsView, emptyItems, notExaminedData, sealAcceptedData } from "./caseItems";
import { approveData, emptyReview, returnData, returnErrors, ReviewView } from "./review";
import type { CaseRecord } from "./record";
import { HASH, HASH2, submitted } from "./testRecord";

const html = (el: React.ReactElement) => renderToString(el).replaceAll("<!-- -->", "");
const noop = () => {};
const report = { sha256: HASH2, log: HASH, tool: "Cellebrite", tool_version: "7.6", by: "Anil Das" };
const item = (mark: string, status: string) => ({ mark, type: "mobile" as const, description: `Phone ${mark}`, status, seal_no: `S-${mark}`, analyst: "Anil Das", mine: false, report: status === "reported" ? report : undefined });
const data: CaseRecord = { ...submitted, status: "tech_review", items: [item("A", "reported"), item("B", "not_examined"), item("C", "removed")] };

describe("approving", () => {
  it("lists every item of the case with the report it approves", () => {
    expect(approveData(data)).toEqual({ items: [{ mark: "A", report: { alg: "SHA-256", sha256: HASH2 } }, { mark: "B", not_examined: true }] });
    expect(approveData({ ...data, items: [item("A", "verified")] })).toBeNull();
  });

  it("shows the officer each fingerprint that will be signed, in full", () => {
    const page = html(<ReviewView data={data} stage="technical" form={emptyReview()} set={noop} shown={false} onShow={noop} />);
    expect(page).toContain(HASH2);
    expect(page).toContain("Cellebrite 7.6");
    expect(page).toContain("Not examined");
    expect(page).not.toContain("Phone C");
    expect(page).toContain("Approve");
  });

  it("says why an earlier analyst of an item may not review, and offers no signature", () => {
    const earlier = { ...data, items: [{ ...item("A", "reported"), held_by_you: true }, item("B", "not_examined")] };
    const page = html(<ReviewView data={earlier} stage="technical" form={emptyReview()} set={noop} shown={false} onShow={noop} />);
    expect(page).toContain("you were the analyst of item A");
    expect(page).toContain("acting as Team Lead");
    expect(page).not.toContain("Approve the reports");
    expect(page).not.toContain("Return for changes");
  });

  it("offers release as the final review, not after a hold", () => {
    const final = { ...data, status: "final_review" };
    expect(html(<ReviewView data={final} stage="final" form={emptyReview()} set={noop} shown={false} onShow={noop} />)).toContain("Release the report");
    const held = html(<ReviewView data={{ ...final, on_hold: true }} stage="final" form={emptyReview()} set={noop} shown={false} onShow={noop} />);
    expect(held).toContain("This case is on hold");
    expect(held).not.toContain("Release the report");
  });
});

describe("returning", () => {
  it("needs at least one item and a reason for each", () => {
    expect(Object.keys(returnErrors(emptyReview()))).toEqual(["items"]);
    const form = { back: { A: true }, reasons: { A: " " } };
    expect(Object.keys(returnErrors(form))).toEqual(["A"]);
    const done = { back: { A: true, B: false }, reasons: { A: " Times are not in IST " } };
    expect(returnErrors(done)).toEqual({});
    expect(returnData(done)).toEqual({ items: ["A"], reasons: [{ mark: "A", reason: "Times are not in IST" }] });
  });

  it("shows the message at the reason", () => {
    const page = html(<ReviewView data={data} stage="technical" form={{ back: { A: true }, reasons: {} }} set={noop} shown onShow={noop} />);
    expect(page).toMatch(/aria-invalid="true"[^>]*><\/textarea><span class="field-error">/);
  });
});

describe("Not examined", () => {
  const broken: CaseRecord = { ...data, status: "in_examination", items: [item("A", "mismatch"), item("B", "verified")] };

  it("is offered only for an item with a mismatch, with a reason", () => {
    expect(notExaminedData("A", "  ")).toBeNull();
    expect(notExaminedData("A", "Seal broken")).toEqual({ items: ["A"], reasons: [{ mark: "A", reason: "Seal broken" }] });
    const page = html(<CaseItemsView data={broken} form={emptyItems()} set={noop} />);
    expect(page.match(/Record as not examined/g)).toHaveLength(1);
  });
});

describe("a broken seal (F4.21)", () => {
  const waiting: CaseRecord = { ...data, status: "in_examination", items: [{ ...item("A", "seal_broken"), seal_note: "Tape cut" }] };

  it("is decided by the Lab Manager with a reason: go on or send back", () => {
    expect(sealAcceptedData({ mark: "A", type: "mobile" }, " ")).toBeNull();
    expect(sealAcceptedData({ mark: "A", type: "digital_files" }, "Seen")).toEqual({ items: ["A"], reasons: [{ mark: "A", reason: "Seen" }], upload: true });
    const page = html(<CaseItemsView data={waiting} form={emptyItems()} set={noop} />);
    expect(page).toContain("Tape cut");
    expect(page).toContain("Let the work go on");
    expect(page).toContain("Send the item back");
  });
});

describe("uploaded files at the release (D-76)", () => {
  const final: CaseRecord = { ...data, status: "final_review", items: [item("A", "reported"), { ...item("B", "reported"), type: "digital_files" }] };
  const view = (stage: "technical" | "final", d: CaseRecord) =>
    html(<ReviewView data={d} stage={stage} form={emptyReview()} set={noop} shown={false} onShow={noop} />);

  it("says in the release that the uploaded file is kept, and in nothing else", () => {
    const report = { alg: "SHA-256", sha256: HASH2 };
    expect(approveData(final, true)).toEqual({ items: [{ mark: "A", report }, { mark: "B", report, kept: true }] });
    expect(approveData(final)).toEqual({ items: [{ mark: "A", report }, { mark: "B", report }] });
  });

  it("tells the Lab Manager before signing", () => {
    expect(view("final", final)).toContain("Uploaded files are not returned. With this signature item B is recorded as kept.");
    expect(view("technical", { ...final, status: "tech_review" })).not.toContain("recorded as kept");
    expect(view("final", { ...data, status: "final_review" })).not.toContain("recorded as kept");
  });
});

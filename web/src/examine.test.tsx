// The Analyst's steps after receipt (steps 6 and 7, F5.3): imaging fingerprints,
// a recorded mismatch, uploaded files at receipt and the report for each item.
import { renderToString } from "react-dom/server";
import { describe, expect, it } from "vitest";
import type { Receiving } from "./api";
import { imagingAction, reportData, reportErrors, WorkView, emptyWork, type Work } from "./examine";
import { ItemEditor, uploadProblems, withUpload } from "./intake";
import { newItem } from "./intakeData";
import { sealMismatch, uploadStep, UploadCard } from "./receiveExtra";
import { ReceiveView } from "./signing";
import type { CaseRecord } from "./record";
import { HASH, HASH2, submitted } from "./testRecord";

const html = (el: React.ReactElement) => renderToString(el).replaceAll("<!-- -->", "");
const noop = () => {};
const file = (sha256: string) => ({ name: "f.pdf", size: 3, sha256 });

const mine = (status: string, over: Partial<CaseRecord["items"][number]> = {}): CaseRecord => ({
  ...submitted, status: "in_examination",
  items: [
    { mark: "A", type: "mobile", description: "Mobile phone, Acme X1", status, seal_no: "S-1", analyst: "Anil Das", mine: true, ...over },
    { mark: "B", type: "computer", description: "Laptop of another", status: "received", seal_no: "S-2", analyst: "Other", mine: false },
  ],
});

describe("imaging", () => {
  it("signs equal fingerprints as the imaging, and different ones as a mismatch", () => {
    expect(imagingAction("318/2026", "A", {})).toBeNull();
    expect(imagingAction("318/2026", "A", { image: file(HASH) })).toBeNull();
    expect(imagingAction("318/2026", "A", { image: file(HASH), verified: file(HASH) })).toEqual({
      action: "item.imaged", case_ref: "318/2026",
      data: { items: ["A"], imaged: { alg: "SHA-256", sha256: HASH }, verified: { alg: "SHA-256", sha256: HASH } },
    });
    expect(imagingAction("318/2026", "A", { image: file(HASH), verified: file(HASH2) })).toEqual({
      action: "item.mismatch", case_ref: "318/2026",
      data: { items: ["A"], mismatches: [{ mark: "A", kind: "image", imaged: { alg: "SHA-256", sha256: HASH }, verified: { alg: "SHA-256", sha256: HASH2 } }] },
    });
  });

  it("shows only the officer's own items, and a difference in words and not by colour alone", () => {
    const form: Work = { ...emptyWork(), images: { A: { image: file(HASH), verified: file(HASH2) } } };
    const page = html(<WorkView data={mine("received")} form={form} set={noop} shown={{}} onShow={noop} />);
    expect(page).not.toContain("Laptop of another");
    expect(page).toContain("The two fingerprints differ");
    expect(page).toMatch(/status problem[^>]*>.*?<svg/);
    expect(page).toContain(HASH2);
  });
});

describe("the report for an item", () => {
  const full = { report: file(HASH), log: file(HASH2), tool: " Cellebrite ", version: "7.6" };

  it("needs the report, the tool's own log, the tool and its version", () => {
    expect(Object.keys(reportErrors("A", undefined)).sort()).toEqual(["A.log", "A.report", "A.tool", "A.version"]);
    expect(reportErrors("A", full)).toEqual({});
    expect(reportErrors("A", { ...full, log: file(HASH) })["A.log"]).toContain("different");
    expect(reportData("A", full)).toEqual({
      items: ["A"], reports: [{ mark: "A", report: { alg: "SHA-256", sha256: HASH }, log: { alg: "SHA-256", sha256: HASH2 }, tool: "Cellebrite", tool_version: "7.6" }],
    });
  });

  it("is offered for a verified item, with the reason of a return", () => {
    const data = { ...mine("verified"), returned: [{ mark: "A", reason: "Times are not in IST" }] };
    const page = html(<WorkView data={data} form={emptyWork()} set={noop} shown={{}} onShow={noop} />);
    expect(page).toContain("Times are not in IST");
    expect(page).toContain("Attach the report of item A");
    expect(page).not.toContain("field-error");
    const shown = html(<WorkView data={data} form={emptyWork()} set={noop} shown={{ A: true }} onShow={noop} />);
    expect(shown.match(/class="field-error"/g)).toHaveLength(4);
  });

  it("is not offered on a case on hold", () => {
    const page = html(<WorkView data={{ ...mine("verified"), on_hold: true }} form={emptyWork()} set={noop} shown={{}} onShow={noop} />);
    expect(page).toContain("This case is on hold");
    expect(page).not.toContain("Attach the report");
  });
});

const receiving: Receiving = {
  case_ref: "318/2026", title: "Threats", priority: "critical", handed_over_by: "Clerk",
  items: [
    { mark: "A", description: "Phone", seal_no: "S-1" },
    { mark: "B", description: "Digital files", seal_no: "S-2", upload: true, sha256: HASH },
  ],
};

describe("a mismatch at receipt", () => {
  it("records each seal number that differs, with both values", () => {
    expect(sealMismatch(receiving, {})).toBeNull();
    expect(sealMismatch(receiving, { A: { seal: "S-1", intact: "yes" } })).toBeNull();
    expect(sealMismatch(receiving, { A: { seal: "S-9", intact: "yes" } })).toEqual({
      action: "item.mismatch", case_ref: "318/2026", data: { items: ["A"], mismatches: [{ mark: "A", kind: "seal", registered: "S-1", seen: "S-9" }] },
    });
    const page = html(<ReceiveView data={receiving} seen={{ A: { seal: "S-9", intact: "yes" } }} onSeen={noop} />);
    expect(page).toContain("Record the mismatch of the seal");
    expect(html(<ReceiveView data={receiving} seen={{}} onSeen={noop} />)).not.toContain("Record the mismatch");
  });
});

describe("an uploaded file at receipt", () => {
  const item = receiving.items[1]!;

  it("is received when the seal and the fingerprint of the file match", () => {
    expect(uploadStep(receiving, item, { seal: "S-2", intact: "yes" })).toBeNull();
    expect(uploadStep(receiving, item, { seal: "S-2", intact: "yes" }, file(HASH))).toEqual({
      action: "items.received", case_ref: "318/2026",
      data: {
        items: ["B"], upload: true, handed_over_by: { name: "Clerk" },
        receipts: [{ mark: "B", seal: { intact: true, seen: "S-2", registered: "S-2" }, fingerprint: { computed: { alg: "SHA-256", sha256: HASH }, registered: { alg: "SHA-256", sha256: HASH } } }],
      },
    });
  });

  it("is recorded as a mismatch when the file differs", () => {
    expect(uploadStep(receiving, item, { seal: "S-2", intact: "yes" }, file(HASH2))).toEqual({
      action: "item.mismatch", case_ref: "318/2026",
      data: { items: ["B"], mismatches: [{ mark: "B", kind: "fingerprint", registered: { alg: "SHA-256", sha256: HASH }, computed: { alg: "SHA-256", sha256: HASH2 } }] },
    });
    const page = html(<UploadCard data={receiving} item={item} seen={{ seal: "S-2", intact: "yes" }} computed={file(HASH2)} onSeen={noop} onPicked={noop} />);
    expect(page).toContain("does not match the registered fingerprint");
  });

  it("cannot be checked without a registered fingerprint", () => {
    const none = { ...item, sha256: undefined };
    expect(uploadStep(receiving, none, { seal: "S-2", intact: "yes" }, file(HASH))).toBeNull();
    expect(html(<UploadCard data={receiving} item={none} seen={{ seal: "", intact: "" }} onSeen={noop} onPicked={noop} />)).toContain("No fingerprint is registered");
  });
});

describe("an uploaded file at registration", () => {
  const item = { ...newItem("digital_files", "B"), seal_no: "S-2", seized_by: "SI Rao", seized_at: "2026-12-07T11:00", seized_place: "Bank", power: "not_applicable" as const, isolation: "none" as const, photographs: [file(HASH)] };
  const uploaded = { ...file(HASH2), kind: "other" as const, mark: "B" };

  it("is asked for on the item, because receipt compares it with this fingerprint", () => {
    expect(uploadProblems(item, [])).toEqual(["Attach the uploaded file."]);
    expect(uploadProblems(item, [{ ...uploaded, mark: "A" }])).toHaveLength(1);
    expect(uploadProblems(item, [uploaded])).toEqual([]);
    expect(uploadProblems(newItem("mobile", "A"), [])).toEqual([]);
    const editor = html(<ItemEditor item={item} lock={{ kind: "pin", value: "" }} partA={[]} uploaded={[uploaded]} set={noop} setLock={noop} addPartA={noop} addUpload={noop} onSave={noop} problems={[]} />);
    expect(editor).toContain("Attach the uploaded file");
    expect(editor).toContain("f.pdf");
  });

  it("replaces the earlier file of the same item, and no other document", () => {
    const docs = [uploaded, { ...file(HASH), kind: "other" as const }, { ...file(HASH), kind: "source_part_a" as const, mark: "B" }];
    expect(withUpload(docs, { ...file(HASH), mark: "B", kind: "other" })).toEqual([docs[1], docs[2], { ...file(HASH), mark: "B", kind: "other" }]);
  });
});

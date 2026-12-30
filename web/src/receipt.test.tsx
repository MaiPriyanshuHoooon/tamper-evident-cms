import { renderToString } from "react-dom/server";
import { describe, expect, it } from "vitest";
import type { Handover, Timeline } from "./api";
import { canOpen } from "./nav";
import { qrText, ReceiptView } from "./receipt";
import { TimelineView } from "./timeline";

const sha = `b42e${"0".repeat(56)}0c19`;
const code = `9a1f${"5".repeat(56)}77d0`;
const hand: Handover = {
  kind: "in", ledger_block: 48190, code, time: "2026-12-08T05:50:31Z", receipt: true,
  handed_over_by: { name: "SI Ravi Kumar", rank: "Sub-Inspector", id: "K-11" }, received_by: { name: "Custodian Meera Nair" },
  signed_by: "Manager Das", role: "lab_manager",
  items: [{
    mark: "M-1", description: "Mobile phone, Acme X1", seal_no: "S-1001",
    condition: { power: "off", isolation: "shielded_bag", battery: 40, damage: "cracked back", photographs: [{ alg: "SHA-256", sha256: sha }] },
    fingerprints: [],
  }],
};
const back: Handover = {
  ...hand, kind: "out", ledger_block: 48300, receipt: false, role: "io", signed_by: "R. Sharma", received_by: { name: "R. Sharma" }, corrected_in: [48310],
  items: [{ ...hand.items[0]!, seal_no: "S-2001", fingerprints: [{ kind: "image", sha256: sha }] }],
};
const data: Timeline = {
  case_ref: "318/2026", title: "Threat messages", on_hold: false, case_blocks: { count: 2, missing: 0 },
  checks: { chain: "match", tables: "match", auditor_copy: "match", receipts: "match" },
  steps: [], remaining: [], files: [], handovers: [hand, back],
};
const text = (t: Timeline, block?: number) => renderToString(<ReceiptView data={t} block={block} />).replaceAll("<!-- -->", "");

describe("printed receipt (F4.22)", () => {
  it("shows the hand-in: item, seal, condition, who gave and received, the time in IST and the block", () => {
    const html = text(data, 48190);
    for (const s of ["Receipt for items handed in", "318/2026", "Threat messages", "M-1", "Mobile phone, Acme X1", "S-1001", "power off", "damage: cracked back",
      "SI Ravi Kumar, Sub-Inspector, ID K-11", "Custodian Meera Nair", "Manager Das", "08 Dec 2026 11:20:31 IST", "48190", code, "None recorded"]) {
      expect(html).toContain(s);
    }
    expect(html).not.toContain("S-2001");
    expect(html).toContain('class="qr"');
    expect(html).toContain("is not signed");
  });

  it("shows the return, with the whole fingerprint, the later correction and a missing Auditor's receipt, and the newest hand-over first", () => {
    const html = text(data);
    for (const s of ["Receipt for items returned", "S-2001", sha, "Device image (not held by this system)", "Corrected afterwards in ledger block 48310", "Signed, awaiting Auditor"]) expect(html).toContain(s);
  });

  it("puts only the case, the block number and the block code into the QR code", () => {
    expect(qrText("318/2026", hand)).toBe(`Case 318/2026\nLedger block 48190\nBlock code SHA-256 ${code}`);
  });

  it("says when there is nothing to print", () => {
    expect(text({ ...data, handovers: [] })).toContain("No item has been accepted or returned yet.");
  });

  it("is reached from the custody history by the officers who may open it, and by nobody else", () => {
    expect(renderToString(<TimelineView data={data} />)).toContain('href="#/receipt/318%2F2026"');
    expect(renderToString(<TimelineView data={{ ...data, handovers: [] }} />)).not.toContain("#/receipt/");
    for (const role of ["io", "lab_manager", "team_lead", "analyst"] as const) expect(canOpen(role, "receipt")).toBe(true);
    for (const role of ["auditor", "super_admin"] as const) expect(canOpen(role, "receipt")).toBe(false);
  });
});

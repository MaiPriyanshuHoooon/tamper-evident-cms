import { renderToString } from "react-dom/server";
import { describe, expect, it } from "vitest";
import type { Timeline } from "./api";
import { allMatch, checkStatus, CustodyScreen, TimelineView } from "./timeline";

const fp = `b42e${"0".repeat(56)}0c19`;
const data: Timeline = {
  case_ref: "318/2026", title: "Threat messages", on_hold: false, case_blocks: { count: 2, missing: 0 },
  checks: { chain: "match", tables: "match", auditor_copy: "match", receipts: "match", hourly_check_at: "2026-12-09T04:30:00Z" },
  steps: [
    { case_seq: 1, time: "2026-12-08T05:50:31Z", step: "1–2", action: "Case registered, 2 items", officer: "R. Sharma", role: "io", signature: "dsc", ledger_block: 48190, receipt: true },
    { case_seq: 2, time: "2026-12-09T06:35:31Z", step: "10", action: "Report downloaded", officer: "R. Sharma", role: "io", signature: "session", ledger_block: 48223, receipt: false, fingerprint: fp },
  ],
  remaining: [{ step: 7, action: "Examination and report", state: "progress" }],
  files: [{ name: "Request letter.pdf", sha256: fp }],
};
const show = (t: Timeline) => renderToString(<TimelineView data={t} />);

describe("custody timeline (FR-DASH-02)", () => {
  const html = show(data).replaceAll("<!-- -->", ""); // markers that server rendering puts between texts

  it("shows each step's officer, signature, ledger block and receipt, in IST", () => {
    expect(html).toContain("08 Dec 2026 11:20:31");
    expect(html).toContain("R. Sharma · Investigating Officer · DSC signed");
    expect(html).toContain("R. Sharma (session) · Investigating Officer<");
    expect(html).toMatch(/<span class="mono">#48190<\/span><\/td><td><span class="status">.*?<\/svg>Received<\/span>/);
    expect(html).toMatch(/<span class="mono">#48223<\/span><\/td><td><span class="status">.*?<\/svg>Recorded, awaiting Auditor<\/span>/);
    const signed = show({ ...data, steps: [{ ...data.steps[0]!, receipt: false }] });
    expect(signed).toContain("Signed, awaiting Auditor");
    expect(signed).not.toContain("Recorded, awaiting Auditor");
    expect(html).toContain("2, none missing");
    expect(html).toContain("b42e…0c19");
    expect(html).toContain(`title="${fp}"`);
  });

  it("has a column heading for each part of a step", () => {
    const heads = [...html.matchAll(/<th scope="col">([^<]*)<\/th>/g)].map((m) => m[1]!.replace("&#x27;", "'"));
    expect(heads.slice(0, 6)).toEqual(["Case block", "Date and time", "Step", "Action and officer", "Ledger block", "Auditor's receipt"]);
  });

  it("draws a long timeline in parts, states the total and never leaves out a step without a receipt", () => {
    const steps = Array.from({ length: 120 }, (_, i) => ({ ...data.steps[0]!, case_seq: i + 1, ledger_block: 1000 + i, receipt: i !== 99 }));
    const long = show({ ...data, case_blocks: { count: 120, missing: 0 }, steps }).replaceAll("<!-- -->", "");
    expect(long.match(/ of 120<\/strong>/g)).toHaveLength(51);
    expect(long).toContain(">100 of 120<");
    expect(long).not.toContain(">51 of 120<");
    expect(long).toContain("120 steps are recorded for this case.");
    expect(long).toContain("Showing 51 of 120");
    expect(long).toContain("Show more");
    expect(long).toContain("Show all");
    expect(html).not.toContain("steps are recorded");
  });

  it("says the case was checked only when every check matched", () => {
    expect(html).toContain("Checked against the ledger on opening");
    const failed: Timeline[] = [
      { ...data, on_hold: true },
      { ...data, case_blocks: { count: 2, missing: 1 } },
      { ...data, checks: { ...data.checks, auditor_copy: "mismatch" } },
      { ...data, checks: { ...data.checks, receipts: "pending" } },
    ];
    for (const t of failed) {
      expect(allMatch(t)).toBe(false);
      expect(show(t)).not.toContain("Checked against the ledger on opening");
      expect(show(t)).toContain('role="alert"');
    }
  });

  it("does not treat an unknown check result as a match", () => {
    expect(checkStatus("broken" as never, "Matches").kind).toBe("mismatch");
  });

  it("asks for a case number when none is chosen", () => {
    expect(renderToString(<CustodyScreen caseRef="" />)).toContain("Case reference");
  });
});

// F6.20: the Auditor's page "Audit reports". The answer is that of GET /api/report
// (server/internal/auditor/report.go).
import { renderToString } from "react-dom/server";
import { describe, expect, it } from "vitest";
import { entries } from "../nav";
import { ReportDocument, ReportForm, type Report } from "./report";
import { AUDITOR_SCREENS } from "./screens";

const html = (el: React.ReactElement) => renderToString(el).replaceAll("<!-- -->", "");
const at = "2026-12-15T09:00:00Z";
const empty: Report = {
  from: "2026-12-01", to: "2026-12-15", made: at, by: { user_id: "u-au", name: "A. Auditor" }, version: "abc123",
  checks: [
    { kind: "full", run: 0, matched: 0, mismatched: 0, first: null, last: null, gap_over_seconds: 10800, gap_count: 1, gaps: [{ from: at, to: at }] },
    { kind: "quick", run: 0, matched: 0, mismatched: 0, first: null, last: null, gap_over_seconds: 60, gap_count: 0, gaps: [] },
  ],
  case_checks: 0, alerts: [], hold_count: 0, holds: [], incidents: [],
  clock: [{ month: "2026-11", ended: true, records: [] }, { month: "2026-12", ended: false, records: [] }],
  windows: [],
  files: { runs_finished: 0, runs_cut: 0, store_unread: 0, results: [], until: at, named: 0, read: 0, erased: 0, unknown: false },
  checkpoints: { count: 0, last: null },
};
const full: Report = {
  ...empty,
  checks: [{ kind: "full", run: 24, matched: 23, mismatched: 1, first: at, last: at, gap_over_seconds: 10800, gap_count: 0, gaps: [] }],
  case_checks: 2,
  alerts: [{ kind: "mismatch", count: 3 }],
  hold_count: 1,
  holds: [{ alert: 4, case_ref: "318/2026", since: at, released: at, signers: ["u-au", "u-lm"] }],
  incidents: [{ alert: 4, cause: "A seal number was changed.", restoration: "" }],
  clock: [{ month: "2026-12", ended: false, records: [{ source: "NPL", difference_ms: 2000, by: "u-au" }] }],
  files: { runs_finished: 7, runs_cut: 1, store_unread: 0, results: [{ second: false, result: "ok", count: 9 }], until: at, named: 9, read: 8, erased: 1, unknown: false },
  checkpoints: { count: 5, last: { no: 41, size: 120, root: "ab".repeat(32), time: at } },
};

describe("Audit reports (F6.20)", () => {
  it("is in the Auditor's menu and nowhere else", () => {
    expect(entries("auditor").map((m) => m.label)).toContain("Audit reports");
    expect(entries("lab_manager").map((m) => m.page)).not.toContain("audit-reports");
    expect(AUDITOR_SCREENS).toHaveProperty("audit-reports");
  });

  it("asks for the first and the last day", () => {
    const out = html(<ReportForm onShow={() => {}} busy={false} message="" />);
    for (const words of ["First day", "Last day", "Show the report", 'type="date"']) expect(out).toContain(words);
  });

  it("names the period, the time, the officer, the version and that it is not signed", () => {
    const out = html(<ReportDocument report={full} />);
    for (const words of ["01 Dec 2026", "15 Dec 2026", "15 Dec 2026 14:30:00", "A. Auditor", "u-au", "abc123", "not signed"]) {
      expect(out).toContain(words);
    }
  });

  it("shows the figures", () => {
    const out = html(<ReportDocument report={full} />);
    for (const words of ["Full check", "24", "23", "318/2026", "u-au, u-lm", "A seal number was changed.", "December 2026",
      "2 s ahead", "8 of 9", "ab".repeat(32), "120"]) {
      expect(out).toContain(words);
    }
  });

  it("says so where there is no data, and states gaps and missing months", () => {
    const out = html(<ReportDocument report={empty} />);
    for (const words of ["No alert", "No hold", "No incident", "No maintenance window", "No checkpoint", "No file was named",
      "Longer than 3 hours without one", "No comparison is recorded for November 2026", "not ended"]) {
      expect(out).toContain(words);
    }
  });
});

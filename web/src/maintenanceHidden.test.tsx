// Finding M1 of the security audit of M9: what a window holds is marked, and what is left out is counted, on the
// Auditor's page and in the period report.
import { renderToString } from "react-dom/server";
import { expect, it } from "vitest";
import { ReportDocument, type Report } from "./auditor/report";
import { MaintenancePageView, type WindowRecord } from "./maintenance";

const window: WindowRecord = {
  what: "Update", workers: "R. Nair", versions: "", from: "2026-12-15T09:10:00Z", until: "2026-12-15T10:10:00Z",
  ended: "2026-12-15T10:10:00Z", ended_by: "time", matched: null, signers: ["u-au", "u-lm"], entries: [], more: 6,
  commands: [
    { time: "2026-12-15T09:11:00Z", command: "GRANT UPDATE ON ? TO cms_app", migration: false, unreadable: false, touches: ["cms_app", "ledger_blocks"] },
    { time: "2026-12-15T09:12:00Z", command: "DO ?", migration: false, unreadable: true, touches: [] },
    { time: "2026-12-15T09:13:00Z", command: "CREATE TABLE later (x int)", migration: true, unreadable: false, touches: [] },
  ],
};

it("marks the commands of a window and says how many are not shown", () => {
  const html = renderToString(<MaintenancePageView window={null} windows={[window]} />).replaceAll("<!-- -->", "");
  expect(html).toContain("6 more commands not shown");
  expect(html).toContain("Names: cms_app, ledger_blocks.");
  expect(html).toContain("A DO block that cannot be read.");
  expect(html.split("Not a statement of a migration of this release.")).toHaveLength(3);
});

it("says the same in the period report", () => {
  const report: Report = {
    from: "2026-12-01", to: "2026-12-15", made: "2026-12-15T11:00:00Z", by: { user_id: "u-au", name: "A" }, version: "v",
    checks: [], case_checks: 0, alerts: [], hold_count: 0, holds: [], incidents: [], clock: [], windows: [window],
    files: { runs_finished: 0, runs_cut: 0, store_unread: 0, results: [], until: "2026-12-15T11:00:00Z", named: 0, read: 0, erased: 0, unknown: false },
    checkpoints: { count: 0, last: null },
  };
  const html = renderToString(<ReportDocument report={report} />).replaceAll("<!-- -->", "");
  expect(html).toContain("6 more commands not shown");
  expect(html).toContain("GRANT UPDATE ON ? TO cms_app");
  expect(html).toContain("A DO block that cannot be read.");
  expect(html).not.toContain("CREATE TABLE later");
});

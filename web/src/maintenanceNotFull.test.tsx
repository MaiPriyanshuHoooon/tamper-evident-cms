// Finding E1 of the security audit of the whole system: a command whose record does not show all that it does is
// said to be so and listed first, on the Auditor's page and in the period report.
import { renderToString } from "react-dom/server";
import { expect, it } from "vitest";
import { ReportDocument, type Report } from "./auditor/report";
import { MaintenancePageView, type WindowRecord } from "./maintenance";

const window: WindowRecord = {
  what: "Update", workers: "R. Nair", versions: "", from: "2026-12-15T09:10:00Z", until: "2026-12-15T10:10:00Z",
  ended: "2026-12-15T10:10:00Z", ended_by: "time", matched: null, signers: ["u-au", "u-lm"], entries: [],
  commands: [
    { time: "2026-12-15T09:11:00Z", command: "GRANT UPDATE ON ? TO cms_app", migration: false, not_full: false, touches: [] },
    { time: "2026-12-15T09:12:00Z", command: "SELECT ?", migration: false, not_full: true, touches: [] },
  ],
};

const report: Report = {
  from: "2026-12-01", to: "2026-12-15", made: "2026-12-15T11:00:00Z", by: { user_id: "u-au", name: "A" }, version: "v",
  checks: [], case_checks: 0, alerts: [], hold_count: 0, holds: [], incidents: [], clock: [], windows: [window],
  files: { runs_finished: 0, runs_cut: 0, store_unread: 0, results: [], until: "2026-12-15T11:00:00Z", named: 0, read: 0, erased: 0, unknown: false },
  checkpoints: { count: 0, last: null },
};

it.each([
  ["the page", <MaintenancePageView window={null} windows={[window]} />],
  ["the report", <ReportDocument report={report} />],
])("says on %s that a command is not fully readable and lists it first", (_, view) => {
  const html = renderToString(view).replaceAll("<!-- -->", "");
  expect(html.split("Not fully readable: the record does not show all that this command does.")).toHaveLength(2);
  expect(html.indexOf("SELECT ?")).toBeLessThan(html.indexOf("GRANT UPDATE ON ?"));
});

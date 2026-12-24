// S5 of the security audit of M5: the dashboards of the IO, the Team Lead and the analyst say when holds are not known.
import { renderToString } from "react-dom/server";
import { describe, expect, it } from "vitest";
import { AnalystDashboardView, IoDashboardView, TeamLeadDashboardView } from "./dashboards";

const alert = { case_ref: "", unknown: true, detail: "It is not known whether a case is on hold." };
const counts = { open_cases: 0, on_hold: 0, returned_to_me: 0, items_to_collect: 0 };
const views = (extra: object) => [
  <IoDashboardView data={{ ...counts, cases: [], collect: [], reports: [], ...extra }} />,
  <TeamLeadDashboardView data={{ awaiting_assignment: 0, in_examination: 0, awaiting_review: 0, returned: 0, analysts: [], assign: [], ...extra }} picks={{}} onPick={() => {}} />,
  <AnalystDashboardView now={new Date("2026-12-10T00:00:00Z")} data={{ items_with_me: 0, critical: 0, on_hold: 0, returned: 0, items: [], ...extra }} />,
];

describe("S5: the Auditor server is silent", () => {
  it("is said on every dashboard", () => {
    for (const view of views({ alert })) {
      const page = renderToString(view);
      expect(page).toContain("Integrity alerts cannot be shown");
      expect(page).toContain(alert.detail);
      // The page "Alerts" is not one of theirs.
      expect(page).not.toContain("#/alerts");
    }
    for (const view of views({})) expect(renderToString(view)).not.toContain("Integrity alerts cannot be shown");
  });
});

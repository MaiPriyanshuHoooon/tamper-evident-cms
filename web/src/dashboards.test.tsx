import { renderToString } from "react-dom/server";
import { describe, expect, it } from "vitest";
import { ActivityScreen, UsersView } from "./admin";
import type { AnalystDashboard, IoDashboard, LabManagerDashboard, TeamLeadDashboard, UsersPage } from "./api";
import { AnalystDashboardView, assignActions, IoDashboardView, LabManagerDashboardView, pickKey, AssignView, TeamLeadDashboardView } from "./dashboards";
import { CaseList } from "./forms";
import { TeamView } from "./several";

const now = new Date("2026-12-09T05:00:00Z");
const io: IoDashboard = {
  open_cases: 2, on_hold: 1, returned_to_me: 0, items_to_collect: 0, collect: [],
  cases: [
    { case_ref: "311/2026", title: "Online bank fraud", priority: "urgent", due_date: "2027-02-05", status: "in_examination", on_hold: true },
    { case_ref: "287/2026", title: "Fake loan app", status: "rejected", on_hold: false, note: "seal photo missing" },
  ],
  reports: [{ case_ref: "296/2026", kind: "report", released_at: "2026-12-08T11:40:00Z" }],
};

describe("IO dashboard (FR-DASH-01)", () => {
  const html = renderToString(<IoDashboardView data={io} />);

  it("marks only the case on hold as an alert row", () => {
    expect(html.match(/alert-row/g)).toHaveLength(1);
    expect(html).toContain("On hold");
    expect(html).toContain("Returned to the unit: seal photo missing");
    expect(html).toContain("05 Feb 2027");
  });

  it("never lets the browser save a report, and shows the release time in IST", () => {
    expect(html).toContain("08 Dec 2026 17:10:00");
    expect(html).not.toContain("Downloading is not available yet");
    expect(html).not.toMatch(/<a[^>]*download/);
  });

  it("has empty states", () => {
    const empty = renderToString(<IoDashboardView data={{ ...io, cases: [], reports: [] }} />);
    expect(empty).toContain("You have no cases.");
    expect(empty).toContain("There are no items to collect.");
    expect(empty).toContain("No reports are ready.");
  });
});

describe("a case returned to the IO (FR-DASH-01)", () => {
  const many = Array.from({ length: 80 }, (_, i) => ({ case_ref: `${i}/2026`, title: "t", status: i === 70 ? "rejected" : "submitted", on_hold: false }));
  const manager = many.map((c) => ({ ...c, requested: "routine" as const, analysts: [] }));
  const lab: LabManagerDashboard = { awaiting_acceptance: 0, awaiting_final_review: 0, on_hold: 0, awaiting_return: 0, analysts: [], cases: manager };

  it("is neutral, not red", () => {
    const html = renderToString(<IoDashboardView data={{ ...io, cases: [many[70]!] }} />);
    expect(html).toContain("Returned to the unit");
    expect(html).not.toContain("status problem");
  });

  it("is still always drawn in a long table", () => {
    for (const html of [renderToString(<IoDashboardView data={{ ...io, cases: many }} />), renderToString(<LabManagerDashboardView data={lab} now={now} />)]) {
      expect(html).toContain("70/2026");
      expect(html).not.toContain("60/2026");
    }
  });
});

describe("Lab Manager dashboard (FR-DASH-01)", () => {
  const data: LabManagerDashboard = {
    awaiting_acceptance: 1, awaiting_final_review: 0, on_hold: 0, awaiting_return: 1, analysts: [],
    cases: [{ case_ref: "296/2026", title: "Vehicle theft", requested: "routine", analysts: [], status: "resealed", on_hold: false }],
  };

  it("shows the alert banner only when there is an alert", () => {
    expect(renderToString(<LabManagerDashboardView data={data} now={now} />)).not.toContain("Integrity alert");
    const alerted = renderToString(<LabManagerDashboardView data={{ ...data, alert: { case_ref: "311/2026", detail: "A block differs." } }} now={now} />);
    expect(alerted).toContain('role="alert"');
    expect(alerted).toContain("311/2026");
  });

  it("names a re-sealed case as awaiting return", () => {
    expect(renderToString(<LabManagerDashboardView data={data} now={now} />)).toContain("Awaiting return of items");
  });
});

describe("Team Lead assignment (FR-DASH-01)", () => {
  const assign: TeamLeadDashboard["assign"] = ["299/2026", "305/2026"].map((case_ref) => ({
    case_ref, title: "t", priority: "urgent", accepted_at: "2026-12-08T13:14:00Z",
    items: [{ mark: "A", type: "computer", description: "Laptop" }, { mark: "B", type: "storage_media", description: "Pen drive" }],
  }));

  it("makes one signed action for each case that has a choice", () => {
    expect(assignActions(assign, {})).toEqual([]);
    expect(assignActions(assign, { [pickKey("299/2026", "B")]: "sdas", [pickKey("305/2026", "A")]: "mgill" })).toEqual([
      { action: "items.assigned", case_ref: "299/2026", data: { items: ["B"], assignments: [{ mark: "B", analyst: "sdas" }] } },
      { action: "items.assigned", case_ref: "305/2026", data: { items: ["A"], assignments: [{ mark: "A", analyst: "mgill" }] } },
    ]);
  });

  it("cannot sign before an analyst is chosen", () => {
    const data: TeamLeadDashboard = { awaiting_assignment: 2, in_examination: 0, awaiting_review: 0, returned: 0, analysts: [], assign };
    expect(renderToString(<AssignView data={data} picks={{}} onPick={() => {}} />)).toMatch(/<button[^>]*disabled/);
  });
});

describe("Analyst queue (FR-DASH-01)", () => {
  const data: AnalystDashboard = {
    items_with_me: 1, critical: 1, on_hold: 0, returned: 0,
    items: [{ case_ref: "318/2026", mark: "A", description: "Mobile phone", priority: "critical", status: "verified", on_hold: false }],
    next: { case_ref: "318/2026", mark: "A", lock_held: true, steps: [{ label: "Item received", state: "done", at: "2026-12-09T03:32:00Z" }] },
  };
  const html = renderToString(<AnalystDashboardView data={data} now={now} />);

  it("shows a lock PIN only as held, with no field for it", () => {
    expect(html).toContain("Held, hidden");
    expect(html).not.toContain("<input");
    expect(html).toContain("09 Dec 2026 09:02:00");
  });
});

describe("Super Admin (FR-DASH-01)", () => {
  const data: UsersPage = { users: [{ user_id: "rsharma", name: "R. Sharma", role: "io", certificate: "registered", active: true }] };

  it("shows users and permissions, and no case content", () => {
    const html = renderToString(<UsersView data={data} />) + renderToString(<ActivityScreen />);
    expect(html).toContain("Investigating Officer");
    expect(html).toContain("Not allowed: </span>View cases");
    expect(html).toContain("Not available to admin accounts");
    expect(html).not.toMatch(/\d{3}\/2026|#\/custody/);
  });
});


describe("a case on hold in a list of cases waiting for the officer", () => {
  const held = { case_ref: "1/2026", title: "Held", priority: "urgent" as const, on_hold: true };
  const free = { case_ref: "2/2026", title: "Free", priority: "urgent" as const, on_hold: false };
  const data: TeamLeadDashboard = { awaiting_assignment: 0, in_examination: 0, awaiting_review: 2, returned: 0, analysts: [], assign: [], review: [free, held], reassign: [free, held], reseal: [free, held] };
  const marks = (page: React.ReactElement) => [...renderToString(page).matchAll(/<tr class="alert-row">(.*?)<\/tr>/g)].map((m) => m[1]!);

  it.each([
    ["the pages of the menu", <CaseList title="Items" page="case-items" empty="none" open={() => "Open"} rows={[free, held]} />, 1],
    ["the reviews of the Team Lead", <TeamLeadDashboardView data={data} />, 1],
    ["changing an analyst and re-sealing", <TeamView data={data} />, 2],
  ])("is marked and named on hold: %s", (_, page, n) => {
    const rows = marks(page);
    expect(rows).toHaveLength(n);
    rows.forEach((r) => expect(r).toMatch(/Held.*On hold/));
  });
});

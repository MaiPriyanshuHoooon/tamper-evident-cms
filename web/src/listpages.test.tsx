// The pages of their own for three lists of the dashboards (F5.18, ui-spec §4.13): the same rows, drawn by the
// same parts.
import { renderToString } from "react-dom/server";
import { describe, expect, it } from "vitest";
import type { IoDashboard, LabManagerDashboard, Me } from "./api";
import { AnalystItemsView, CollectView, IoDashboardView, LabManagerDashboardView, PriorityQueueView } from "./dashboards";
import { canOpen, entries } from "./nav";
import { resolve } from "./pages";
import { SCREENS } from "./screens";

const lab: LabManagerDashboard = {
  awaiting_acceptance: 1, awaiting_final_review: 0, on_hold: 1, awaiting_return: 0,
  analysts: [{ user_id: "u-an", name: "Analyst Rao", open_items: 4 }],
  cases: [
    { case_ref: "318/2026", title: "Threats", requested: "critical", approved: "critical", analysts: ["Analyst Rao"], status: "in_examination", on_hold: true },
    { case_ref: "301/2026", title: "Sextortion", requested: "urgent", analysts: [], status: "submitted", on_hold: false },
  ],
};
const io: IoDashboard = {
  open_cases: 1, on_hold: 0, returned_to_me: 0, items_to_collect: 1, cases: [], reports: [],
  collect: [{ case_ref: "296/2026", mark: "A", description: "CCTV recorder", note: "Re-sealed, seal no. R-1." }],
};
const table = (html: string) => html.match(/<table>.*<\/table>/)![0];
const list = (html: string) => html.match(/<ul>.*?<\/ul>/)![0];

describe("pages of their own for lists of the dashboards (F5.18)", () => {
  it("shows the priority queue with the rows of the Lab Manager's dashboard", () => {
    const html = renderToString(<PriorityQueueView data={lab} />);
    expect(table(html)).toBe(table(renderToString(<LabManagerDashboardView data={lab} now={new Date()} />)));
    expect(html).toContain("Priority queue");
  });

  it("shows the items to collect with the rows of the IO's dashboard", () => {
    const html = renderToString(<CollectView data={io} />);
    expect(list(html)).toBe(list(renderToString(<IoDashboardView data={io} />)));
    expect(html).toContain("#/return/296%2F2026");
    expect(renderToString(<CollectView data={{ ...io, collect: [] }} />)).toContain("There are no items to collect.");
  });

  it("shows the analysts' open items with the rows of the Lab Manager's dashboard", () => {
    const html = renderToString(<AnalystItemsView data={lab} />);
    expect(list(html)).toBe(list(renderToString(<LabManagerDashboardView data={lab} now={new Date()} />)));
  });

  it("says that holds are not known", () => {
    const alert = { case_ref: "", unknown: true, detail: "not known" };
    for (const html of [renderToString(<PriorityQueueView data={{ ...lab, alert }} />), renderToString(<CollectView data={{ ...io, alert }} />)]) {
      expect(html).toContain("Integrity alerts cannot be shown");
    }
  });

  it("has a menu entry for the role that has the list, and for no other", () => {
    const has = (role: Me["role"], page: string) => entries(role).some((e) => e.page === page);
    for (const role of ["io", "lab_manager", "team_lead", "analyst", "auditor", "super_admin"] as const) {
      expect(has(role, "collect")).toBe(role === "io");
      expect(has(role, "priority")).toBe(role === "lab_manager");
      expect(has(role, "analyst-items")).toBe(role === "lab_manager");
    }
    expect(canOpen("super_admin", "priority")).toBe(false);
  });

  it("is built, also for an acting Lab Manager", () => {
    const pages: [Me, string][] = [
      [{ user_id: "u", role: "io" }, "#/collect"],
      [{ user_id: "u", role: "lab_manager" }, "#/priority"],
      [{ user_id: "u", role: "lab_manager" }, "#/analyst-items"],
      [{ user_id: "u", role: "team_lead", acting: { role: "lab_manager", name: "M", until: "2026-12-30T18:29:59Z" } as Me["acting"] }, "#/priority"],
    ];
    for (const [me, hash] of pages) {
      expect(renderToString(<>{resolve(me, hash, SCREENS).body}</>)).not.toContain("not built yet");
    }
  });
});

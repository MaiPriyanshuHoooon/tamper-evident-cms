// A case on hold among those waiting for an analyst: it is shown as on hold and nothing of it can be chosen, since
// the server refuses every step on it.
import { renderToString } from "react-dom/server";
import { describe, expect, it } from "vitest";
import type { TeamLeadDashboard } from "./api";
import { assignActions, pickKey, TeamLeadDashboardView } from "./dashboards";

const row = (case_ref: string, on_hold: boolean) => ({
  case_ref, title: "t", priority: "urgent" as const, accepted_at: "2026-12-08T13:14:00Z", on_hold,
  items: [{ mark: "A", type: "mobile", description: "Phone" }],
});
const data: TeamLeadDashboard = {
  awaiting_assignment: 2, in_examination: 0, awaiting_review: 0, returned: 0,
  analysts: [{ user_id: "sdas", name: "S Das", open_items: 0 }],
  assign: [row("299/2026", false), row("904/2026", true)],
};
const picks = { [pickKey("299/2026", "A")]: "sdas", [pickKey("904/2026", "A")]: "sdas" };

describe("Team Lead assignment of a case on hold", () => {
  it("shows the hold and lets no analyst be chosen", () => {
    const html = renderToString(<TeamLeadDashboardView data={data} picks={picks} onPick={() => {}} />).replaceAll("<!-- -->", "");
    const [open, held] = [...html.matchAll(/<section class="card[^"]*">.*?<\/section>/gs)].map((s) => s[0]).filter((s) => /Case \d+\/2026/.test(s));
    expect(held).toContain("904/2026");
    expect(held).toMatch(/status problem.*On hold/s);
    expect(held).toMatch(/<select[^>]*disabled/);
    expect(held).not.toContain("reveal");
    expect(open).not.toContain("On hold");
    expect(open).not.toMatch(/<select[^>]*disabled/);
    // The count of what is chosen for each analyst leaves it out too.
    expect(html).not.toContain("904/2026 A");
  });

  it("signs nothing for it, even when a choice was made before the hold", () => {
    expect(assignActions(data.assign, picks).map((a) => a.case_ref)).toEqual(["299/2026"]);
  });
});

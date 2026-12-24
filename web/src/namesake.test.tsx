// S4 of the security audit of M5: two analysts of one name are told apart by their user IDs where one is assigned.
import { renderToString } from "react-dom/server";
import { describe, expect, it } from "vitest";
import { TeamLeadDashboardView } from "./dashboards";

describe("S4: two analysts of one name", () => {
  it("are told apart in the assignment list", () => {
    const data = {
      awaiting_assignment: 1, in_examination: 0, awaiting_review: 0, returned: 0,
      analysts: [{ user_id: "u-an", name: "Anil Das", open_items: 2 }, { user_id: "u-an7", name: "Anil Das", open_items: 0 }],
      assign: [{ case_ref: "318/2026", title: "Threats", priority: "routine" as const, accepted_at: "2026-12-09T06:00:00Z", items: [{ mark: "A", type: "mobile", description: "Phone" }] }],
    };
    const page = renderToString(<TeamLeadDashboardView data={data} picks={{}} onPick={() => {}} />).replaceAll("<!-- -->", "");
    for (const who of ["Anil Das (u-an)", "Anil Das (u-an7)"]) {
      expect(page).toMatch(new RegExp(`<option value="[^"]+">${who.replace(/[()]/g, "\\$&")}</option>`));
    }
  });
});

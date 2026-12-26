// Task E.1: parts of requirements that the traceability review found were missing.
import { renderToString } from "react-dom/server";
import { describe, expect, it } from "vitest";
import type { TeamLeadDashboard } from "./api";
import { TeamLeadDashboardView } from "./dashboards";

const html = (el: React.ReactElement) => renderToString(el).replaceAll("<!-- -->", "");

describe("legal due date on the Team Lead's assignment queue (FR-CASE-05)", () => {
  it("shows the date of each case to be assigned", () => {
    const data = {
      awaiting_assignment: 1, in_examination: 0, awaiting_review: 0, returned: 0, analysts: [],
      assign: [{ case_ref: "299/2026", title: "t", priority: "urgent", due_date: "2027-02-05", accepted_at: "2026-12-08T13:14:00Z",
        items: [{ mark: "A", type: "computer", description: "Laptop" }] }],
    } as unknown as TeamLeadDashboard;
    expect(html(<TeamLeadDashboardView data={data} picks={{}} onPick={() => {}} />)).toContain("05 Feb 2027");
  });
});

// Task E.1: parts of requirements that the traceability review found were missing.
import { renderToString } from "react-dom/server";
import { describe, expect, it } from "vitest";
import type { TeamLeadDashboard, Timeline } from "./api";
import { TeamLeadDashboardView } from "./dashboards";
import { RemindersView } from "./reminders";
import { TimelineView } from "./timeline";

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

describe("status colours (NFR-USE-01)", () => {
  it("does not use red for an overdue case, which is not refused, a mismatch or on hold", () => {
    const page = html(<RemindersView data={{ due: [{ case_ref: "318/2026", due_date: "2026-12-05", overdue: true, step: "accept" }], seals: [], certificates: [] }}
      now={new Date("2026-12-09T05:00:00Z")} />);
    expect(page).toContain("Overdue");
    expect(page).not.toContain("status problem");
  });
});

describe("a signed action without the Auditor's receipt (FR-AUD-06)", () => {
  it('is shown as "Signed, awaiting Auditor"', () => {
    const data: Timeline = {
      case_ref: "318/2026", title: "Threats", on_hold: false, case_blocks: { count: 1, missing: 0 },
      checks: { chain: "match", tables: "match", auditor_copy: "match", receipts: "match" }, remaining: [], files: [],
      steps: [{ case_seq: 1, time: "2026-12-08T05:50:31Z", step: "1–2", action: "Case registered", officer: "R. Sharma", role: "io", signature: "dsc", ledger_block: 48190, receipt: false }],
    };
    expect(html(<TimelineView data={data} />)).toContain("Signed, awaiting Auditor");
  });
});

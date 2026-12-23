// F10.1 (FR-AUTH-06): an acting officer. The banner and the pages of the role acted in, and "acting for" on the
// custody timeline.
//
// INTERFACE UNDER TEST
//   Me.acting (GET /api/me): { for, name, role, until }; name is that of the person acted for.
//   The officer keeps the own menu and gets the case pages of the role acted in, not its oversight pages.
//   Timeline step: acting_for, the name of the person acted for.
import { renderToString } from "react-dom/server";
import { describe, expect, it } from "vitest";
import { AppView } from "./App";
import type { Me, Timeline } from "./api";
import type { PageId } from "./nav";
import { TimelineView } from "./timeline";

const noop = () => {};
// 09 Jan 2027 00:00 IST, so the last day is 08 Jan.
const acting = { for: "u-lm", name: "Meera Nair", role: "lab_manager", until: "2027-01-08T18:30:00Z" };
const me = { user_id: "u-tl", name: "L. Thomas", role: "team_lead", ...{ acting } } as Me;
const screens = Object.fromEntries(
  ["incoming", "priority", "final-review", "assign", "user-changes", "alerts", "revocation-lists", "court-packages"].map(
    (p) => [p, () => <p>screen of {p}</p>],
  ),
);
const view = (who: Me, page: PageId | "" = "") =>
  renderToString(<AppView screens={screens} session={{ state: "ok", me: who }} hash={page && `#/${page}`} onSignedIn={noop} onSignOut={noop} />)
    .replaceAll("<!-- -->", "");

describe("acting officer", () => {
  it("is told on every page whom he or she acts for, in which role and until which day", () => {
    for (const page of ["", "assign", "incoming"] as const) {
      const html = view(me, page);
      expect(html).toMatch(/Acting for (<[^>]*>)*Meera Nair/);
      expect(html).toContain("Lab Manager");
      expect(html).toContain("08 Jan 2027");
    }
    expect(view({ ...me, ...{ acting: undefined } })).not.toContain("Acting for");
  });

  it("opens the case pages of the role acted in, and keeps the own ones", () => {
    for (const page of ["incoming", "priority", "final-review", "assign"] as const) {
      expect(view(me)).toContain(`href="#/${page}"`);
      expect(view(me, page)).toContain(`screen of ${page}`);
    }
  });

  it("does not open the oversight pages of a Lab Manager, nor anything once it is over", () => {
    for (const page of ["user-changes", "alerts", "revocation-lists", "court-packages"] as const) {
      expect(view(me)).not.toContain(`href="#/${page}"`);
      expect(view(me, page)).not.toContain(`screen of ${page}`);
    }
    const own = { ...me, ...{ acting: undefined } };
    expect(view(own)).not.toContain('href="#/incoming"');
    expect(view(own, "incoming")).not.toContain("screen of incoming");
  });

  it("is named on each step of the timeline that was taken while acting", () => {
    const step = { case_seq: 1, time: "2026-12-08T05:50:31Z", step: "9", action: "Report released", officer: "L. Thomas",
      role: "lab_manager" as const, signature: "dsc" as const, ledger_block: 48190, receipt: true };
    const data: Timeline = {
      case_ref: "318/2026", title: "Threat messages", on_hold: false, case_blocks: { count: 2, missing: 0 },
      checks: { chain: "match", tables: "match", auditor_copy: "match", receipts: "match", hourly_check_at: "2026-12-09T04:30:00Z" },
      steps: [{ ...step, ...{ acting_for: "Meera Nair" } }, { ...step, case_seq: 2, officer: "K. Rao", ledger_block: 48191 }],
      remaining: [], files: [],
    };
    const html = renderToString(<TimelineView data={data} />).replaceAll("<!-- -->", "");
    expect(html).toMatch(/acting for (<[^>]*>)*Meera Nair/);
    expect(html.match(/acting for/g)).toHaveLength(1);
  });
});

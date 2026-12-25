// F9.6 (D-74): a hold that ended by itself reads "work goes on, signatures missing", and is not shown as a release.
import { renderToString } from "react-dom/server";
import { describe, expect, it } from "vitest";
import { AlertsView } from "./auditor/screens";
import { LabAlertsView } from "./labAlerts";

const ended = { alert: 3, case_ref: "", since: "2026-12-10T05:00:00Z", ended: "2026-12-10T06:00:00Z", differences: [] };

describe("a hold that ended by itself", () => {
  it("still waits for the Lab Manager's signature, without releasing a hold", () => {
    const page = renderToString(<LabAlertsView data={{ alerts: [], incidents: [{ ...ended, content: "e30=" }] }} />);
    expect(page).toContain("work goes on, signatures missing");
    expect(page).toContain("Sign with DSC");
    expect(page).not.toContain("release the hold");
    expect(page).not.toContain("on hold");
  });

  it("stays an open incident for the Auditor", () => {
    const page = renderToString(<AlertsView alerts={[]} incidents={[{ ...ended, released: false }]} />);
    expect(page).toContain("work goes on, signatures missing");
    expect(page).not.toContain("on hold since");
  });
});

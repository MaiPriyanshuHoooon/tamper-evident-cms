// S7 of the security audit of M5: the Lab Manager's page shows the cause and the restoration that are signed.
import { renderToString } from "react-dom/server";
import { describe, expect, it } from "vitest";
import { LabAlertsView } from "./labAlerts";

const incident = (content: string) => ({ alert: 7, case_ref: "318/2026", since: "2026-12-15T09:00:00Z", differences: [], content });
const page = (content: string) =>
  renderToString(<LabAlertsView data={{ alerts: [], incidents: [incident(content)] }} />).replaceAll("<!-- -->", "");
const signed = btoa(String.fromCharCode(...new TextEncoder().encode(JSON.stringify({
  action: "hold.released",
  data: { alert_no: 7, account: "cms_owner", session: "", cause: "A seal number was changed by hand – at night", restoration: "Put back from the Auditor's copy" },
}))));

describe("S7: the record that the Lab Manager signs", () => {
  it("is shown on the page, from the bytes that are signed", () => {
    const out = page(signed);
    expect(out).toContain("A seal number was changed by hand – at night");
    expect(out).toContain("Put back from the Auditor&#x27;s copy");
    expect(out).toContain("cms_owner");
    expect(out).toMatch(/<dt>Session<\/dt><dd>None<\/dd>/);
  });

  it("says so when it cannot be read here, instead of showing nothing", () => {
    for (const content of ["Q09OVEVOVA==", btoa("{}"), "not base64!"]) {
      expect(page(content)).toContain("could not be shown here");
    }
  });
});

// F6.14 on the main server: the Lab Manager sees each hold and alert and signs
// the release (FR-ALR-01, FR-ALR-04). The signing program is the DSC token, so
// it is replaced here; the server is replaced by its answers.
//
// Under test, in ./labAlerts:
//   LabAlertsView({ data })            what GET /api/alerts gives
//   signRelease(incident, signal)      -> { ok, message }
// and SCREENS.alerts, the page of the menu entry "Alerts".
import { renderToString } from "react-dom/server";
import { afterEach, describe, expect, it, vi } from "vitest";
import { LabAlertsView, signRelease } from "./labAlerts";
import { SCREENS } from "./screens";
import { sign } from "./signer";

vi.mock("./signer", async (actual) => ({
  ...(await actual<typeof import("./signer")>()),
  hasSitting: () => true,
  sign: vi.fn(async (contents: string[]) => ({ chain: ["CERT"], signatures: contents.map(() => "SIG") })),
}));

const html = (el: React.ReactElement) => renderToString(el).replaceAll("<!-- -->", "");
const signal = () => new AbortController().signal;
const difference = { table: "items", case: "318/2026", key: "M-1", field: "seal_no", what: "changed", right: "S-1001", found: "S-9999" };
const alert = { no: 7, time: "2026-12-15T09:00:00Z", kind: "mismatch", case_ref: "318/2026", differences: [difference] };
const waiting = { alert: 7, case_ref: "318/2026", since: "2026-12-15T09:00:00Z", differences: [difference] };
const ready = { ...waiting, content: "Q09OVEVOVA==" };
const button = "Sign with DSC and release the hold";

function server(...answers: [status: number, body?: unknown, code?: string][]) {
  const sent: { method: string; path: string; body: unknown }[] = [];
  vi.stubGlobal("fetch", async (path: string, init: RequestInit) => {
    sent.push({ method: init.method ?? "GET", path, body: init.body ? JSON.parse(init.body as string) : undefined });
    const [status, body, code] = answers[sent.length - 1] ?? [500];
    return new Response(status === 204 ? null : JSON.stringify(body ?? {}), {
      status,
      headers: { "Content-Type": "application/json", ...(code ? { "Cms-Error": code } : {}) },
    });
  });
  return sent;
}
afterEach(() => {
  vi.unstubAllGlobals();
  vi.mocked(sign).mockClear();
});

describe("the Lab Manager's alerts", () => {
  it("is the page of the menu entry Alerts", () => {
    expect(SCREENS.alerts).toBeDefined();
  });

  it("shows the case on hold, when in IST, and what differs", () => {
    const out = html(<LabAlertsView data={{ alerts: [alert], incidents: [waiting] }} />);
    for (const words of ["318/2026", "on hold", "15 Dec 2026 14:30:00", "M-1", "S-1001", "S-9999"]) expect(out).toContain(words);
  });

  it("offers no signature before the Auditor has signed, and says whom it waits for", () => {
    const out = html(<LabAlertsView data={{ alerts: [alert], incidents: [waiting] }} />);
    expect(out).not.toContain(button);
    expect(out).toContain("Auditor");
  });

  it("offers the signature once the Auditor has signed", () => {
    expect(html(<LabAlertsView data={{ alerts: [alert], incidents: [ready] }} />)).toContain(button);
  });

  it("names a hold of the whole ledger as such", () => {
    const out = html(<LabAlertsView data={{ alerts: [], incidents: [{ ...ready, case_ref: "", differences: [] }] }} />);
    expect(out.toLowerCase()).toContain("whole ledger");
  });

  it("has an empty state", () => {
    const out = html(<LabAlertsView data={{ alerts: [], incidents: [] }} />);
    expect(out).toMatch(/No alerts|Nothing/);
    expect(out).not.toContain(button);
  });

  it("signs exactly the content the server gave and sends it back", async () => {
    const sent = server([204]);
    const outcome = await signRelease(ready, signal());
    expect(outcome.ok).toBe(true);
    expect(vi.mocked(sign).mock.calls[0]?.[0]).toEqual([ready.content]);
    expect(sent).toEqual([
      { method: "POST", path: "/api/incidents/7/release", body: { content: ready.content, chain: ["CERT"], signature: "SIG" } },
    ]);
  });

  it("does not say released when the server refuses", async () => {
    server([422, "x", "signature"]);
    const outcome = await signRelease(ready, signal());
    expect(outcome.ok).toBe(false);
    expect(outcome.message).toContain("signature was not accepted");
  });
});

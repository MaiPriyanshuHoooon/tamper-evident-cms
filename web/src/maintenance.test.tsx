// F6.17: the maintenance window on the pages of both servers (FR-AUD-10).
//
// Under test, in ./maintenance:
//   MaintenanceView({ window, role })        the strip: who works and until when
//   signWindow(content, signal)              the Lab Manager's signature, by the route of a release
//   signAtAuditor(body, signal)              the Auditor's: prepare, sign, send
import { renderToString } from "react-dom/server";
import { afterEach, describe, expect, it, vi } from "vitest";
import { MaintenanceView, signAtAuditor, signWindow, type WindowNow } from "./maintenance";
import { sign } from "./signer";

vi.mock("./signer", async (actual) => ({
  ...(await actual<typeof import("./signer")>()),
  hasSitting: () => true,
  sign: vi.fn(async (contents: string[]) => ({ chain: ["CERT"], signatures: contents.map(() => "SIG") })),
}));

afterEach(() => {
  vi.unstubAllGlobals();
  vi.mocked(sign).mockClear();
});

const html = (el: React.ReactElement) => renderToString(el).replaceAll("<!-- -->", "");
const window_: WindowNow = {
  what: "Update of the program", workers: "R. Nair", versions: "", from: "2026-12-15T09:00:00Z",
  until: "2026-12-15T10:00:00Z", open: true, closing: false, signers: ["u-au", "u-lm"],
};
const signal = () => new AbortController().signal;

function server() {
  const calls: [string, string, unknown][] = [];
  vi.stubGlobal("fetch", vi.fn(async (path: string, init: RequestInit) => {
    calls.push([init.method ?? "GET", path, init.body && JSON.parse(String(init.body))]);
    return new Response(JSON.stringify(path.endsWith("/prepare") ? { content: "TEXT" } : { signed: true }), {
      status: 200, headers: { "Content-Type": "application/json" },
    });
  }));
  return calls;
}

describe("Maintenance window", () => {
  it("shows nothing when there is none", () => {
    expect(html(<MaintenanceView window={null} role="io" />)).toBe("");
  });

  it("says who works and until when, in IST", () => {
    const out = html(<MaintenanceView window={window_} role="io" />);
    for (const words of ["Maintenance window is open", "R. Nair", "Update of the program", "15 Dec 2026 15:30:00"]) {
      expect(out).toContain(words);
    }
    expect(out).not.toContain("Sign with DSC");
  });

  it("asks only the Lab Manager to sign the text that the Auditor signed", () => {
    const waiting = { ...window_, open: false, signers: ["u-au"], content: "TEXT" };
    expect(html(<MaintenanceView window={waiting} role="lab_manager" />)).toContain("Sign with DSC");
    expect(html(<MaintenanceView window={waiting} role="auditor" />)).not.toContain("Sign with DSC");
  });

  it("sends the Lab Manager's signature with the number 0", async () => {
    const calls = server();
    expect((await signWindow("TEXT", signal())).ok).toBe(true);
    expect(calls).toEqual([["POST", "/api/incidents/0/release", { content: "TEXT", chain: ["CERT"], signature: "SIG" }]]);
  });

  it("has the Auditor sign the text that the server prepared", async () => {
    const calls = server();
    expect((await signAtAuditor({ end: true }, signal())).ok).toBe(true);
    expect(sign).toHaveBeenCalledWith(["TEXT"], expect.anything());
    expect(calls.map(([method, path]) => `${method} ${path}`)).toEqual([
      "POST /api/maintenance/prepare", "POST /api/maintenance/sign",
    ]);
  });
});

// F6.18: the Auditor's page of the monthly comparison of the server clock with Indian Standard Time (FR-AUD-10).
//
// Under test, in ./clockRecords:
//   ClockRecordsView({ missing, records })
//   ComparisonReminder({ month })
//   signComparison(reading, signal)          prepare, sign, send
import { renderToString } from "react-dom/server";
import { afterEach, describe, expect, it, vi } from "vitest";
import { ClockRecordsView, ComparisonReminder, signComparison } from "./clockRecords";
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
const record = {
  month: "2026-12", source: "NPL time signal", read_at: "2026-12-15T09:00:00Z", server_time: "2026-12-15T09:00:02Z",
  difference_ms: 2000, by: "u-au", time: "2026-12-15T09:01:00Z",
};

describe("Comparison with Indian Standard Time", () => {
  it("shows each record with the month, the source and the difference", () => {
    const out = html(<ClockRecordsView missing="" records={[record]} />);
    for (const words of ["December 2026", "NPL time signal", "15 Dec 2026 14:30:02", "2 s ahead", "u-au"]) {
      expect(out).toContain(words);
    }
    expect(out).not.toContain("has not been compared");
  });

  it("reminds of the month before when its comparison is missing", () => {
    expect(html(<ComparisonReminder month="2026-12" />)).toContain("December 2026");
    expect(html(<ComparisonReminder month="" />)).toBe("");
  });

  it("has the Auditor sign the text that the server prepared", async () => {
    const calls: [string, unknown][] = [];
    vi.stubGlobal("fetch", vi.fn(async (path: string, init: RequestInit) => {
      calls.push([path, JSON.parse(String(init.body))]);
      return new Response(JSON.stringify({ content: "TEXT" }), { status: 200, headers: { "Content-Type": "application/json" } });
    }));
    const reading = { source: "NPL time signal", read_at: "2026-12-15T14:30:00+05:30", server_time: "2026-12-15T09:00:00Z" };
    expect((await signComparison(reading, new AbortController().signal)).ok).toBe(true);
    expect(calls).toEqual([
      ["/api/clock-records/prepare", reading],
      ["/api/clock-records/sign", { content: "TEXT", chain: ["CERT"], signature: "SIG" }],
    ]);
  });
});

// F6.15: the IO gets the released report only through the signing program (FR-AUD-12).
//
// THE INTERFACE UNDER TEST
//
//   downloadReport(caseRef, signal): Promise<Outcome>   in sign.tsx
//   POST signer:/v1/reports {case}                -> {id}
//   GET  signer:/v1/reports/{id}                  -> {state, reason, files: [{mark, sha256}], not_examined: [mark]}
//   GET  /api/cases/report?case=&mark=            the bytes, from the server
//   POST signer:/v1/reports/{id}/file?mark=       the same bytes, to the program; 422 when they are not the report
//   then the session action report.downloaded with the program's fingerprints (prepare, commit; no signature)
//
// Only fetch is faked, and the clock.
import { renderToString } from "react-dom/server";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { IoDashboard } from "./api";
import { IoDashboardView } from "./dashboards";
import { downloadReport } from "./sign";
import { endSitting } from "./signer";

const SIGNER = "http://127.0.0.1:47615";
const SHA_A = "ab".repeat(32);
const BYTES = "%PDF-1.7 the report of item A";

interface Call { url: string; method: string; body?: string }
type Reply = { status?: number; json?: unknown; text?: string; headers?: Record<string, string> };

let calls: Call[] = [];
let routes: Record<string, Reply | Reply[]> = {};
const key = (c: Call) => `${c.method} ${c.url.replace(SIGNER, "signer:")}`;

const files = [{ mark: "A", sha256: SHA_A }];
const state = (s: string, reason = "") => ({ json: { state: s, reason, files: s === "ready" || s === "done" ? files : [], not_examined: s === "ready" || s === "done" ? ["B"] : [] } });
const FETCH_A = "GET /api/cases/report?case=318%2F2026&mark=A";
const SEND_A = "POST signer:/v1/reports/r1/file?mark=A";

beforeEach(() => {
  calls = [];
  routes = {
    "POST /api/sign-in/challenge": { json: { id: "ch1", challenge: "Y2hhbGxlbmdl" } },
    "POST signer:/v1/pair": { json: { id: "p1" } },
    "GET signer:/v1/pair/p1": { json: { state: "done", session: "bearer", chain: ["Y2VydA=="], signature: "c2ln" } },
    "POST signer:/v1/reports": { json: { id: "r1" } },
    "GET signer:/v1/reports/r1": [state("waiting"), state("ready"), state("done")],
    [FETCH_A]: { text: BYTES, headers: { "Content-Type": "application/pdf" } },
    [SEND_A]: { status: 204 },
    "POST /api/actions/prepare": { json: { id: "a1", content: "Y29udGVudA==" } },
    "POST /api/actions/commit": { json: { blocks: [{ block: 48230, code: "ab" }] } },
    "POST signer:/v1/end": { status: 204 },
  };
  vi.useFakeTimers();
  vi.stubGlobal("fetch", async (url: string, init: RequestInit = {}) => {
    const call: Call = { url, method: init.method ?? "GET", body: init.body ? await new Response(init.body).text() : undefined };
    calls.push(call);
    const route = routes[key(call)];
    const reply = Array.isArray(route) ? (route.length > 1 ? route.shift() : route[0]) : route;
    if (reply === undefined) throw new Error(`no route for ${key(call)}`);
    const body = reply.json !== undefined ? JSON.stringify(reply.json) : (reply.text ?? null);
    const headers = { "Content-Type": reply.json !== undefined ? "application/json" : "text/plain", ...reply.headers };
    return new Response(reply.status === 204 ? null : body, { status: reply.status ?? 200, headers });
  });
});
afterEach(async () => {
  await endSitting();
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

async function run() {
  const done = downloadReport("318/2026", new AbortController().signal);
  let open = true;
  const end = done.finally(() => (open = false));
  end.catch(() => {});
  while (open) await vi.advanceTimersByTimeAsync(1000);
  return end;
}
const made = () => calls.map(key);
const sent = (k: string) => calls.find((c) => key(c) === k);

describe("report download (FR-AUD-12)", () => {
  it("carries the bytes from the server to the program and records the program's fingerprints", async () => {
    const outcome = await run();
    expect(outcome.ok).toBe(true);
    expect(JSON.parse(sent("POST signer:/v1/reports")!.body!)).toEqual({ case: "318/2026" });
    expect(made().indexOf(FETCH_A)).toBeGreaterThan(made().indexOf("GET signer:/v1/reports/r1"));
    expect(sent(SEND_A)!.body).toBe(BYTES);
    expect(JSON.parse(sent("POST /api/actions/prepare")!.body!)).toEqual({
      action: "report.downloaded", case_ref: "318/2026",
      data: { items: [{ mark: "A", report: { alg: "SHA-256", sha256: SHA_A } }, { mark: "B", not_examined: true }] },
    });
    expect(JSON.parse(sent("POST /api/actions/commit")!.body!)).toEqual({ actions: [{ id: "a1" }] });
    expect(made()).not.toContain("POST signer:/v1/sign");
  });

  it.each([
    ["held", /on hold/i],
    ["no_auditor", /Auditor server cannot be reached/i],
    ["bad_answer", /Auditor/],
    ["not_released", /not released/i],
    ["not_yours", /not (the|your)/i],
  ])("fetches and records nothing when the program refuses: %s", async (reason, words) => {
    routes["GET signer:/v1/reports/r1"] = state("refused", reason);
    const outcome = await run();
    expect(outcome.ok).toBe(false);
    expect(outcome.message).toMatch(words);
    expect(outcome.message).toMatch(/nothing was saved/i);
    expect(made()).not.toContain(FETCH_A);
    expect(made()).not.toContain("POST /api/actions/prepare");
  });

  it("says that a changed report was refused, and records no download", async () => {
    routes["GET signer:/v1/reports/r1"] = [state("ready"), state("refused", "mismatch")];
    routes[SEND_A] = { status: 422, text: "The file is not the released report." };
    const outcome = await run();
    expect(outcome.ok).toBe(false);
    expect(outcome.message).toMatch(/differs/i);
    expect(outcome.message).toMatch(/not saved|nothing was saved/i);
    expect(made()).not.toContain("POST /api/actions/prepare");
  });

  it("shows the server's refusal when it does not give the bytes, and records nothing", async () => {
    routes[FETCH_A] = { status: 409, text: "The case is on hold.", headers: { "Cms-Error": "held" } };
    const outcome = await run();
    expect(outcome.ok).toBe(false);
    expect(outcome.message).toMatch(/on hold/i);
    expect(made()).not.toContain(SEND_A);
    expect(made()).not.toContain("POST /api/actions/prepare");
  });

  it("stops when the officer cancels in the program", async () => {
    routes["GET signer:/v1/reports/r1"] = state("cancelled");
    const outcome = await run();
    expect(outcome.ok).toBe(false);
    expect(outcome.message).toMatch(/cancel/i);
    expect(made()).not.toContain(FETCH_A);
  });

  it("says that the file is saved when only the record of the download failed", async () => {
    routes["POST /api/actions/commit"] = { status: 409, text: "The Auditor server cannot be reached.", headers: { "Cms-Error": "no_auditor" } };
    const outcome = await run();
    expect(outcome.ok).toBe(false);
    expect(outcome.message).toMatch(/saved/i);
    expect(outcome.message).not.toMatch(/nothing was saved/i);
    expect(outcome.message).toMatch(/not recorded/i);
  });
});

describe("the IO's dashboard (FR-AUD-12)", () => {
  const io: IoDashboard = {
    open_cases: 1, on_hold: 0, returned_to_me: 0, items_to_collect: 0, collect: [],
    cases: [{ case_ref: "296/2026", title: "Bank fraud", status: "released", on_hold: false }],
    reports: [{ case_ref: "296/2026", kind: "report", released_at: "2026-12-08T11:40:00Z" }],
  };
  const page = (d: IoDashboard) => renderToString(<IoDashboardView data={d} />).replaceAll("<!-- -->", "");

  it("offers the download through the signing program, never as a link of the browser", () => {
    const html = page(io);
    expect(html).toMatch(/<button[^>]*>.*?Download/s);
    expect(html).toContain("signing program");
    expect(html).not.toContain("Downloading is not available yet");
    expect(html).not.toMatch(/<a[^>]*download/);
    expect(html).not.toContain("/api/cases/report");
  });

  it("offers none for a held case", () => {
    const held = { ...io, cases: [{ ...io.cases[0]!, on_hold: true }] };
    expect(page(held)).not.toMatch(/<button[^>]*>(?:(?!<\/button>).)*Download/s);
  });
});

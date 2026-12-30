// A large file goes on where it stopped (F5.20). Only fetch is faked, and the clock of the waiting.
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { readingWords } from "./files";
import { DROP, uploadInParts, type Progress } from "./upload";

type Call = { method: string; url: string; body?: unknown };
type Reply = "down" | { status?: number; code?: string; json?: unknown };

let calls: string[] = [];
let script: ((c: Call) => Reply)[] = [];

beforeEach(() => {
  calls = [];
  script = [];
  vi.useFakeTimers();
  vi.stubGlobal("fetch", async (url: string, init: RequestInit) => {
    const call = { method: init.method!, url, body: init.body };
    calls.push(`${call.method} ${url}`);
    const next = script.shift();
    if (!next) throw new Error("one call too many: " + calls.join("; "));
    const r = next(call);
    if (r === "down") throw new TypeError("failed to fetch");
    const headers: Record<string, string> = r.code ? { "Cms-Error": r.code } : { "Content-Type": "application/json" };
    return new Response(r.code ? "" : JSON.stringify(r.json), { status: r.status ?? 200, headers });
  });
});
afterEach(() => {
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

const began = (received: number) => () => ({ json: { id: "u1", received, part_size: 4 } });
const done = () => ({ json: { sha256: "ab", alg: "SHA-256" } });

function send(signal = new AbortController().signal, seen: Progress[] = [], file = new Blob(["0123456789"])) {
  return uploadInParts("311/2026", "a.dd", file, "ab", signal, (p) => p && seen.push(p));
}

describe("a large file in parts", () => {
  it("waits when the connection breaks and goes on from what the server has", async () => {
    const seen: Progress[] = [];
    const sizes: number[] = [];
    const part = (received: number) => (c: Call) => {
      sizes.push((c.body as Blob).size);
      return { json: { received } };
    };
    script = [began(0), part(4), () => "down", () => "down", began(4), part(8), part(10), done];
    const result = send(undefined, seen);
    await vi.runAllTimersAsync();
    await expect(result).resolves.toMatchObject({ sha256: "ab" });
    expect(calls).toEqual([
      "POST /api/uploads?case=311%2F2026",
      "POST /api/uploads/u1/part?offset=0",
      "POST /api/uploads/u1/part?offset=4",
      "POST /api/uploads?case=311%2F2026",
      "POST /api/uploads?case=311%2F2026",
      "POST /api/uploads/u1/part?offset=4",
      "POST /api/uploads/u1/part?offset=8",
      "POST /api/uploads/u1/finish",
    ]);
    expect(sizes).toEqual([4, 4, 2]);
    expect(seen.some((p) => p.waiting && p.read === 4)).toBe(true);
    expect(readingWords(seen.find((p) => p.waiting)!)).toMatch(/Waiting for the connection\. 4 bytes of 10 bytes sent\. It goes on by itself\./);
  });

  it("asks again when another window has the upload, and takes a file that is already there", async () => {
    script = [began(0), () => ({ status: 409, code: "upload_offset" }), () => ({ status: 409, code: "upload_busy" }), () => ({ json: { sha256: "ab" } })];
    const result = send();
    await vi.runAllTimersAsync();
    await expect(result).resolves.toMatchObject({ sha256: "ab" });
  });

  it("stops at a refusal and says it", async () => {
    for (const [status, code, words] of [[409, "held", /on hold/], [507, "disk_full", /disk is full/], [401, "", /./]] as const) {
      script = [began(0), () => ({ status, code })];
      await expect(send()).rejects.toThrow(words);
    }
  });

  it("ends when the file on the disk was changed or removed meanwhile: that is no lost connection", async () => {
    const file = new Blob(["0123456789"]);
    const slice = file.slice.bind(file);
    file.slice = (from, to) => {
      const piece = slice(from, to);
      if (from === 4) piece.arrayBuffer = () => Promise.reject(new DOMException("changed", "NotReadableError"));
      return piece;
    };
    script = [began(0), () => ({ json: { received: 4 } })];
    await expect(send(undefined, [], file)).rejects.toThrow("Choose it again");
    expect(calls).toHaveLength(2);
  });

  it("stops when the officer stops it, also while it waits", async () => {
    const stop = new AbortController();
    script = [began(0), () => "down"];
    const result = expect(send(stop.signal)).rejects.toThrow("Pick the same file again to go on.");
    await vi.advanceTimersByTimeAsync(10);
    stop.abort();
    await result;
    expect(calls).toHaveLength(2);
  });

  it("drops the half-sent file on the server when the officer presses Stop, also while the server still has it", async () => {
    const stop = new AbortController();
    script = [began(0), () => "down", () => ({ status: 409, code: "upload_busy" }), () => ({ json: {} })];
    const result = expect(send(stop.signal)).rejects.toThrow(/^Stopped\. No file was taken\.$/);
    await vi.advanceTimersByTimeAsync(10);
    stop.abort(DROP);
    await vi.runAllTimersAsync();
    await result;
    expect(calls.slice(2)).toEqual(["POST /api/uploads/u1/stop", "POST /api/uploads/u1/stop"]);
  });

  it("tells at once a fault of the server before anything was started: waiting does not mend a folder that does not work", async () => {
    script = [() => ({ status: 500 })];
    const result = expect(send()).rejects.toThrow(/server/i);
    await vi.runAllTimersAsync();
    await result;
    expect(calls).toHaveLength(1);
  });
});

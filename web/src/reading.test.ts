// M2 review C1, decided in D-66: the page waits as long as the signing program says that it reads the file, shows
// how far it is, and gives up ten minutes after the reading. Only fetch, the beacon and the clock are faked.
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { readFingerprint, readingWords } from "./files";
import { endSitting, pair, pickFile, stopWaiting } from "./signer";

const SIGNER = "http://127.0.0.1:47615";
let asked: string[] = [];
let beacons: string[] = [];
let poll: unknown;

beforeEach(() => {
  asked = [];
  beacons = [];
  poll = { state: "waiting", reading: true, read: 5, of: 20 };
  vi.useFakeTimers();
  vi.stubGlobal("navigator", { sendBeacon: (url: string) => beacons.push(url) > 0 });
  vi.stubGlobal("fetch", async (url: string, init: RequestInit) => {
    const key = `${init.method ?? "GET"} ${url.replace(SIGNER, "")}`;
    asked.push(key);
    const routes: Record<string, unknown> = {
      "POST /v1/pair": { id: "p1" },
      "GET /v1/pair/p1": { state: "done", session: "s", chain: [], signature: "" },
      "POST /v1/files": { id: "f1" },
      "GET /v1/files/f1": poll,
      "POST /v1/end": {},
      "GET /api/me": { id: "u" },
    };
    if (routes[key] === undefined) throw new TypeError("Failed to fetch");
    return new Response(JSON.stringify(routes[key]), { headers: { "Content-Type": "application/json" } });
  });
});
afterEach(async () => {
  stopWaiting();
  await endSitting();
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

const minutes = (n: number) => vi.advanceTimersByTimeAsync(n * 60_000);

describe("a file that takes long to read", () => {
  it("is waited for as long as the program reads it, with its progress", async () => {
    const shown: unknown[] = [];
    let ended: unknown;
    void pickFile(new AbortController().signal, (p) => shown.push(p)).then((v) => (ended = v), (e) => (ended = e.kind));
    await minutes(65);
    expect(ended).toBeUndefined();
    expect(shown.at(-1)).toEqual({ read: 5, of: 20 });
    poll = { state: "done", name: "disk.e01", size: 20, sha256: "ab" };
    await minutes(1);
    expect(ended).toMatchObject({ name: "disk.e01", sha256: "ab" });
  });

  it("is given up ten minutes after a reading that ended without an answer", async () => {
    let ended: unknown;
    void pickFile(new AbortController().signal).catch((e) => (ended = e.kind));
    await minutes(30);
    poll = { state: "waiting" }; // the reading failed: the officer may pick again
    await minutes(9);
    expect(ended).toBeUndefined();
    await minutes(2);
    expect(ended).toBe("timeout");
  });

  it("is told to stop when the officer cancels", async () => {
    const controller = new AbortController();
    const result = pickFile(controller.signal).catch((e) => e.kind);
    await minutes(20);
    controller.abort();
    expect(await result).toBe("stopped");
    expect(beacons).toEqual([`${SIGNER}/v1/cancel/f1`]);
  });

  it("starts after one question to the server, so that the sign-in's idle time counts from the officer's click", async () => {
    await (async () => {
      const paired = pair("Yw==", new AbortController().signal);
      await minutes(1);
      await paired;
    })();
    asked = [];
    poll = { state: "done", name: "disk.e01", size: 20, sha256: "ab" };
    const read = readFingerprint(new AbortController().signal);
    await minutes(1);
    await read;
    expect(asked.slice(0, 2)).toEqual(["GET /api/me", "POST /v1/files"]);
    // Nothing more is asked of the server while the file is read: an unattended page does not stay signed in.
    expect(asked.filter((a) => a.includes("/api/"))).toHaveLength(1);
  });

  it("is shown in plain words", () => {
    expect(readingWords({ read: 2 * 1024 ** 2, of: 500 * 1024 ** 3 })).toBe("Reading the file: 2.0 MB of 500.0 GB.");
    expect(readingWords(null)).toBe("Pick the file in the signing program's window.");
  });
});

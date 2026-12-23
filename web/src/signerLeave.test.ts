// F2.5 and F2.6: a page that stops waiting tells the signing program, so that no PIN window is left behind; and
// the web sign-in ends when the DSC token is removed (FR-AUTH-05). Only fetch, the beacon and the clock are faked.
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { watchToken } from "./App";
import { pair, pickFile, stopWaiting } from "./signer";

const SIGNER = "http://127.0.0.1:47615";
let asked: string[] = [];
let beacons: string[] = [];
let routes: Record<string, unknown> = {};

beforeEach(() => {
  asked = [];
  beacons = [];
  routes = {
    "POST /v1/pair": { id: "p1" },
    "GET /v1/pair/p1": { state: "waiting" },
    "POST /v1/files": { id: "f1" },
    "GET /v1/files/f1": { state: "done", name: "a", size: 1, sha256: "ab" },
    "GET /v1/token": { removed: false },
  };
  vi.useFakeTimers();
  vi.stubGlobal("navigator", { sendBeacon: (url: string) => beacons.push(url) > 0 });
  vi.stubGlobal("fetch", async (url: string, init: RequestInit) => {
    const key = `${init.method ?? "GET"} ${url.replace(SIGNER, "")}`;
    asked.push(key);
    if (routes[key] === undefined) throw new TypeError("Failed to fetch");
    return new Response(JSON.stringify(routes[key]), { headers: { "Content-Type": "application/json" } });
  });
});
afterEach(() => {
  stopWaiting();
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

describe("a page that stops waiting", () => {
  it("cancels the PIN window when the officer cancels or leaves the screen", async () => {
    const controller = new AbortController();
    const result = pair("Yw==", controller.signal).catch((e) => e.kind);
    await vi.advanceTimersByTimeAsync(2500);
    expect(beacons).toEqual([]);
    controller.abort();
    expect(await result).toBe("stopped");
    expect(beacons).toEqual([`${SIGNER}/v1/cancel/p1`]);
  });

  it("cancels it when the page is closed or loaded again, once", async () => {
    void pair("Yw==", new AbortController().signal).catch(() => {});
    await vi.advanceTimersByTimeAsync(1500);
    stopWaiting(); // what the pagehide listener calls
    stopWaiting();
    expect(beacons).toEqual([`${SIGNER}/v1/cancel/p1`]);
  });

  it("cancels a request whose answer came after the officer left", async () => {
    const controller = new AbortController();
    const result = pair("Yw==", controller.signal).catch((e) => e.kind);
    controller.abort(); // the program has the request, the page does not know its ID yet
    await vi.advanceTimersByTimeAsync(1000);
    expect(await result).toBe("stopped");
    expect(beacons).toEqual([`${SIGNER}/v1/cancel/p1`]);
  });

  it("leaves an answered request alone", async () => {
    const result = pickFile(new AbortController().signal);
    await vi.advanceTimersByTimeAsync(1000);
    await result;
    stopWaiting();
    expect(beacons).toEqual([]);
  });
});

describe("removal of the token while signed in", () => {
  it("is noticed within a few seconds, and told once", async () => {
    const removed = vi.fn();
    const stop = watchToken(removed);
    await vi.advanceTimersByTimeAsync(20_000);
    expect(removed).not.toHaveBeenCalled();
    routes["GET /v1/token"] = { removed: true };
    await vi.advanceTimersByTimeAsync(5_000);
    expect(removed).toHaveBeenCalledTimes(1);
    stop();
  });

  it("is not assumed while the program does not answer, and no longer asked after sign-out", async () => {
    delete routes["GET /v1/token"];
    const removed = vi.fn();
    const stop = watchToken(removed);
    await vi.advanceTimersByTimeAsync(20_000);
    expect(removed).not.toHaveBeenCalled();
    expect(asked.length).toBeGreaterThan(1);
    stop();
    const before = asked.length;
    await vi.advanceTimersByTimeAsync(20_000);
    expect(asked).toHaveLength(before);
  });
});

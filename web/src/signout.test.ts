// M2 review C2: signing out always tells the signing program, also from a page that was loaded again or a second
// tab, which holds no bearer or an old one. Only fetch is faked.
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { signOutEverywhere } from "./App";
import { endSitting, pair } from "./signer";

const SIGNER = "http://127.0.0.1:47615";
let asked: string[] = [];
let routes: Record<string, number> = {};

beforeEach(() => {
  asked = [];
  routes = { "POST signer:/v1/end": 204, "POST signer:/v1/signout": 204, "POST /api/sign-out": 204 };
  vi.useFakeTimers();
  vi.stubGlobal("fetch", async (url: string, init: RequestInit) => {
    const key = `${init.method ?? "GET"} ${url.replace(SIGNER, "signer:")}`;
    asked.push(key);
    if (key === "POST signer:/v1/pair") return Response.json({ id: "p1" });
    if (key === "GET signer:/v1/pair/p1") return Response.json({ state: "done", session: "s", chain: [], signature: "" });
    const status = routes[key];
    if (status === undefined) throw new TypeError("Failed to fetch");
    return new Response(null, { status });
  });
});
afterEach(async () => {
  routes["POST signer:/v1/signout"] = 204;
  await endSitting();
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

const paired = async () => {
  const p = pair("Yw==", new AbortController().signal);
  await vi.advanceTimersByTimeAsync(1000);
  await p;
  asked = [];
};

describe("signing out", () => {
  it("tells the program also from a page that holds no bearer", async () => {
    expect(await signOutEverywhere()).toBe("");
    expect(asked).toEqual(["POST signer:/v1/signout", "POST /api/sign-out"]);
  });

  it("tells it again when the bearer is of an earlier pairing", async () => {
    await paired();
    routes["POST signer:/v1/end"] = 401;
    expect(await signOutEverywhere()).toBe("");
    expect(asked).toEqual(["POST signer:/v1/end", "POST signer:/v1/signout", "POST /api/sign-out"]);
  });

  it("warns nobody when there was no sitting and the program is not running", async () => {
    delete routes["POST signer:/v1/signout"];
    expect(await signOutEverywhere()).toBe("");
  });

  it("warns when the program that had the sitting cannot be told", async () => {
    await paired();
    routes["POST signer:/v1/end"] = 401;
    routes["POST signer:/v1/signout"] = 500;
    expect(await signOutEverywhere()).toContain("Remove your DSC token.");
  });
});

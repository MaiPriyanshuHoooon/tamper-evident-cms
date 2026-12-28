// Only fetch is faked, and the clock where ten minutes would otherwise pass.
import { createElement } from "react";
import { renderToString } from "react-dom/server";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { endedSession, signOutEverywhere } from "./App";
import { errorFor, onSessionEnded, request, type ApiError } from "./api";
import { hideAfter, PinShown, revealPin } from "./reveal";
import revealSource from "./reveal.tsx?raw";
import { signActions, signInWithToken } from "./sign";
import source from "./signer.ts?raw";
import { endSitting, hasSitting, NO_ANSWER, pair, pickFile, stopByOfficer } from "./signer";
import { signInFailure } from "./signin";

const SIGNER = "http://127.0.0.1:47615";
const SECRET = "bearer-secret-123";

interface Call {
  url: string;
  method: string;
  auth?: string;
  body?: Record<string, unknown>;
}
type Reply = { status?: number; json?: unknown; text?: string; headers?: Record<string, string> } | "down";

let calls: Call[] = [];
let routes: Record<string, Reply> = {};
const key = (c: Call) => `${c.method} ${c.url.replace(SIGNER, "signer:")}`;

beforeEach(() => {
  calls = [];
  routes = {
    "POST /api/sign-in/challenge": { json: { id: "ch1", challenge: "Y2hhbGxlbmdl" } },
    "POST signer:/v1/pair": { json: { id: "p1" } },
    "GET signer:/v1/pair/p1": { json: { state: "done", session: SECRET, chain: ["Y2VydA=="], signature: "c2ln" } },
    "POST /api/sign-in": { status: 204 },
    "POST /api/actions/prepare": { json: { id: "a1", content: "Y29udGVudA==" } },
    "POST signer:/v1/sign": { json: { id: "s1" } },
    "GET signer:/v1/sign/s1": { json: { state: "done", signatures: ["c2lnMQ=="], chain: ["Y2VydA=="] } },
    "POST /api/actions/commit": { json: { blocks: [{ block: 48223, code: "ab" }] } },
    "POST signer:/v1/end": { status: 204 },
    "POST /api/sign-out": { status: 204 },
  };
  vi.useFakeTimers();
  vi.stubGlobal("fetch", async (url: string, init: RequestInit & { headers: Record<string, string> }) => {
    const call: Call = { url, method: init.method ?? "GET", auth: init.headers.Authorization, body: init.body ? JSON.parse(String(init.body)) : undefined };
    calls.push(call);
    const reply = routes[key(call)];
    if (reply === undefined) throw new Error(`no route for ${key(call)}`);
    if (reply === "down") throw new TypeError("Failed to fetch");
    const body = reply.json !== undefined ? JSON.stringify(reply.json) : (reply.text ?? null);
    const type = reply.json !== undefined ? "application/json" : "text/plain";
    return new Response(reply.status === 204 ? null : body, { status: reply.status ?? 200, headers: { "Content-Type": type, ...reply.headers } });
  });
});
afterEach(async () => {
  routes["POST signer:/v1/end"] = { status: 204 };
  await endSitting();
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

const signal = () => new AbortController().signal;
/** Lets the fake clock run until the promise settles. */
async function settle<T>(p: Promise<T>): Promise<T> {
  let open = true;
  const done = p.finally(() => (open = false));
  done.catch(() => {});
  while (open) await vi.advanceTimersByTimeAsync(1000);
  return done;
}
const made = () => calls.map(key);
const actions = [{ action: "items.assigned", case_ref: "299/2026", data: { items: [] } }];
const creds = { userId: "rsharma", password: "pw", otp: "482917" };

it("an accepted task without an answer is no error", async () => {
  routes["POST /api/checks/run"] = { status: 202 };
  await expect(request("POST", "/api/checks/run")).resolves.toBeUndefined();
});

describe("sign-in", () => {
  it("takes the server's challenge to the program and the signature back", async () => {
    await settle(signInWithToken(creds, signal(), () => {}));
    expect(made()).toEqual(["POST /api/sign-in/challenge", "POST signer:/v1/pair", "GET signer:/v1/pair/p1", "POST /api/sign-in"]);
    expect(calls[1]?.body).toEqual({ challenge: "Y2hhbGxlbmdl" });
    expect(calls[3]?.body).toEqual({ id: "ch1", user_id: "rsharma", password: "pw", otp: "482917", chain: ["Y2VydA=="], signature: "c2ln" });
  });

  it("locks the token again when the server refuses, with one message for every refusal", async () => {
    routes["POST /api/sign-in"] = { status: 401, text: "no" };
    const error = await settle(signInWithToken(creds, signal(), () => {})).catch((e) => e);
    expect(signInFailure(error)).toEqual({ refused: true, message: "Sign-in was refused. Check your details and try again." });
    expect(made().at(-1)).toBe("POST signer:/v1/end");
    expect(hasSitting()).toBe(false);
  });

  it("says how long to wait after too many tries", () => {
    expect(errorFor(429, "", "30").message).toBe("Too many tries. Try again after 30 seconds.");
    expect(errorFor(429).message).toBe("Too many tries. Try again later.");
  });
});

describe("an answer that is not what was asked for", () => {
  it.each<[string, Reply]>([
    ["a 404", { status: 404, text: "404 page not found" }],
    ["a page that is not data", { text: "<!doctype html>" }],
  ])("does not say that the server could not be reached after %s", async (_name, reply) => {
    routes["GET /api/dashboard"] = reply;
    const error: ApiError = await request("GET", "/api/dashboard").then(() => expect.fail("no error"), (e) => e);
    expect(error.kind).toBe("not_found");
    expect(error.message).not.toContain("could not be reached");
  });

  it("says it could not be reached when the network fails", async () => {
    routes["GET /api/dashboard"] = "down";
    expect(String(await request("GET", "/api/dashboard").catch((e: Error) => e.message))).toContain("could not be reached");
  });
});

describe("a signed action", () => {
  it("is prepared, signed and committed, and only then reported as done", async () => {
    const outcome = await settle(signActions(actions, signal()));
    expect(outcome).toEqual({ ok: true, message: "Saved as block 48223. Signed, awaiting Auditor" });
    expect(made().slice(3)).toEqual(["POST /api/actions/prepare", "POST signer:/v1/sign", "GET signer:/v1/sign/s1", "POST /api/actions/commit"]);
    expect(calls.at(-1)?.body).toEqual({ actions: [{ id: "a1", chain: ["Y2VydA=="], signature: "c2lnMQ==" }] });
  });

  const fails: [string, string, Reply, string][] = [
    ["cancel in the program", "GET signer:/v1/sign/s1", { json: { state: "cancelled" } }, "You cancelled"],
    ["no sitting (401)", "POST signer:/v1/sign", { status: 401, text: "x" }, "no sitting"],
    ["one already waiting (409)", "POST signer:/v1/sign", { status: 409, text: "x" }, "already waiting"],
    ["a refusal with its text (422)", "POST signer:/v1/sign", { status: 422, text: "content for another officer" }, "content for another officer"],
    ["a silent program", "POST signer:/v1/sign", "down", NO_ANSWER],
  ];
  it.each(fails)("saves nothing on %s", async (_name, route, reply, words) => {
    routes[route] = reply;
    const outcome = await settle(signActions(actions, signal()));
    expect(outcome.ok).toBe(false);
    expect(outcome.message).toContain("Nothing was saved.");
    expect(outcome.message).toContain(words);
    expect(made()).not.toContain("POST /api/actions/commit");
  });

  it("is not done when the server refuses the commit", async () => {
    routes["POST /api/actions/commit"] = { status: 409, text: "the case changed" };
    const outcome = await settle(signActions(actions, signal()));
    expect(outcome.ok).toBe(false);
    expect(outcome.message).toContain("the case changed");
    expect(outcome.message).toContain("Nothing was saved.");
  });
});

describe("several cases signed with one click (D-19)", () => {
  const two = ["299/2026", "305/2026"].map((case_ref) => ({ action: "items.assigned", case_ref, data: { items: [] } }));
  const commits = () => calls.filter((c) => c.url.includes("commit"));
  beforeEach(() => {
    routes["GET signer:/v1/sign/s1"] = { json: { state: "done", signatures: ["c2lnMQ==", "c2lnMg=="], chain: ["Y2VydA=="] } };
    routes["POST /api/actions/commit"] = { json: { blocks: [{ block: 48223, code: "ab" }, { block: 48224, code: "cd" }] } };
  });

  it("sends one request with every signature, after all of them exist", async () => {
    const outcome = await settle(signActions(two, signal()));
    expect(outcome).toEqual({ ok: true, message: "Saved as block 48223, 48224. Signed, awaiting Auditor" });
    expect(commits()).toHaveLength(1);
    expect(commits()[0]?.url).toBe("/api/actions/commit");
    expect(commits()[0]?.body).toEqual({
      actions: [
        { id: "a1", chain: ["Y2VydA=="], signature: "c2lnMQ==" },
        { id: "a1", chain: ["Y2VydA=="], signature: "c2lnMg==" },
      ],
    });
    expect(made().indexOf("POST /api/actions/commit")).toBeGreaterThan(made().indexOf("GET signer:/v1/sign/s1"));
  });

  it("sends nothing when the program returns a signature for only some", async () => {
    routes["GET signer:/v1/sign/s1"] = { json: { state: "done", signatures: ["c2lnMQ=="], chain: ["Y2VydA=="] } };
    const outcome = await settle(signActions(two, signal()));
    expect(outcome.ok).toBe(false);
    expect(outcome.message).toContain("Nothing was saved.");
    expect(commits()).toHaveLength(0);
  });

  it.each<[string, Reply]>([
    ["no answer", "down"],
    ["a server error", { status: 500, text: "x" }],
    ["fewer blocks than actions", { json: { blocks: [{ block: 48223, code: "ab" }] } }],
  ])("does not say that nothing was saved after %s to the commit", async (_name, reply) => {
    routes["POST /api/actions/commit"] = reply;
    const outcome = await settle(signActions(two, signal()));
    expect(outcome.ok).toBe(false);
    expect(outcome.message).toContain("It is not known whether this was saved. Check the custody history before you sign again.");
    expect(outcome.message).not.toContain("Nothing was saved");
  });
});

describe("polling", () => {
  const waiting = () => (routes["GET signer:/v1/pair/p1"] = { json: { state: "waiting" } });

  it("stops when the page is left", async () => {
    waiting();
    const controller = new AbortController();
    const result = pair("Yw==", controller.signal).catch((e) => e.kind);
    await vi.advanceTimersByTimeAsync(3500);
    const asked = calls.length;
    expect(asked).toBe(4);
    controller.abort();
    expect(await result).toBe("stopped");
    await vi.advanceTimersByTimeAsync(60_000);
    expect(calls).toHaveLength(asked);
  });

  it("stops when the officer says that the window was closed, and can start again", async () => {
    routes["GET signer:/v1/pair/p1"] = { json: { state: "waiting" } };
    const beacon = vi.fn();
    vi.stubGlobal("navigator", { sendBeacon: beacon });
    const first = pair("Y2g=", new AbortController().signal).catch((e) => e);
    await vi.advanceTimersByTimeAsync(3000);
    stopByOfficer();
    expect(await first).toMatchObject({ kind: "stopped", message: "Stopped. You can start again." });
    expect(beacon).toHaveBeenCalledWith(`${SIGNER}/v1/cancel/p1`);
    routes["GET signer:/v1/pair/p1"] = { json: { state: "done", session: SECRET, chain: [], signature: "c2ln" } };
    const second = pair("Y2g=", new AbortController().signal);
    await vi.advanceTimersByTimeAsync(1000);
    await expect(second).resolves.toMatchObject({ signature: "c2ln" });
  });

  it("gives up after ten minutes", async () => {
    waiting();
    expect(await settle(pair("Yw==", signal()).catch((e) => e.kind))).toBe("timeout");
    expect(calls.length).toBeGreaterThan(590);
    expect(calls.length).toBeLessThanOrEqual(601);
  });

  it("returns the picked file with its name, size and fingerprint", async () => {
    await settle(pair("Yw==", signal()));
    routes["POST signer:/v1/files"] = { json: { id: "f1" } };
    routes["GET signer:/v1/files/f1"] = { json: { state: "done", name: "a.pdf", size: 12, sha256: "ab12" } };
    expect(await settle(pickFile(signal()))).toEqual({ name: "a.pdf", size: 12, sha256: "ab12", content: "/v1/files/f1/content" });
  });
});

describe("the bearer", () => {
  it("goes only to the signing program, only in the header", async () => {
    await settle(signActions(actions, signal()));
    for (const c of calls) {
      expect(c.url).not.toContain(SECRET);
      expect(JSON.stringify(c.body ?? {})).not.toContain(SECRET);
      if (!c.url.startsWith(SIGNER)) expect(c.auth).toBeUndefined();
    }
    expect(calls.find((c) => key(c) === "POST signer:/v1/sign")?.auth).toBe(`Bearer ${SECRET}`);
  });

  it("is never stored or logged", () => {
    expect(source).not.toMatch(/localStorage|sessionStorage|indexedDB|document\.cookie|console\./);
  });
});

describe("sign-out", () => {
  it("ends the sitting and then the session", async () => {
    await settle(pair("Yw==", signal()));
    expect(await signOutEverywhere()).toBe("");
    expect(made().slice(-2)).toEqual(["POST signer:/v1/end", "POST /api/sign-out"]);
    expect(hasSitting()).toBe(false);
  });

  it("still signs out of the server when the program does not answer", async () => {
    await settle(pair("Yw==", signal()));
    routes["POST signer:/v1/end"] = "down";
    const warning = await signOutEverywhere();
    expect(warning).toContain(NO_ANSWER);
    expect(warning).toContain("Remove your DSC token");
    expect(made().at(-1)).toBe("POST /api/sign-out");
    expect(hasSitting()).toBe(false);
  });
});

describe("a session that has ended", () => {
  const listen = () => {
    const ended = vi.fn();
    onSessionEnded(ended);
    return ended;
  };
  afterEach(() => onSessionEnded(() => {}));

  it.each(["/api/dashboard", "/api/actions/prepare", "/api/files"])("is told to the page after a 401 from %s", async (path) => {
    const ended = listen();
    routes[`GET ${path}`] = { status: 401, text: "no" };
    await request("GET", path).catch(() => {});
    expect(ended).toHaveBeenCalledOnce();
  });

  it("is not assumed from a refused sign-in, the first question or another refusal", async () => {
    const ended = listen();
    routes["POST /api/sign-in"] = { status: 401, text: "no" };
    routes["GET /api/me"] = { status: 401, text: "no" };
    routes["GET /api/dashboard"] = { status: 403, text: "no" };
    await request("POST", "/api/sign-in").catch(() => {});
    await request("GET", "/api/me").catch(() => {});
    await request("GET", "/api/dashboard").catch(() => {});
    expect(ended).not.toHaveBeenCalled();
  });

  it("locks the token and says so, and says when typed text is lost", async () => {
    await settle(pair("Yw==", signal()));
    expect(await endedSession(false)).toBe("Your sign-in has ended. Sign in again.");
    expect(made().at(-1)).toBe("POST signer:/v1/end");
    expect(hasSitting()).toBe(false);
    expect(await endedSession(true)).toBe("Your sign-in has ended. Sign in again. What you typed in New case is lost.");
  });

  it("tells the officer to remove the token when the program does not answer", async () => {
    await settle(pair("Yw==", signal()));
    routes["POST signer:/v1/end"] = "down";
    expect(await endedSession(false)).toContain("Remove your DSC token.");
  });

  it("counts as signed out when Sign out is selected", async () => {
    const ended = listen();
    routes["POST /api/sign-out"] = { status: 401, text: "no" };
    expect(await signOutEverywhere()).toBe("");
    expect(ended).not.toHaveBeenCalled();
  });

  it("is still an error when sign-out fails otherwise", async () => {
    routes["POST /api/sign-out"] = { status: 500, text: "x" };
    await expect(signOutEverywhere()).rejects.toThrow("server reported an error");
  });
});

describe("revealing a lock PIN", () => {
  // "25é8" as the bytes the server sends, in standard base64.
  const secret = "25é8";
  const encoded = btoa(String.fromCharCode(...new TextEncoder().encode(secret)));
  beforeEach(() => {
    routes["POST /api/actions/a1/reveal"] = { json: { block: 48230, code: "ab", secret: encoded } };
  });
  const reveal = () => settle(revealPin("318/2026", "A", signal()));

  it("prepares, signs and asks on the reveal's own endpoint, never on the general commit", async () => {
    expect(await reveal()).toEqual({ ok: true, secret });
    expect(made().slice(3)).toEqual(["POST /api/actions/prepare", "POST signer:/v1/sign", "GET signer:/v1/sign/s1", "POST /api/actions/a1/reveal"]);
    expect(calls.find((c) => c.url === "/api/actions/prepare")?.body).toEqual({ action: "secret.revealed", case_ref: "318/2026", data: { items: ["A"] } });
    expect(calls.at(-1)?.body).toEqual({ chain: ["Y2VydA=="], signature: "c2lnMQ==" });
    for (const c of calls) expect(c.url + JSON.stringify(c.body ?? {})).not.toContain(secret);
  });

  it.each<[string, Record<string, unknown>]>([
    ["no secret", { block: 48230, code: "ab" }],
    ["a null secret", { block: 48230, code: "ab", secret: null }],
    ["a secret that is not readable", { block: 48230, code: "ab", secret: "@@not base64@@" }],
  ])("says that the reveal is saved and the PIN could not be read, for %s", async (_name, json) => {
    routes["POST /api/actions/a1/reveal"] = { json };
    expect(await reveal()).toEqual({ ok: false, message: "The reveal was saved as block 48230, but the lock PIN could not be read. Tell your administrator." });
  });

  it("saves nothing when the officer cancels in the program", async () => {
    routes["GET signer:/v1/sign/s1"] = { json: { state: "cancelled" } };
    const out = await reveal();
    expect(out).toMatchObject({ ok: false, message: expect.stringContaining("Nothing was saved. You cancelled") });
    expect(made()).not.toContain("POST /api/actions/a1/reveal");
  });

  it("says nothing was saved when the server refuses", async () => {
    routes["POST /api/actions/a1/reveal"] = { status: 409, text: "out of order" };
    expect(await reveal()).toMatchObject({ ok: false, message: expect.stringContaining("Nothing was saved.") });
  });

  it.each<[string, Reply]>([
    ["no answer", "down"],
    ["a server error", { status: 500, text: "x" }],
  ])("does not say whether it was saved after %s", async (_name, reply) => {
    routes["POST /api/actions/a1/reveal"] = reply;
    expect(await reveal()).toMatchObject({ ok: false, message: expect.stringContaining("It is not known whether the reveal was saved.") });
  });

  it("never puts the secret in an error text", async () => {
    // An answer cut off in the middle: the parse error would quote it.
    routes["POST /api/actions/a1/reveal"] = { text: `{"block":1,"secret":"${encoded}`, headers: { "Content-Type": "application/json" } };
    const out = JSON.stringify(await reveal());
    expect(out).not.toContain(encoded);
    expect(out).not.toContain(secret);
  });
});

describe("a shown lock PIN", () => {
  const page = () => new EventTarget();

  it("is hidden after 60 seconds, not before", async () => {
    const hide = vi.fn();
    hideAfter(hide, page());
    await vi.advanceTimersByTimeAsync(59_999);
    expect(hide).not.toHaveBeenCalled();
    await vi.advanceTimersByTimeAsync(1);
    expect(hide).toHaveBeenCalledOnce();
  });

  it.each(["pagehide", "hashchange"])("is hidden on %s", (event) => {
    const hide = vi.fn();
    const target = page();
    hideAfter(hide, target);
    target.dispatchEvent(new Event(event));
    expect(hide).toHaveBeenCalledOnce();
  });

  it("leaves no timer or listener once it is hidden", async () => {
    const hide = vi.fn();
    const target = page();
    hideAfter(hide, target)();
    target.dispatchEvent(new Event("pagehide"));
    await vi.advanceTimersByTimeAsync(120_000);
    expect(hide).not.toHaveBeenCalled();
  });

  it("is shown with a Hide button, and never stored or logged", () => {
    const html = renderToString(createElement(PinShown, { secret: "1478", onHide: () => {} }));
    expect(html).toContain("1478");
    expect(html).toContain(">Hide</button>");
    expect(html).toContain("row by row");
    expect(revealSource).not.toMatch(/localStorage|sessionStorage|indexedDB|document\.cookie|console\.|location\.|history\./);
  });
});

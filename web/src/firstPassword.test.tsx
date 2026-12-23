// F5.6: each officer's first password and authenticator (FR-AUTH-01, D-44;
// SDS §11 and §12; installation guide §11.3; user guide 1.0). The answers below
// were taken from the real endpoints of server/internal/api/setup.go on
// 2026-12-23. The Auditor's pages use the same screen and the same addresses on
// their own server (SDS §11.1).
//
// Under test, in ./firstPassword:
//   passwordProblem(password) -> "" or the words why it may not be set
//   beginSetUp({ userId, password }, signal) -> { setupId, secret, otpauth }
//     rejects with an Error whose message is shown as it is
//   confirmSetUp(setupId, otp) -> { ok, message }
//   FirstPasswordView({ state })
//   nextSetUp(state, event) -> state, where
//     state: { stage: "form", error? } | { stage: "authenticator", userId, setupId, secret, otpauth, error? }
//            | { stage: "done" }
//     event: { type: "shown", userId, setupId, secret, otpauth } | { type: "refused", message }
//            | { type: "confirmed" } | { type: "left" }
import { renderToString } from "react-dom/server";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { AppView } from "./App";
import { beginSetUp, confirmSetUp, FirstPasswordView, nextSetUp, passwordProblem } from "./firstPassword";
import { endSitting, pair, SignerError, NO_ANSWER } from "./signer";
import { SignInForm } from "./signin";

vi.mock("./signer", async (actual) => ({
  ...(await actual<typeof import("./signer")>()),
  hasSitting: () => false,
  pair: vi.fn(),
  endSitting: vi.fn(),
}));

const html = (el: React.ReactElement) => renderToString(el).replaceAll("<!-- -->", "");
const text = (s: string) => s.replace(/<[^>]*>/g, " ").replace(/\s+/g, " ");
const signal = () => new AbortController().signal;
const noop = () => {};

const secret = "NMLK7ZBZX43IMPPEI4RB7VK3ZI6CS32K";
const otpauth = `otpauth://totp/CMS:u-sa?algorithm=SHA1&digits=6&issuer=CMS&period=30&secret=${secret}`;
const setupId = "30113b9257e748a3b99b737daa8e449e191f23d7c96a405fe9c5b76e06ba96bf";
const password = "  Fir5t-Officer-Secret!";
const who = { userId: "u-sa", password };

const CHALLENGE = "POST /api/setup/challenge";
const ACCOUNT = "POST /api/setup/account";
const CONFIRM = "POST /api/setup/account/confirm";

let log: string[] = [];
let sent: { path: string; body: unknown }[] = [];

beforeEach(() => {
  log = [];
  sent = [];
  vi.mocked(pair).mockReset().mockImplementation(async () => {
    log.push("pair");
    return { chain: ["CERT"], signature: "PAIRSIG" };
  });
  vi.mocked(endSitting).mockReset().mockImplementation(async () => {
    log.push("end");
  });
});
afterEach(() => vi.unstubAllGlobals());

type Answer = [status: number, body?: unknown, headers?: Record<string, string>];
function server(answers: Record<string, Answer> = {}) {
  const all: Record<string, Answer> = {
    [CHALLENGE]: [200, { id: "ch1", challenge: "Q0hBTExFTkdF" }],
    [ACCOUNT]: [200, { setup_id: setupId, secret, otpauth }],
    [CONFIRM]: [204],
    ...answers,
  };
  vi.stubGlobal("fetch", async (path: string, init: RequestInit) => {
    const call = `${init.method ?? "GET"} ${path}`;
    log.push(call);
    sent.push({ path, body: init.body ? JSON.parse(init.body as string) : undefined });
    const [status, body, headers] = all[call] ?? [404];
    const json = typeof body === "object";
    return new Response(status === 204 ? null : json ? JSON.stringify(body) : (body as string), {
      status,
      headers: { "Content-Type": json ? "application/json" : "text/plain", ...headers },
    });
  });
}

describe("how an officer gets there", () => {
  const signedOut = (hash: string) => html(<AppView session={{ state: "signed_out" }} hash={hash} onSignedIn={noop} onSignOut={noop} />);

  it("has a link on the sign-in page", () => {
    expect(html(<SignInForm error="" onSubmit={noop} />)).toContain('href="#/first-password"');
  });

  it("offers installation on the sign-in page only while it is open", () => {
    expect(html(<SignInForm error="" onSubmit={noop} />)).not.toContain("#/installation");
    expect(html(<SignInForm error="" onSubmit={noop} installationOpen />)).toContain('href="#/installation"');
  });

  it("opens the first-password screen without a sign-in", () => {
    const out = signedOut("#/first-password");
    expect(out).toContain('autoComplete="new-password"');
    expect(out).not.toContain('name="otp"');
    expect(out).toContain('href="#/"');
  });

  it("opens the installation screen without a sign-in, and shows nothing until the server has answered", () => {
    const out = signedOut("#/installation");
    expect(out).not.toContain('name="password"');
    expect(out).not.toContain("<input");
    expect(out).not.toContain("<ol");
    expect(out).toContain("Loading");
  });
});

describe("the password rules, as the server has them (server/internal/auth/password.go)", () => {
  it("takes at least 12 characters, a letter of any script counting once", () => {
    expect(passwordProblem("a".repeat(11))).toMatch(/12 characters/);
    expect(passwordProblem("a".repeat(12))).toBe("");
    expect(passwordProblem("क".repeat(12))).toBe("");
    // Six characters outside the basic plane are twelve UTF-16 units but six characters.
    expect(passwordProblem("\u{1F511}".repeat(6))).toMatch(/12 characters/);
  });

  it("takes at most 1024 bytes", () => {
    expect(passwordProblem("a".repeat(1024))).toBe("");
    expect(passwordProblem("a".repeat(1025))).toMatch(/1024|too long/i);
    expect(passwordProblem("क".repeat(342))).toMatch(/1024|too long/i); // 1026 bytes
  });

  it("are said before the attempt, with the warning that it cannot be replaced", () => {
    const out = text(html(<FirstPasswordView state={{ stage: "form" }} />));
    expect(out).toMatch(/at least 12 characters/i);
    expect(out).toMatch(/cannot be (changed|replaced)/i);
    expect(out).toMatch(/signing program/i);
  });

  it("stop a password that would be refused before anything is sent", async () => {
    server();
    await expect(beginSetUp({ userId: "u-sa", password: "short" }, signal())).rejects.toThrow("12 characters");
    expect(log).toEqual([]);
  });
});

describe("naming the account and showing the DSC", () => {
  it("has the token sign the server's challenge, sends it with the account, then locks the token", async () => {
    server();
    const shown = await beginSetUp({ userId: " u-sa ", password }, signal());
    expect(shown).toMatchObject({ setupId, secret, otpauth });
    expect(log.filter((c) => c !== "end")).toEqual([CHALLENGE, "pair", ACCOUNT]);
    expect(vi.mocked(pair).mock.calls[0]?.[0]).toBe("Q0hBTExFTkdF");
    // The user ID is trimmed, as at sign-in. The password is taken as typed.
    expect(sent.at(-1)?.body).toEqual({ id: "ch1", user_id: "u-sa", password, chain: ["CERT"], signature: "PAIRSIG" });
    expect(log.lastIndexOf("end")).toBeGreaterThan(log.indexOf("pair"));
  });

  // The server answers an unknown user, a wrong or cancelled certificate and an
  // account that is set up with the same status and body.
  it("shows one refusal for all that must not be told apart, and says what to check", async () => {
    server({ [ACCOUNT]: [401, "set-up refused\n"] });
    const failure = await beginSetUp(who, signal()).then(() => "", (e: Error) => e.message);
    expect(failure).toMatch(/refused/i);
    expect(failure).toMatch(/user ID/i);
    expect(failure).toMatch(/token|DSC/);
    expect(failure).toMatch(/password (before|already)/i);
    expect(failure).not.toMatch(/signed out/i);
    expect(log).toContain("end");
  });

  it("says how long to wait when the limit is reached", async () => {
    server({ [ACCOUNT]: [429, "too many attempts\n", { "Retry-After": "900" }] });
    await expect(beginSetUp(who, signal())).rejects.toThrow(/Too many tries.*900 seconds/);
  });

  it("asks the server nothing more when the signing program does not answer", async () => {
    server();
    vi.mocked(pair).mockRejectedValue(new SignerError("unreachable", NO_ANSWER));
    await expect(beginSetUp(who, signal())).rejects.toThrow(NO_ANSWER);
    expect(log).not.toContain(ACCOUNT);
  });
});

describe("adding the authenticator", () => {
  const state = { stage: "authenticator" as const, userId: "u-sa", setupId, secret, otpauth };

  it("shows the key as text and as an otpauth link, and asks for the code", () => {
    const out = html(<FirstPasswordView state={state} />);
    expect(text(out).replaceAll(" ", "")).toContain(secret);
    expect(out).toContain(`href="${otpauth.replaceAll("&", "&amp;")}"`);
    expect(out).toContain('name="otp"');
    expect(out).toContain('autoComplete="one-time-code"');
    expect(out).toContain('pattern="[0-9]{6}"');
    // Nothing of it goes to another place to be drawn.
    expect(out).not.toMatch(/(src|href)="(https?:)?\/\//);
    expect(out).not.toContain(setupId);
    expect(out).not.toContain(password.trim());
  });

  it("says that the key is shown once, how long it holds, and lets the officer start again", () => {
    const out = text(html(<FirstPasswordView state={state} />));
    expect(out).toMatch(/only once|shown once/i);
    expect(out).toMatch(/10 minutes/);
    expect(out).toMatch(/(five|5) wrong codes/i);
    expect(out).toMatch(/start again/i);
  });

  it("confirms with the code", async () => {
    server();
    expect(await confirmSetUp(setupId, "123456")).toMatchObject({ ok: true });
    expect(sent).toEqual([{ path: "/api/setup/account/confirm", body: { setup_id: setupId, otp: "123456" } }]);
  });

  // A wrong code, an expired or replaced set-up and a sixth try look alike.
  it("gives one refusal for a wrong code and an expired set-up", async () => {
    server({ [CONFIRM]: [401, "set-up refused\n"] });
    const outcome = await confirmSetUp(setupId, "000000");
    expect(outcome.ok).toBe(false);
    expect(outcome.message).toMatch(/refused/i);
    expect(outcome.message).toMatch(/code/i);
    expect(outcome.message).toMatch(/start again/i);
    expect(outcome.message).not.toMatch(/signed out/i);
  });

  it("does not report success when the server failed", async () => {
    server({ [CONFIRM]: [500, "Internal Server Error\n"] });
    expect(await confirmSetUp(setupId, "123456")).toMatchObject({ ok: false });
  });

  it("keeps the key on the page after a refused code, with the words", () => {
    const after = nextSetUp(state, { type: "refused", message: "Set-up was refused." });
    expect(after).toMatchObject({ stage: "authenticator", secret, error: "Set-up was refused." });
    expect(html(<FirstPasswordView state={after} />)).toContain("Set-up was refused.");
  });
});

describe("after it", () => {
  const form = { stage: "form" as const };
  const shown = nextSetUp(form, { type: "shown", userId: "u-sa", setupId, secret, otpauth });

  it("leads to sign-in, and says to wait for the next code", () => {
    const done = nextSetUp(shown, { type: "confirmed" });
    expect(done.stage).toBe("done");
    const out = html(<FirstPasswordView state={done} />);
    expect(out).toContain('href="#/"');
    expect(text(out)).toMatch(/next code/i);
  });

  it.each(["confirmed", "left"] as const)("holds no key any more after the officer has %s", (type) => {
    expect(JSON.stringify(shown)).toContain(secret);
    const after = nextSetUp(shown, { type });
    expect(JSON.stringify(after)).not.toContain(secret);
    expect(JSON.stringify(after)).not.toContain(setupId);
  });

  it("keeps no secret in the browser's storage, its cookies or its address (NFR-SEC-01)", async () => {
    const written: unknown[] = [];
    const record = (...v: unknown[]) => void written.push(...v);
    const storage = { setItem: record, getItem: () => null, removeItem: () => {} };
    vi.stubGlobal("localStorage", storage);
    vi.stubGlobal("sessionStorage", storage);
    vi.stubGlobal("indexedDB", { open: record });
    vi.stubGlobal("document", { set cookie(v: string) { record(v); } });
    vi.stubGlobal("history", { pushState: record, replaceState: record });
    const location = { set hash(v: string) { record(v); }, set href(v: string) { record(v); }, set search(v: string) { record(v); }, assign: record, replace: record };
    vi.stubGlobal("location", location);
    vi.stubGlobal("window", { location, localStorage: storage, sessionStorage: storage });
    server();
    await beginSetUp(who, signal());
    await confirmSetUp(setupId, "123456");
    const kept = JSON.stringify([written, sent.map((s) => s.path)]);
    for (const value of [secret, password.trim(), setupId, "123456", "PAIRSIG"]) expect(kept).not.toContain(value);
    // Only the server's own addresses are used.
    for (const s of sent) expect(s.path).toMatch(/^\/api\/setup\/[a-z/]+$/);
  });
});

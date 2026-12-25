// F2.10 (D-75): a forgotten password or a lost authenticator, set anew by the officer alone. Only fetch and the
// signing program are faked.
import { renderToString } from "react-dom/server";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { AppView } from "./App";
import { beginRenewal, confirmRenewal, RenewView } from "./renew";
import { endSitting, pair, sign } from "./signer";
import { SignInForm } from "./signin";

vi.mock("./signer", async (actual) => ({
  ...(await actual<typeof import("./signer")>()),
  hasSitting: () => false,
  pair: vi.fn(),
  sign: vi.fn(),
  endSitting: vi.fn(),
}));

const html = (el: React.ReactElement) => renderToString(el).replaceAll("<!-- -->", "");
const text = (s: string) => s.replace(/<[^>]*>/g, " ").replace(/\s+/g, " ");
const signal = () => new AbortController().signal;
const noop = () => {};

const CHALLENGE = "POST /api/setup/renew/challenge";
const RENEW = "POST /api/setup/renew";
const CONFIRM = "POST /api/setup/renew/confirm";
const secret = "NMLK7ZBZX43IMPPEI4RB7VK3ZI6CS32K";
const otpauth = `otpauth://totp/CMS:u-an?secret=${secret}`;

let log: string[] = [];
let sent: Record<string, unknown> = {};

beforeEach(() => {
  log = [];
  sent = {};
  vi.mocked(pair).mockReset().mockImplementation(async () => (log.push("pair"), { chain: ["CERT"], signature: "PAIRSIG" }));
  vi.mocked(sign).mockReset().mockImplementation(async (contents) => (log.push(`sign ${contents.join()}`), { chain: ["CERT"], signatures: ["CONTENTSIG"] }));
  vi.mocked(endSitting).mockReset().mockImplementation(async () => void log.push("end"));
});
afterEach(() => vi.unstubAllGlobals());

type Answer = [status: number, body?: unknown];
function server(answers: Record<string, Answer> = {}) {
  const all: Record<string, Answer> = { [CHALLENGE]: [200, { id: "ch1", challenge: "Q0g=" }], [CONFIRM]: [204], ...answers };
  vi.stubGlobal("fetch", async (path: string, init: RequestInit) => {
    const call = `${init.method ?? "GET"} ${path}`;
    log.push(call);
    if (init.body) sent[call] = JSON.parse(init.body as string);
    const [status, body] = all[call] ?? [404];
    const json = typeof body === "object";
    return new Response(status === 204 ? null : json ? JSON.stringify(body) : (body as string), {
      status,
      headers: { "Content-Type": json ? "application/json" : "text/plain" },
    });
  });
}

const newPassword = { userId: " u-an ", factor: "password" as const, password: "a long new password 9", otp: "123456" };

describe("a new password", () => {
  it("is signed with the DSC and stored, and the token is locked", async () => {
    server({ [RENEW]: [200, { renew_id: "r1", content: "Q09OVEVOVA==" }] });
    await expect(beginRenewal(newPassword, signal())).resolves.toEqual({});
    expect(log).toEqual([CHALLENGE, "pair", RENEW, "sign Q09OVEVOVA==", CONFIRM, "end"]);
    expect(sent[RENEW]).toEqual({ id: "ch1", user_id: "u-an", factor: "password", password: newPassword.password, otp: "123456", chain: ["CERT"], signature: "PAIRSIG" });
    expect(sent[CONFIRM]).toEqual({ renew_id: "r1", otp: "", signature: "CONTENTSIG" });
  });

  it("is stored at once where the server has nothing to sign (the Auditor server)", async () => {
    server({ [RENEW]: [204] });
    await expect(beginRenewal(newPassword, signal())).resolves.toEqual({});
    expect(log).toEqual([CHALLENGE, "pair", RENEW, "end"]);
  });

  it("is refused without saying which detail was wrong", async () => {
    server({ [RENEW]: [401, "set-up refused"] });
    await expect(beginRenewal(newPassword, signal())).rejects.toThrow(/refused/i);
    expect(log.at(-1)).toBe("end");
  });

  it("is checked before anything is sent", async () => {
    server();
    await expect(beginRenewal({ ...newPassword, password: "short" }, signal())).rejects.toThrow("at least 12");
    expect(log).toEqual([]);
  });
});

describe("a new authenticator", () => {
  it("shows the new key and stores it with a code of it and the signature", async () => {
    server({ [RENEW]: [200, { renew_id: "r2", content: "Qw==", secret, otpauth }] });
    const shown = await beginRenewal({ userId: "u-an", factor: "authenticator", password: "present password 1", otp: "" }, signal());
    expect(shown).toEqual({ renewId: "r2", secret, otpauth, signature: "CONTENTSIG" });
    expect(log).toEqual([CHALLENGE, "pair", RENEW, "sign Qw==", "end"]);
    await expect(confirmRenewal("r2", "654321", "CONTENTSIG")).resolves.toMatchObject({ ok: true });
    expect(sent[CONFIRM]).toEqual({ renew_id: "r2", otp: "654321", signature: "CONTENTSIG" });
  });
});

describe("the screen", () => {
  it("is reached from the sign-in page and explains the three cases", () => {
    expect(html(<SignInForm error="" onSubmit={noop} />)).toMatch(/<a href="#\/forgot">Forgot password or lost phone\?<\/a>/);
    const page = text(html(<AppView session={{ state: "signed_out" }} hash="#/forgot" onSignedIn={noop} onSignOut={noop} />));
    for (const words of ["I forgot my password", "I lost my phone", "I have lost both", "Two other officers"]) expect(page).toContain(words);
  });

  it("asks only for what is kept and what is new", () => {
    const password = html(<RenewView state={{ stage: "form" }} factor="password" />);
    expect(password).toContain("New password");
    expect(password).toContain('name="otp"');
    const device = html(<RenewView state={{ stage: "form" }} factor="authenticator" />);
    expect(device).toContain("Your present password");
    expect(device).not.toContain('name="otp"');
    const both = html(<RenewView state={{ stage: "form" }} factor="both" />);
    expect(both).not.toContain("<input name=");
  });

  it("shows the new key with its QR code", () => {
    const page = html(<RenewView state={{ stage: "authenticator", renewId: "r2", secret, otpauth, signature: "s" }} factor="authenticator" />);
    expect(page).toContain("QR code of your authenticator key");
    expect(text(page)).toContain("NMLK 7ZBZ");
  });
});

it("tells the officer at the next sign-in", () => {
  const me = { user_id: "u-an", name: "A", role: "analyst" as const, secrets_changed: JSON.stringify([{ factor: "authenticator", at: "2026-12-25T10:00:00Z", block: 88 }]) };
  const page = text(html(<AppView session={{ state: "ok", me }} hash="#/" onSignedIn={noop} onSignOut={noop} screens={{}} />));
  expect(page).toContain("Your authenticator device was changed on 25 Dec 2026");
  expect(page).toContain("ledger block #88");
});

// F2.9 (FR-ADM-04, FR-AUTH-01): a forgotten password or a lost authenticator. The Super Admin proposes on the
// users page, a second officer confirms from the waiting list, the officer sets up again.
import { renderToString } from "react-dom/server";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { AppView } from "./App";
import { prepareReset } from "./api";
import { NoticesView } from "./auditor/screens";
import { FirstPasswordView, setNewPassword } from "./firstPassword";
import { endSitting, pair } from "./signer";
import { ResetForm } from "./userChange";
import { UserChangeView } from "./waiting";

vi.mock("./signer", async (actual) => ({
  ...(await actual<typeof import("./signer")>()),
  hasSitting: () => false,
  pair: vi.fn(),
  endSitting: vi.fn(),
}));

const html = (el: React.ReactElement) => renderToString(el).replaceAll("<!-- -->", "");
const text = (s: string) => s.replace(/<[^>]*>/g, " ").replace(/\s+/g, " ");

let sent: { path: string; body: unknown }[] = [];
beforeEach(() => {
  sent = [];
  vi.mocked(pair).mockReset().mockResolvedValue({ chain: ["CERT"], signature: "PAIRSIG" });
  vi.mocked(endSitting).mockReset().mockResolvedValue(undefined);
  vi.stubGlobal("fetch", async (path: string, init: RequestInit) => {
    sent.push({ path, body: init.body ? JSON.parse(init.body as string) : undefined });
    if (path === "/api/setup/account") return new Response(null, { status: 204 });
    return new Response(JSON.stringify({ id: "ch1", challenge: "Q0hBTExFTkdF", content: "e30=" }), { headers: { "Content-Type": "application/json" } });
  });
});
afterEach(() => vi.unstubAllGlobals());

const users = [
  { user_id: "u-an", name: "Asha Verma", role: "analyst" as const, certificate: "registered" as const, active: true },
  { user_id: "u-off", name: "Closed Account", role: "analyst" as const, certificate: "registered" as const, active: false },
];

describe("the proposal", () => {
  it("is on the users page, asks what is reset and why, and offers no closed account", () => {
    const out = html(<ResetForm users={users} />);
    for (const words of ["Reset a sign-in", "Asha Verma", "Password", "Authenticator device", "Both", "Reason", "second officer"]) expect(text(out)).toContain(words);
    expect(out).not.toContain("Closed Account");
    expect(text(out)).toMatch(/not (type|write) a password/i);
  });

  it("sends only the user, what is reset and the reason", async () => {
    await prepareReset({ user_id: "u-an", what: "both", reason: "Lost phone" });
    expect(sent).toEqual([{ path: "/api/users/changes/prepare", body: { action: "user.proposed", reset: { user_id: "u-an", what: "both", reason: "Lost phone" } } }]);
  });
});

describe("the confirmation", () => {
  const change = { proposal: "p1", user_id: "u-an", name: "Asha Verma", role: "analyst" as const, cert_sha256: "aa", active: true, proposed_by: "Meera Nair" };

  it.each([
    ["password", "Reset the password"],
    ["authenticator", "Reset the authenticator device"],
    ["both", "Reset the password and the authenticator device"],
  ] as const)("says in words what a reset of %s is", (reset, words) => {
    const out = text(html(<UserChangeView change={{ ...change, reset, reason: "Lost phone" }} />));
    expect(out).toContain(words);
    expect(out).toContain("Lost phone");
    expect(out).toContain("Asha Verma");
    expect(out).toMatch(/stops? working at once/i);
  });

  it("is unchanged for another change", () => {
    expect(text(html(<UserChangeView change={change} />))).not.toContain("Reset");
  });
});

describe("the set-up after a reset", () => {
  const view = (what: "first" | "password" | "authenticator") => html(<FirstPasswordView state={{ stage: "form" }} what={what} />);

  it("lets the officer say what was reset", () => {
    for (const words of ["first set-up", "Only my password", "Only my authenticator"]) expect(text(view("first"))).toContain(words);
    expect(view("first")).not.toContain('name="otp"');
  });

  it("asks for the code of the present device when only the password was reset", () => {
    expect(view("password")).toContain('name="otp"');
    expect(view("password")).toContain('name="again"');
  });

  it("asks for the present password when only the authenticator was reset", () => {
    expect(text(view("authenticator"))).toContain("Your present password");
    expect(view("authenticator")).not.toContain('name="again"');
    expect(view("authenticator")).not.toContain('name="otp"');
  });

  it("sends the new password with the code, and shows no key", async () => {
    await setNewPassword({ userId: " u-an ", password: "An0ther-Officer-Secret!", otp: "123456" }, new AbortController().signal);
    expect(sent.at(-1)?.body).toEqual({ id: "ch1", user_id: "u-an", password: "An0ther-Officer-Secret!", otp: "123456", chain: ["CERT"], signature: "PAIRSIG" });
    expect(endSitting).toHaveBeenCalled();
  });
});

describe("who is told", () => {
  const me = { user_id: "u-an", name: "Asha Verma", role: "analyst" as const, csrf_token: "t" };

  it("is the officer at the next sign-in", () => {
    const out = text(html(<AppView session={{ state: "signed_in", me: { ...me, account_changed_at: "2026-12-09T04:00:00Z", account_changed_role: "analyst",
      account_changed_active: "true", account_changed_reset: "password", account_changed_proposed_by: "Super Admin Sen", account_changed_confirmed_by: "Manager Meera" } }}
      hash="#/" onSignedIn={() => {}} onSignOut={() => {}} />));
    expect(out).toContain("password was reset");
    expect(out).toContain("Super Admin Sen");
    expect(out).not.toContain("role Analyst");
  });

  it("is the Auditor in the list of changes", () => {
    const change = { block: 48, at: "2026-12-09T04:00:00Z", user_id: "u-an", name: "Asha Verma", role: "analyst" as const, active: true,
      proposed_by: "u-sa", confirmed_by: "u-lm", reset: "both" as const, reason: "Lost phone" };
    const out = text(html(<NoticesView notices={[]} changes={[change]} />));
    expect(out).toContain("Reset of password and authenticator");
    expect(out).toContain("Lost phone");
  });
});

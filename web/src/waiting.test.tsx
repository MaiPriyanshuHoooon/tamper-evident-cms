// F5.9: actions with several signers, and the confirmation of a user change
// (D-45, D-46, FR-WF-09, FR-ADM-04, FR-SIG-05). The signing program is the DSC
// token, so it is replaced here; the server is replaced by its answers.
import { renderToString } from "react-dom/server";
import { afterEach, describe, expect, it, vi } from "vitest";
import { errorFor, refuseAction, type UserChange, type Waiting, type WaitingAction } from "./api";
import { canOpen } from "./nav";
import { signActions } from "./sign";
import { sign } from "./signer";
import { CosignView, inOrder, newest, signConfirmation, signWaiting, UserChangeView, WaitingView } from "./waiting";

vi.mock("./signer", async (actual) => ({
  ...(await actual<typeof import("./signer")>()),
  hasSitting: () => true,
  sign: vi.fn(async (contents: string[]) => ({ chain: ["CERT"], signatures: contents.map(() => "SIG") })),
}));

const html = (el: React.ReactElement) => renderToString(el).replaceAll("<!-- -->", "");
const base64 = (v: unknown) => btoa(String.fromCharCode(...new TextEncoder().encode(JSON.stringify(v))));
const reason = "स्थानांतरण (transfer of the officer)";

const content = base64({ action: "case.io_changed", actor: "u-lm", case: "311/2026", data: { new_io: "u-io2", reason } });
const item: WaitingAction = {
  id: "a".repeat(32), action: "case.io_changed", case_ref: "311/2026", content, started_by: "Manager Meera",
  expires_at: "2026-12-22T05:10:00Z",
  signers: [
    { user_id: "u-lm", name: "Manager Meera", role: "lab_manager", signed: true },
    { user_id: "u-io2", name: "Inspector Iyer", role: "io", signed: false },
  ],
};
const change: UserChange = {
  proposal: "b".repeat(32), user_id: "u-new", name: "Analyst Bose", role: "analyst",
  cert_sha256: "3f".repeat(32), active: true, proposed_by: "Super Admin Sen",
};
const list: Waiting = { to_sign: [item], mine: [], user_changes: [change] };

/** Answers each request with the next body and keeps what was sent. */
function server(...answers: unknown[]) {
  const sent: { method: string; path: string; body: unknown }[] = [];
  vi.stubGlobal("fetch", async (path: string, init: RequestInit) => {
    sent.push({ method: init.method ?? "GET", path, body: init.body ? JSON.parse(init.body as string) : undefined });
    return new Response(JSON.stringify(answers[sent.length - 1] ?? {}), { headers: { "Content-Type": "application/json" } });
  });
  return sent;
}
const signal = () => new AbortController().signal;
afterEach(() => {
  vi.unstubAllGlobals();
  vi.mocked(sign).mockClear();
});

describe("Waiting for your signature", () => {
  it("lists each action with its case, who started it, the time limit in IST and a link to sign", () => {
    const out = html(<WaitingView data={list} />);
    for (const words of ["Waiting for your signature", "311/2026", "Change of Investigating Officer", "Manager Meera", "22 Dec 2026 10:40:00"]) {
      expect(out).toContain(words);
    }
    expect(out).toContain(`href="#/cosign/${item.id}"`);
    // The names of actions inside the system are not words for an officer.
    expect(out).not.toContain("case.io_changed");
  });

  it("lists a user change to confirm", () => {
    const out = html(<WaitingView data={list} />);
    expect(out).toContain("Analyst Bose");
    expect(out).toContain(`href="#/cosign/${change.proposal}"`);
  });

  it("shows what you started and who still has to sign, with nothing to sign", () => {
    const out = html(<WaitingView data={{ to_sign: [], mine: [item], user_changes: [] }} />);
    expect(out).toContain("Waiting for Inspector Iyer");
    expect(out).not.toContain(`href="#/cosign/${item.id}"`);
    expect(out).toContain("Nothing is waiting for your signature.");
  });

  it("has an empty state", () => {
    expect(html(<WaitingView data={{ to_sign: [], mine: [], user_changes: [] }} />)).toContain("Nothing is waiting for your signature.");
  });

  it("can be opened by every role that signs, and not by the Super Admin", () => {
    for (const role of ["io", "lab_manager", "team_lead", "analyst", "auditor"] as const) expect(canOpen(role, "cosign")).toBe(true);
    expect(canOpen("super_admin", "cosign")).toBe(false);
  });
});

describe("the signing screen", () => {
  it("shows what is signed, every signer and whether he or she has signed, and the time limit", () => {
    const out = html(<CosignView item={item} />);
    for (const words of ["311/2026", "Change of Investigating Officer", "u-io2", reason, "Manager Meera", "Inspector Iyer", "Signed", "22 Dec 2026 10:40:00"]) {
      expect(out).toContain(words);
    }
    expect(out).toMatch(/<button[^>]*>.*?Sign/s);
    expect(out).toMatch(/<button[^>]*>.*?Refuse/s);
  });

  it("signs exactly the bytes the server holds, and prepares nothing", async () => {
    const sent = server({ blocks: [{ block: 12, code: "ab" }] });
    const outcome = await signWaiting(item, signal());
    expect(vi.mocked(sign).mock.calls[0]?.[0]).toEqual([content]);
    expect(sent).toEqual([{ method: "POST", path: "/api/actions/commit", body: { actions: [{ id: item.id, chain: ["CERT"], signature: "SIG" }] } }]);
    expect(outcome.ok).toBe(true);
    expect(outcome.message).toContain("block 12");
  });

  it("says who signs next when yours is not the last signature", async () => {
    server({
      blocks: [],
      waiting: { id: item.id, expires_at: item.expires_at, signers: [...item.signers.map((s) => ({ ...s, signed: true })), { user_id: "u-an2", name: "Analyst Das", role: "analyst", signed: false }] },
    });
    const outcome = await signWaiting(item, signal());
    expect(outcome.ok).toBe(true);
    expect(outcome.message).toContain("Waiting for Analyst Das");
    expect(outcome.message).toContain("Nothing is saved until then.");
  });

  it("tells the first officer the same after Sign on an ordinary screen", async () => {
    const sent = server(
      { id: item.id, content, signers: item.signers },
      { blocks: [], waiting: { id: item.id, expires_at: item.expires_at, signers: item.signers } },
    );
    const outcome = await signActions([{ action: "case.io_changed", case_ref: "311/2026", data: { new_io: "u-io2", reason } }], signal());
    expect(sent.map((s) => s.path)).toEqual(["/api/actions/prepare", "/api/actions/commit"]);
    expect(outcome.ok).toBe(true);
    expect(outcome.message).toContain("Waiting for Inspector Iyer");
    expect(outcome.message).toContain("Nothing is saved until then.");
  });

  it("refuses or withdraws at the server", async () => {
    const sent = server({});
    await refuseAction(item.id);
    expect(sent).toEqual([{ method: "POST", path: `/api/actions/${item.id}/refuse`, body: undefined }]);
  });
});

describe("reading a list again", () => {
  it("never puts an older answer over a newer one", () => {
    const next = inOrder();
    const first = next(), second = next();
    expect(second()).toBe(true);
    expect(first()).toBe(false);
    expect(next()()).toBe(true);
  });

  it("keeps the last answer until that of Refresh is there, and then shows that one", () => {
    const load = { state: "ok" as const, path: "/a", run: 0, data: "first" };
    const fresh = { path: "/a", run: 0, data: "quiet" };
    expect(newest({ ...load, again: true }, fresh)).toMatchObject({ data: "quiet", again: true });
    expect(newest({ ...load, run: 1, data: "refreshed" }, fresh)).toMatchObject({ data: "refreshed" });
    expect(newest({ ...load, path: "/b" }, fresh)).toMatchObject({ data: "first" });
  });
});

describe("confirming a user change", () => {
  it("shows the name, the role, the whole certificate fingerprint and who proposed it", () => {
    const out = html(<UserChangeView change={change} />);
    for (const words of ["Analyst Bose", "Analyst", "u-new", change.cert_sha256, "Super Admin Sen"]) expect(out).toContain(words);
  });

  it("says clearly when the account is being closed", () => {
    expect(html(<UserChangeView change={{ ...change, active: false }} />)).toContain("Deactivate the account");
    expect(html(<UserChangeView change={change} />)).not.toContain("Deactivate the account");
  });

  it("is prepared, signed and saved through the addresses for users", async () => {
    const sent = server({ id: "c".repeat(32), content: "Q09OVEVOVA==" }, { block: 9, code: "cd" });
    const outcome = await signConfirmation(change.proposal, signal());
    expect(sent.map((s) => [s.path, s.body])).toEqual([
      ["/api/users/changes/prepare", { action: "user.confirmed", proposal: change.proposal }],
      ["/api/users/changes/commit", { id: "c".repeat(32), chain: ["CERT"], signature: "SIG" }],
    ]);
    expect(vi.mocked(sign).mock.calls[0]?.[0]).toEqual(["Q09OVEVOVA=="]);
    expect(outcome.ok).toBe(true);
  });

  it("is refused in plain words", () => {
    expect(errorFor(422, "", null, "user_rules").message).toBe("The rules for changing users do not allow this.");
  });
});

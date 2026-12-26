// F6.21: the change of the Auditor server's key on the pages of both servers (ADR-049).
import { renderToString } from "react-dom/server";
import { afterEach, describe, expect, it, vi } from "vitest";
import { AuditorKeysView, LabKeysView, proposeKeyChange, type KeyChange } from "./keys";

vi.mock("./signer", async (actual) => ({
  ...(await actual<typeof import("./signer")>()),
  hasSitting: () => true,
  sign: vi.fn(async (contents: string[]) => ({ chain: ["CERT"], signatures: contents.map(() => "SIG") })),
}));

afterEach(() => vi.unstubAllGlobals());

const html = (el: React.ReactElement) => renderToString(el).replaceAll("<!-- -->", "");
const keys = [
  { fingerprint: "aaaa", from: 1, until: 40 },
  { fingerprint: "bbbb", from: 41, reason: "stolen" as const, since: "2026-12-15T09:00:00Z" },
];
const change: KeyChange = { reason: "planned", old_fingerprint: "bbbb", new_fingerprint: "cccc", signers: ["A"], content: "TEXT" };

describe("the Auditor's card", () => {
  it("shows each key with its records", () => {
    const page = html(<AuditorKeysView data={{ keys, new_key: "", old_key_here: true, change: null }} />);
    for (const words of ["aaaa", "1 to 40", "bbbb", "41 onwards", "The old key was stolen", "At installation"]) {
      expect(page).toContain(words);
    }
    expect(page).not.toContain("Sign the change of key");
  });

  it("offers the change when a new key is ready, and says when the old one is gone", () => {
    const page = html(<AuditorKeysView data={{ keys, new_key: "cccc", old_key_here: false, change: null }} />);
    expect(page).toContain("Sign the change of key");
    expect(page).toContain("The old key was lost");
    expect(page).toContain("is not on this server");
  });

  it("says when the old private key can be destroyed", () => {
    const data = { keys, new_key: "", old_key_here: true, change: null };
    expect(html(<AuditorKeysView data={data} />)).not.toContain("destroy");
    expect(html(<AuditorKeysView data={{ ...data, old_key_can_go: true }} />)).toContain("destroy or seal the old private key");
  });

  it("prepares, signs and sends", async () => {
    const calls: [string, unknown][] = [];
    vi.stubGlobal("fetch", vi.fn(async (path: string, init: RequestInit) => {
      calls.push([path, JSON.parse(String(init.body))]);
      return new Response(JSON.stringify({ content: "TEXT" }), { status: 200, headers: { "Content-Type": "application/json" } });
    }));
    const outcome = await proposeKeyChange("planned", new AbortController().signal);
    expect(outcome.ok).toBe(true);
    expect(calls).toEqual([
      ["/api/keys/prepare", { reason: "planned" }],
      ["/api/keys/sign", { content: "TEXT", chain: ["CERT"], signature: "SIG" }],
    ]);
  });
});

describe("the Lab Manager's card", () => {
  it("asks him to compare the new fingerprint before he signs", () => {
    const page = html(<LabKeysView data={{ keys, change }} />);
    expect(page).toContain("cccc");
    expect(page).toContain("compared this fingerprint");
    expect(page).toContain("Sign with DSC");
  });

  it("has nothing to sign without a change", () => {
    const page = html(<LabKeysView data={{ keys, change: null }} />);
    expect(page).not.toContain("Sign with DSC");
    expect(page).toContain("41 onwards");
  });
});

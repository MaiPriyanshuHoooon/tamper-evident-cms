// S1 of the security audit of M5: one browser may be used by two officers. A page that finds itself in another
// officer's session is loaded anew and sends nothing more; a sign-out tells the other tabs at once. Only fetch and
// the window are faked; the channel between the tabs is the real one.
import { afterEach, describe, expect, it, vi } from "vitest";
import { signOutEverywhere } from "./App";
import { createDraft, saveDraft, type Me } from "./api";
import { hasUnsaved, markTyped } from "./leave";
import { CHANNEL, readAgain } from "./tabs";

const json = (v: unknown) => new Response(JSON.stringify(v), { headers: { "Content-Type": "application/json" } });
const a: Me = { user_id: "u-a", role: "io", csrf_token: "token-a" };
const win = () => ({ location: { pathname: "/", reload: vi.fn() }, history: { replaceState: vi.fn() } });

afterEach(() => vi.unstubAllGlobals());

describe("a sign-out", () => {
  it("is told to the other tabs of the browser, after the server has ended the session", async () => {
    const asked: string[] = [];
    vi.stubGlobal("fetch", async (url: string) => (asked.push(url), new Response(null, { status: 204 })));
    const other = new BroadcastChannel(CHANNEL);
    const told = new Promise((r) => (other.onmessage = () => r([...asked])));
    await signOutEverywhere();
    expect(await told).toContain("/api/sign-out");
    other.close();
  });
});

describe("the officer read again", () => {
  it("is shown when it is the same officer in the same role", () => {
    const page = win();
    const show = vi.fn();
    readAgain(a, { ...a, alerts: 2 }, page, show);
    expect(show).toHaveBeenCalledWith({ ...a, alerts: 2 });
    expect(page.location.reload).not.toHaveBeenCalled();
  });

  // Last: a page that is loaded anew sends nothing ever again.
  it("of another officer or role loads the page anew, and nothing typed goes into the new session", async () => {
    const sent: string[] = [];
    let answer: (r: Response) => void = () => {};
    vi.stubGlobal("fetch", (url: string) => (sent.push(url), new Promise<Response>((r) => (answer = r))));
    // "Save draft" of officer A is on its way: the draft is made, and is then to be saved.
    const chain = createDraft({ lock: "of officer A" }).then(({ id }) => saveDraft(id, {}));
    const card = { isConnected: true, closest: () => null } as unknown as Element;
    markTyped(card);
    for (const me of [{ ...a, user_id: "u-b" }, { ...a, role: "analyst" as const }]) {
      const page = win();
      const show = vi.fn();
      readAgain(a, me, page, show);
      expect(page.location.reload).toHaveBeenCalledOnce();
      expect(page.history.replaceState).toHaveBeenCalledWith(null, "", "/");
      expect(show).not.toHaveBeenCalled();
      // Nothing to ask about: what was typed goes.
      expect(hasUnsaved()).toBe(false);
    }
    answer(json({ id: "d1" }));
    await expect(chain).rejects.toMatchObject({ kind: "signed_out" });
    await expect(createDraft({})).rejects.toMatchObject({ kind: "signed_out" });
    expect(sent).toEqual(["/api/drafts"]);
  });
});

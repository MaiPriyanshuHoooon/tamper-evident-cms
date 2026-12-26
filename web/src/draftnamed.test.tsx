// The registration names the draft that is signed, and the lock secret that the form holds for each item (M5 C1).
// Only fetch is faked.
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { errorFor, saveLock } from "./api";
import { registration } from "./intake";
import { EMPTY_DETAILS } from "./intakeData";
import { fromDraft } from "./reopen";
import { signActions } from "./sign";
import { endSitting } from "./signer";

let commit: unknown;
let commitReply: unknown;

beforeEach(() => {
  commit = undefined;
  commitReply = { blocks: [{ block: 7, code: "ab" }] };
  const json = (v: unknown) => new Response(JSON.stringify(v), { headers: { "Content-Type": "application/json" } });
  vi.useFakeTimers();
  vi.stubGlobal("fetch", async (url: string, init: RequestInit) => {
    const path = url.replace("http://127.0.0.1:47615", "signer:");
    if (path === "/api/sign-in/challenge") return json({ id: "c", challenge: "eA==" });
    if (path === "signer:/v1/pair") return json({ id: "p" });
    if (path === "signer:/v1/pair/p") return json({ state: "done", session: "s", chain: ["Yw=="], signature: "cw==" });
    if (path === "/api/actions/prepare") return json({ id: "a1", content: "eA==" });
    if (path === "signer:/v1/sign") return json({ id: "s1" });
    if (path === "signer:/v1/sign/s1") return json({ state: "done", signatures: ["cw=="], chain: ["Yw=="] });
    if (path === "/api/actions/commit") {
      commit = JSON.parse(String(init.body));
      return json(commitReply);
    }
    if (path.endsWith("/lock")) return new Response(null, { status: 204, headers: { "Cms-Lock": "ref-7" } });
    return new Response(null, { status: 204 });
  });
});
afterEach(async () => {
  await endSitting();
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

async function sign(action: Parameters<typeof signActions>[0]) {
  let open = true;
  const done = signActions(action, new AbortController().signal).finally(() => (open = false));
  while (open) await vi.advanceTimersByTimeAsync(1000);
  return done;
}
const draft = { id: "d1", locks: { A: "ref-7" } };
const act = () => [{ ...registration(EMPTY_DETAILS, [], []), draft }];

describe("signing a registration", () => {
  it("names the draft and its lock secrets, beside and not inside the signed content", async () => {
    await sign(act());
    expect(commit).toMatchObject({ draft });
    expect(Object.keys(registration(EMPTY_DETAILS, [], []).data as object)).not.toContain("draft");
  });

  it("tells of another draft of the case that is left", async () => {
    commitReply = { blocks: [{ block: 7, code: "ab" }], other_drafts: 1 };
    const outcome = await sign(act());
    expect(outcome.message).toContain("Saved as block 7. Signed, awaiting Auditor");
    expect(outcome.message).toContain("another saved draft of this case");
  });

  it("shows the server's words when the lock secret is not the form's", () => {
    const e = errorFor(409, "The device lock PIN or pattern of item A is not held any more.\n", null, "draft_lock");
    expect(e.message).toBe("The device lock PIN or pattern of item A is not held any more.");
  });
});

describe("a saved lock secret", () => {
  it("is known to the form by the name the server gives it, after a save and in an opened draft", async () => {
    expect(await saveLock("d1", "A", "pin", "1234")).toBe("ref-7");
    expect(fromDraft({ id: "d1", case_ref: "1/2026", locked: ["A"], lock_ids: { A: "ref-7" } }).lockIds).toEqual({ A: "ref-7" });
  });
});

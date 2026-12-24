// M2 review C9: "Cancel and start again" while the server checks a sign-in cancels it. Only fetch and the clock
// are faked.
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { signInWithToken } from "./sign";
import { endSitting, hasSitting } from "./signer";

const SIGNER = "http://127.0.0.1:47615";
let asked: string[] = [];
let answer: (status: number) => void;

beforeEach(() => {
  asked = [];
  vi.useFakeTimers();
  vi.stubGlobal("fetch", async (url: string, init: RequestInit) => {
    const key = `${init.method ?? "GET"} ${url.replace(SIGNER, "signer:")}`;
    asked.push(key);
    switch (key) {
      case "POST /api/sign-in/challenge": return Response.json({ id: "c", challenge: "Yw==" });
      case "POST signer:/v1/pair": return Response.json({ id: "p1" });
      case "GET signer:/v1/pair/p1": return Response.json({ state: "done", session: "s", chain: [], signature: "" });
      case "POST /api/sign-in": return new Promise<Response>((resolve) => (answer = (status) => resolve(new Response(status === 204 ? null : "no", { status }))));
      case "GET /api/me": return Response.json({ csrf_token: "t" });
      default: return new Response(null, { status: 204 });
    }
  });
});
afterEach(async () => {
  await endSitting();
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

async function checking() {
  const controller = new AbortController();
  let ended = "not yet";
  void signInWithToken({ userId: "u", password: "p", otp: "1" }, controller.signal, () => {}).then(
    () => (ended = "signed in"),
    (e) => (ended = e.kind),
  );
  await vi.advanceTimersByTimeAsync(1000);
  expect(asked.at(-1)).toBe("POST /api/sign-in");
  asked = [];
  return { controller, ended: () => ended };
}

describe("cancelling while the server checks", () => {
  it("locks the token at once, and ends the session that the server then opens", async () => {
    const { controller, ended } = await checking();
    controller.abort();
    await vi.advanceTimersByTimeAsync(0);
    expect(asked).toEqual(["POST signer:/v1/end"]);
    expect(hasSitting()).toBe(false);
    answer(204);
    await vi.advanceTimersByTimeAsync(0);
    expect(asked).toEqual(["POST signer:/v1/end", "GET /api/me", "POST /api/sign-out"]);
    expect(ended()).toBe("stopped");
  });

  it("tells nothing of a refusal that comes afterwards", async () => {
    const { controller, ended } = await checking();
    controller.abort();
    await vi.advanceTimersByTimeAsync(0);
    answer(401);
    await vi.advanceTimersByTimeAsync(0);
    expect(asked).toEqual(["POST signer:/v1/end"]);
    expect(ended()).toBe("stopped");
  });

  it("changes nothing for a sign-in that is over", async () => {
    const { controller, ended } = await checking();
    answer(204);
    await vi.advanceTimersByTimeAsync(0);
    expect(ended()).toBe("signed in");
    controller.abort(); // the sign-in screen is taken down
    await vi.advanceTimersByTimeAsync(0);
    expect(asked).toEqual([]);
    expect(hasSitting()).toBe(true);
  });
});

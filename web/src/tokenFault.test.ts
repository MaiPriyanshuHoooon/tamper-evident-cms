// M2 review C3: a sitting that ended because the token could not be read is not told as a removal. Only fetch and
// the clock are faked.
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { tokenWords, watchToken } from "./App";

let answer: unknown;

beforeEach(() => {
  vi.useFakeTimers();
  vi.stubGlobal("fetch", async () => Response.json(answer));
});
afterEach(() => {
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

describe("the sign-in while the token is watched", () => {
  it.each<[unknown, string]>([
    [{ removed: true }, "removed"],
    [{ removed: false, unreadable: true }, "unreadable"],
  ])("ends for %j", async (says, why) => {
    const ended = vi.fn();
    answer = { removed: false };
    const stop = watchToken(ended);
    await vi.advanceTimersByTimeAsync(20_000);
    expect(ended).not.toHaveBeenCalled();
    answer = says;
    await vi.advanceTimersByTimeAsync(5_000);
    expect(ended).toHaveBeenCalledExactlyOnceWith(why);
    stop();
  });

  it("is ended in words that are true", () => {
    expect(tokenWords.removed).toContain("was removed");
    expect(tokenWords.unreadable).toContain("could not be read");
    expect(tokenWords.unreadable).not.toContain("removed");
  });
});

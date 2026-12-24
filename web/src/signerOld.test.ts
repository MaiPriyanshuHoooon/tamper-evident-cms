// M6 audit A6: a signing program that does not know the challenge with its server's name must fail with words that
// say what to do.

import { afterEach, expect, test, vi } from "vitest";
import { pair } from "./signer";

afterEach(() => vi.unstubAllGlobals());

test("an older signing program is named as the reason M6 A6", async () => {
  vi.stubGlobal("fetch", async () => new Response("this is not a sign-in challenge\n", { status: 422 }));
  await expect(pair("Y2hhbGxlbmdl", new AbortController().signal)).rejects.toThrow(/too old/);
});

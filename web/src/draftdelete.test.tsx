// The IO deletes a saved draft from My cases, after a question (M5 C22).
import { renderToString } from "react-dom/server";
import { afterEach, describe, expect, it, vi } from "vitest";
import { askAndDelete, MyCasesView } from "./mycases";

const draft = { id: "d 1", case_ref: "318/2026", saved_at: "2026-12-09T04:00:00Z" };
afterEach(() => vi.unstubAllGlobals());

describe("deleting a draft", () => {
  it("is offered on each saved draft", () => {
    expect(renderToString(<MyCasesView cases={[]} drafts={[draft]} />).replaceAll("<!-- -->", "")).toContain('Delete<span class="sr-only"> draft 318/2026</span></button>');
  });

  it("does nothing when the answer is no", async () => {
    const fetched = vi.fn();
    const asked: string[] = [];
    vi.stubGlobal("fetch", fetched);
    expect(await askAndDelete(draft, (q) => { asked.push(q); return false; })).toBe(false);
    expect(asked[0]).toContain("318/2026");
    expect(asked[0]).toContain("PIN");
    expect(fetched).not.toHaveBeenCalled();
  });

  it("removes it when the answer is yes", async () => {
    const fetched = vi.fn().mockResolvedValue(new Response("{}", { status: 200, headers: { "Content-Type": "application/json" } }));
    vi.stubGlobal("fetch", fetched);
    expect(await askAndDelete(draft, () => true)).toBe(true);
    expect(fetched.mock.calls[0]!.slice(0, 1)).toEqual(["/api/drafts/d%201/delete"]);
    expect(fetched.mock.calls[0]![1].method).toBe("POST");
  });
});

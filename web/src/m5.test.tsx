// Findings of the code review of M5 (docs/08-reviews/M5-screens.md). Without a browser the clicks cannot be
// made here, so what a click decides is tested; the clicks themselves were checked in a browser.
import { renderToString } from "react-dom/server";
import { afterEach, describe, expect, it, vi } from "vitest";
import { changePage } from "./App";
import { isSigning, whileSigning } from "./busy";
import { settled, shownState, type Outcome } from "./motion";
import { Layout } from "./ui";

const html = (el: React.ReactElement) => renderToString(el).replaceAll("<!-- -->", "");
const me = { user_id: "u", role: "io" as const, name: "N" };
const noop = () => {};

/** A signing that waits for the test to answer it. */
function held() {
  let answer: (o: Outcome) => void = noop;
  const running = whileSigning(() => new Promise<Outcome>((r) => (answer = r)));
  return { running, answer: async (message = "Signed.") => (answer({ ok: true, message }), running) };
}

afterEach(() => vi.unstubAllGlobals());

describe("C3: while an act runs", () => {
  it("the button stays busy whatever changes in the form", () => {
    const busy = settled("busy", "", "form 1", "form 1");
    expect(shownState(busy, "form 2").phase).toBe("busy");
  });

  it("the outcome is shown also when the form changed meanwhile, without a tick for the new form", () => {
    const done = settled("done", "Signed and saved as block 7.", "form 1", "form 2");
    expect(shownState(done, "form 2")).toMatchObject({ phase: "idle", message: "Signed and saved as block 7." });
    // A change after the answer takes both away, as before.
    expect(shownState(done, "form 3")).toMatchObject({ phase: "idle", message: "" });
    expect(shownState(settled("done", "Saved.", "a", "a"), "a").phase).toBe("done");
  });

  it("the page cannot be changed while something is signed, and says why and how to stop", async () => {
    const page = () => html(<Layout me={me} active="dashboard"><p>form</p></Layout>);
    expect(page()).not.toContain("inert");
    const signing = held();
    expect(isSigning()).toBe(true);
    expect(page()).toMatch(/class="wrap" inert=""/);
    expect(page()).toContain("Cancel in the signing program");
    await signing.answer();
    expect(isSigning()).toBe(false);
    expect(page()).not.toContain("inert");
  });

  it("a second signing does not start, in this tab or another", async () => {
    const act = vi.fn(async () => ({ ok: true, message: "Signed." }));
    const first = held();
    expect(await whileSigning(act)).toMatchObject({ ok: false });
    await first.answer();
    // Another tab of the browser holds the lock of the browser.
    vi.stubGlobal("navigator", { locks: { request: async (_n: string, _o: object, run: (l: null) => unknown) => run(null) } });
    expect((await whileSigning(act)).message).toContain("another tab");
    expect(act).not.toHaveBeenCalled();
    expect(isSigning()).toBe(false);
  });

  it("the Back button does not leave the page while something is signed", async () => {
    const show = vi.fn();
    const win = { location: { hash: "#/dashboard" }, history: { pushState: vi.fn() }, confirm: () => true };
    const signing = held();
    changePage("#/new-case", win, show);
    expect(show).not.toHaveBeenCalled();
    expect(win.history.pushState).toHaveBeenCalledWith(null, "", "#/new-case");
    await signing.answer();
    changePage("#/new-case", win, show);
    expect(show).toHaveBeenCalledWith("#/dashboard");
  });
});

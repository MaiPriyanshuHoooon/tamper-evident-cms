// Findings of the code review of M5 (docs/08-reviews/M5-screens.md). Without a browser the clicks cannot be
// made here, so what a click decides is tested; the clicks themselves were checked in a browser.
import { renderToString } from "react-dom/server";
import { afterEach, describe, expect, it, vi } from "vitest";
import { isValidElement, type ReactElement, type ReactNode } from "react";
import { changePage } from "./App";
import { isSigning, whileSigning } from "./busy";
import { draftBody, leaveItem, withOpenItem, type Doc } from "./intake";
import { EMPTY_DETAILS, newItem } from "./intakeData";
import { fromDraft, type Draft } from "./reopen";
import { LabAlertsView } from "./labAlerts";
import { ActionButton, settled, shownState, type Outcome } from "./motion";
import { Layout } from "./ui";

vi.mock("./signer", async (actual) => ({
  ...(await actual<typeof import("./signer")>()),
  hasSitting: () => true,
  sign: vi.fn(async (contents: string[]) => ({ chain: ["CERT"], signatures: contents.map(() => "SIG") })),
}));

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

/** What a component draws, as elements, so that a test can reach what a click would call. */
function drawn(draw: () => ReactNode): ReactNode {
  let out: ReactNode;
  const Probe = () => ((out = draw()), null);
  renderToString(<Probe />);
  return out;
}
type Found = ReactElement<Record<string, any>>;
function all(node: ReactNode, is: (e: Found) => boolean): Found[] {
  if (Array.isArray(node)) return node.flatMap((n) => all(n, is));
  if (!isValidElement(node)) return [];
  const e = node as Found;
  return [...(is(e) ? [e] : []), ...Object.values(e.props).flatMap((v) => all(v as ReactNode, is))];
}
/** Draws the component of this name that is inside `node`. */
function into(node: ReactNode, name: string): ReactNode {
  const [e] = all(node, (x) => typeof x.type === "function" && x.type.name === name);
  if (!e) throw new Error(`${name} is not drawn`);
  return drawn(() => (e.type as (p: unknown) => ReactNode)(e.props));
}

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

const partA: Doc = { kind: "source_part_a", mark: "A", name: "part-a.pdf", size: 1, sha256: "aa".repeat(32) };
const upload: Doc = { kind: "other", mark: "A", name: "export.zip", size: 1, sha256: "bb".repeat(32) };
const letter: Doc = { kind: "request_letter", name: "letter.pdf", size: 1, sha256: "cc".repeat(32) };
const noLock = { kind: "pin" as const, value: "" };

describe("C4: the open item is dropped for another one", () => {
  const open = { item: newItem("digital_files", "A"), lock: noLock, filed: [] as Doc[] };

  it("asks first when it holds something, and keeps it when the officer says no", () => {
    for (const held of [
      { ...open, item: { ...open.item, seal_no: "S-1" } },
      { ...open, lock: { kind: "pin" as const, value: "12" } },
    ]) {
      const ask = vi.fn((_question: string) => false);
      expect(leaveItem(held, [], [letter], ask)).toBeNull();
      expect(ask).toHaveBeenCalledOnce();
    }
    const ask = vi.fn(() => false);
    expect(leaveItem(open, [], [letter, partA], ask)).toBeNull();
    expect(ask).toHaveBeenCalledOnce();
  });

  it("takes its certificate and uploaded file with it, so the next item of that mark has none", () => {
    expect(leaveItem(open, [], [letter, partA, upload], () => true)).toEqual([letter]);
  });

  it("asks nothing for an item with nothing in it, or a saved item that was not changed", () => {
    const ask = vi.fn(() => false);
    expect(leaveItem(open, [], [letter], ask)).toEqual([letter]);
    const saved = newItem("sim", "A");
    expect(leaveItem({ item: saved, lock: noLock, filed: [partA] }, [saved], [letter, partA], ask)).toEqual([letter, partA]);
    expect(ask).not.toHaveBeenCalled();
  });

  it("gives a saved item back the files it had, when the changes to it are dropped", () => {
    const saved = newItem("sim", "A");
    const changed = { item: { ...saved, seal_no: "S-2" }, lock: noLock, filed: [] as Doc[] };
    expect(leaveItem(changed, [saved], [letter, partA], () => true)).toEqual([letter]);
  });
});

describe("C5: the draft holds the open item", () => {
  it("keeps an item that is not finished, and gives it back when the draft is opened", () => {
    const open = { ...newItem("mobile", "A"), make: "Acme", battery: "4" };
    const body = draftBody(EMPTY_DETAILS, withOpenItem([], open, [], noLock), []);
    const again = fromDraft({ id: "d", case_ref: "", locked: [], items: body.items as Draft["items"] });
    expect(again.items).toMatchObject([{ mark: "A", type: "mobile", make: "Acme", battery: "4", model: "", seized_at: "", power: "" }]);
  });

  it("holds the open form of a saved item, keeps the order, and leaves out a form with nothing in it", () => {
    const a = { ...newItem("sim", "A"), seal_no: "S-1" };
    const b = { ...newItem("sim", "B"), seal_no: "S-2" };
    expect(withOpenItem([a, b], { ...a, seal_no: "S-9" }, [], noLock).map((i) => i.seal_no)).toEqual(["S-9", "S-2"]);
    expect(withOpenItem([a], newItem("sim", "B"), [], noLock)).toEqual([a]);
    expect(withOpenItem([a], null, [], noLock)).toEqual([a]);
    // A certificate alone, or a typed lock alone, is something.
    expect(withOpenItem([], newItem("sim", "A"), [partA], noLock)).toHaveLength(1);
    expect(withOpenItem([], newItem("mobile", "A"), [], { kind: "pin", value: "1" })).toHaveLength(1);
  });
});

describe("C8: a release of a hold is signed", () => {
  const incident = { alert: 7, case_ref: "318/2026", since: "2026-12-15T09:00:00Z", differences: [], content: "Q09OVEVOVA==" };

  it("shows the answer and reads nothing again by itself, so the button does not come back", async () => {
    vi.stubGlobal("fetch", async () => new Response(null, { status: 204 }));
    const reread = vi.fn();
    const view = drawn(() => LabAlertsView({ data: { alerts: [], incidents: [incident] }, onChanged: reread }));
    const [button] = all(into(view, "Incident"), (e) => e.type === ActionButton);
    expect(button!.props.once).toBe(true);
    expect(await button!.props.act()).toMatchObject({ ok: true, message: expect.stringContaining("Signed.") });
    expect(reread).not.toHaveBeenCalled();
    // The officer reads the page again when the answer has been read.
    const [refresh] = all(view, (e) => e.type === "button" && e.props.children === "Refresh");
    refresh!.props.onClick();
    expect(reread).toHaveBeenCalledOnce();
  });
});

// After a signature the examination page goes on by itself: it reads the case again in place, shows the next step
// and keeps the words of the answer. The page is drawn and its Sign button answered; only React's state, the
// signing program's button and fetch are stood in for, because there is no browser here.
import { isValidElement, type ReactElement, type ReactNode } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { ExaminationsScreen } from "./examine";
import { FilePick } from "./forms";
import { SignButton } from "./sign";
import { submitted } from "./testRecord";
import { Loaded } from "./ui";

const state = vi.hoisted(() => ({ slots: [] as unknown[], at: 0, effects: [] as { at: number; run: () => unknown; deps: string }[], ran: {} as Record<number, string> }));
vi.mock("react", async (actual) => ({
  ...(await actual<typeof import("react")>()),
  useState: (first: unknown) => {
    const i = state.at++;
    if (!(i in state.slots)) state.slots[i] = typeof first === "function" ? first() : first;
    return [state.slots[i], (next: unknown) => (state.slots[i] = typeof next === "function" ? next(state.slots[i]) : next)];
  },
  useRef: (first: unknown) => ({ current: first }),
  useEffect: (run: () => unknown, deps: unknown[]) => void state.effects.push({ at: state.effects.length, run, deps: JSON.stringify(deps) }),
}));

type Found = ReactElement<Record<string, any>>;

/** The page as a flat list of what it draws; the Sign button and the file fields are not drawn into. */
function drawn(node: ReactNode): (Found | string)[] {
  if (Array.isArray(node)) return node.flatMap(drawn);
  if (typeof node === "string" || typeof node === "number") return [String(node)];
  if (!isValidElement(node)) return [];
  const e = node as Found;
  if (e.type === SignButton || e.type === FilePick) return [e];
  if (e.type === Loaded) {
    const { load, children } = e.props;
    return load.state === "ok" ? drawn(children(load.data)) : [`<${load.state}>`];
  }
  if (typeof e.type === "function") return drawn((e.type as (p: unknown) => ReactNode)(e.props));
  return [e, ...drawn(e.props.children)];
}

afterEach(() => vi.unstubAllGlobals());

const record = (status: string) => ({
  ...submitted, status: "in_examination",
  items: [{ mark: "A", type: "mobile", description: "Mobile phone", status, seal_no: "S-1", analyst: "Anil Das", mine: true }],
});

function open() {
  vi.stubGlobal("document", { title: "" });
  state.slots = [];
  state.ran = {};
  const screen = ExaminationsScreen({ caseRef: "318/2026" }) as Found;
  let page: (Found | string)[] = [];
  const draw = async () => {
    for (let turn = 0; turn < 3; turn++) {
      state.at = 0;
      state.effects = [];
      page = drawn((screen.type as (p: unknown) => ReactNode)(screen.props));
      for (const e of state.effects) {
        if (state.ran[e.at] === e.deps) continue;
        state.ran[e.at] = e.deps;
        e.run();
      }
      await new Promise((done) => setTimeout(done, 0));
    }
  };
  return {
    draw,
    words: () => page.filter((p) => typeof p === "string").join(" "),
    sign: () => page.find((p): p is Found => typeof p !== "string" && p.type === SignButton)!.props,
    labels: () => page.flatMap((p) => (typeof p !== "string" && p.type === FilePick ? [p.props.label as string] : [])),
  };
}

const answer = (body: unknown) => new Response(JSON.stringify(body), { headers: { "Content-Type": "application/json" } });

describe("the examination page after a signature", () => {
  it("shows the report form at once, with the words of the answer", async () => {
    let status = "received";
    vi.stubGlobal("fetch", async () => answer(record(status)));
    const page = open();
    await page.draw();
    expect(page.words()).toContain("Image to be taken");

    status = "verified"; // what the server holds once the imaging is signed
    page.sign().onDone("Signed and saved as block 4.");
    await page.draw();
    expect(page.words()).not.toContain("<loading>");
    expect(page.words()).toContain("Signed and saved as block 4.");
    expect(page.labels()).toContain("Attach the report of item A");
  });

  it("keeps what is on the screen and says so when the case cannot be read again", async () => {
    let up = true;
    vi.stubGlobal("fetch", async () => {
      if (!up) throw new TypeError("fetch failed");
      return answer(record("received"));
    });
    const page = open();
    await page.draw();
    up = false;
    page.sign().onDone("Signed and saved as block 4.");
    await page.draw();
    expect(page.words()).toContain("Item A");
    expect(page.words()).toContain("could not be read again");
  });
});

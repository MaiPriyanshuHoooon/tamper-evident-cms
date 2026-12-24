// S3 of the security audit of M5: the tick "I agree" belongs to one text. When another maintenance window takes the
// place of the one shown, the tick is gone. Only React's state is stood in for, because there is no browser here.
import { isValidElement, type ReactElement, type ReactNode } from "react";
import { describe, expect, it, vi } from "vitest";
import { MaintenanceView, type WindowNow } from "./maintenance";
import { ActionButton } from "./motion";

const state = vi.hoisted(() => ({ slots: [] as unknown[], at: 0 }));
vi.mock("react", async (actual) => {
  const slot = (first: () => unknown) => {
    const i = state.at++;
    if (!(i in state.slots)) state.slots[i] = first();
    return i;
  };
  return {
    ...(await actual<typeof import("react")>()),
    useState: (first: unknown) => {
      const i = slot(() => (typeof first === "function" ? first() : first));
      return [state.slots[i], (next: unknown) => (state.slots[i] = typeof next === "function" ? next(state.slots[i]) : next)];
    },
    useRef: (first: unknown) => state.slots[slot(() => ({ current: first }))],
    useEffect: () => {},
  };
});

type Found = ReactElement<Record<string, any>>;
function all(node: ReactNode, is: (e: Found) => boolean): Found[] {
  if (Array.isArray(node)) return node.flatMap((n) => all(n, is));
  if (!isValidElement(node)) return [];
  const e = node as Found;
  return [...(is(e) ? [e] : []), ...Object.values(e.props).flatMap((v) => all(v as ReactNode, is))];
}

const first: WindowNow = { from: "2026-12-15T09:00:00Z", until: "2026-12-15T10:00:00Z", open: false, signers: ["u-au"], content: "ONE" };

describe("S3: the Lab Manager's tick for a maintenance window", () => {
  it("is gone when the card shows another text", () => {
    state.slots = [];
    state.at = 0;
    const [signature] = all(MaintenanceView({ window: first, role: "lab_manager" }), (e) => typeof e.type === "function" && e.type.name === "LabSignature");
    const draw = (window: WindowNow) => {
      state.at = 0;
      // The same component at the same place, as React keeps it when the strip reads the window again.
      const card = (signature!.type as (p: unknown) => ReactNode)({ ...signature!.props, window });
      return { box: all(card, (e) => e.type === "input")[0]!.props, button: all(card, (e) => e.type === ActionButton)[0]!.props };
    };
    state.slots = [];
    draw(first).box.onChange({ target: { checked: true } });
    expect(draw(first).box.checked).toBe(true);
    expect(draw(first).button.disabled).toBe(false);

    const second = draw({ ...first, content: "TWO", until: "2026-12-15T12:00:00Z" });
    expect(second.box.checked).toBe(false);
    expect(second.button.disabled).toBe(true);
  });
});

// S2 of the security audit of M5: "Save draft" with a typed lock PIN keeps the name of the stored secret, as
// "Save item" does, so that the signature that follows names it. The clicks are made on what New case draws; only
// React's state and fetch are stood in for, because there is no browser here.
import { isValidElement, type ReactElement, type ReactNode } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { ItemEditor, ItemsTable, NewCaseScreen, Review, SaveDraft } from "./intake";
import { EMPTY_DETAILS, newItem, type DetailsForm, type ItemForm } from "./intakeData";

const state = vi.hoisted(() => ({ slots: [] as unknown[], at: 0 }));
vi.mock("react", async (actual) => ({
  ...(await actual<typeof import("react")>()),
  useState: (first: unknown) => {
    const i = state.at++;
    if (!(i in state.slots)) state.slots[i] = typeof first === "function" ? first() : first;
    return [state.slots[i], (next: unknown) => (state.slots[i] = typeof next === "function" ? next(state.slots[i]) : next)];
  },
  useEffect: () => {},
  useRef: (first: unknown) => {
    const i = state.at++;
    return (state.slots[i] ??= { current: first });
  },
}));

type Found = ReactElement<Record<string, any>>;
function all(node: ReactNode, is: (e: Found) => boolean): Found[] {
  if (Array.isArray(node)) return node.flatMap((n) => all(n, is));
  if (!isValidElement(node)) return [];
  const e = node as Found;
  return [...(is(e) ? [e] : []), ...Object.values(e.props).flatMap((v) => all(v as ReactNode, is))];
}

afterEach(() => vi.unstubAllGlobals());

const details: DetailsForm = {
  ...EMPTY_DETAILS, case_ref: "318/2026", registered_on: "2026-12-08", unit: "Cyber Cell", offence: "Threats", exam_required: "Messages",
  priority_requested: "critical", priority_reason: "Threat", fir_no: "31", fir_date: "2026-12-01", police_station: "Sector 17",
  sections: "BNS 351", court: "JMIC", pending: "no",
};
const item: ItemForm = {
  ...newItem("mobile", "A"), make: "Samsung", model: "M34", seal_no: "S-1", seized_by: "R. Sharma", seized_at: "2026-12-07T16:05",
  seized_place: "Flat 4", power: "off", isolation: "shielded_bag", battery: "40", sim_present: "yes",
  photographs: [{ name: "front.jpg", size: 2048, sha256: "ab".repeat(32) }],
};

describe("the answer to Next", () => {
  it("moves the page no more when the officer went back or opened an item meanwhile", async () => {
    for (const away of ["Back", "an item"]) {
      state.slots = [];
      let answer = () => {};
      vi.stubGlobal("fetch", () => new Promise<Response>((r) => (answer = () => r(new Response("{}", { headers: { "Content-Type": "application/json" } })))));
      const draw = () => {
        state.at = 0;
        return NewCaseScreen({ me: { user_id: "u", role: "io", name: "N" }, start: { action: "case.registered", details, items: [item], docs: [], draftId: "", again: [], locksToType: [], lockIds: {}, returned: [] } });
      };
      const button = (words: string) => all(draw(), (e) => e.type === "button" && e.props.children === words)[0]!.props;
      const first = button("Next: evidence items").onClick();
      answer();
      await first;
      const second = button("Next: review and sign").onClick();
      if (away === "Back") button("Back").onClick();
      else await all(draw(), (e) => e.type === ItemsTable)[0]!.props.onEdit(item);
      answer();
      await second;
      expect(all(draw(), (e) => e.type === Review), away).toHaveLength(0);
    }
  });
});

describe("S2: a lock PIN saved with the draft", () => {
  it("is named by the signature that follows", async () => {
    state.slots = [];
    vi.stubGlobal("fetch", async (url: string) =>
      url.endsWith("/lock")
        ? new Response(null, { status: 204, headers: { "Cms-Lock": "ref-7" } })
        : new Response(JSON.stringify({ id: "d1" }), { headers: { "Content-Type": "application/json" } }));
    const me = { user_id: "u", role: "io" as const, name: "N" };
    let page: ReactNode;
    const draw = () => {
      state.at = 0;
      page = NewCaseScreen({ me, start: { action: "case.registered", details, items: [item], docs: [], draftId: "", again: [], locksToType: [], lockIds: {}, returned: [] } });
    };
    const one = (is: (e: Found) => boolean) => {
      draw();
      const [e] = all(page, is);
      if (!e) throw new Error("not drawn");
      return e.props;
    };
    const click = (words: string) => one((e) => e.type === "button" && e.props.children === words).onClick();

    await click("Next: evidence items");
    await one((e) => e.type === ItemsTable).onEdit(item);
    one((e) => e.type === ItemEditor).setLock({ kind: "pin", value: "1234" });
    expect(await one((e) => e.type === SaveDraft).act()).toMatchObject({ ok: true });
    // The PIN field is empty now; the officer saves the item and goes on to sign.
    await one((e) => e.type === ItemEditor).onSave();
    await click("Next: review and sign");
    expect(one((e) => e.type === Review).draft).toEqual({ id: "d1", locks: { A: "ref-7" } });
  });
});

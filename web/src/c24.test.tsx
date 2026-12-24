// After a signature on the Auditor's incident page, the maintenance pages and the time comparison, nothing is read
// again at once, so the message that it was saved stays with its form (M5 C24, as C8).
import { renderToString } from "react-dom/server";
import { afterEach, describe, expect, it, vi } from "vitest";
import { isValidElement, type ReactElement, type ReactNode } from "react";
import { IncidentView } from "./auditor/screens";
import { ClockRecordsView } from "./clockRecords";
import { cardToSign, MaintenancePageView, MaintenanceView } from "./maintenance";
import { ActionButton } from "./motion";

vi.mock("./signer", async (actual) => ({
  ...(await actual<typeof import("./signer")>()),
  hasSitting: () => true,
  sign: vi.fn(async (contents: string[]) => ({ chain: ["CERT"], signatures: contents.map(() => "SIG") })),
}));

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
/** The view with the components of these names drawn in their place. */
const inside = (node: ReactNode, name: string): ReactNode => {
  const [e] = all(node, (x) => typeof x.type === "function" && x.type.name === name);
  return drawn(() => (e!.type as (p: unknown) => ReactNode)(e!.props));
};
const sign = (node: ReactNode) => all(node, (e) => e.type === ActionButton)[0]!.props;
const refresh = (view: ReactNode) => all(view, (e) => e.type === "button" && e.props.children === "Refresh")[0]!.props.onClick();

async function signsAndKeepsTheAnswer(view: ReactNode, button: Record<string, any>, reread: () => void) {
  vi.stubGlobal("fetch", async () => new Response(JSON.stringify({ content: "VEVYVA==" }), { headers: { "Content-Type": "application/json" } }));
  expect(await button.act()).toMatchObject({ ok: true, message: expect.stringContaining("Signed") });
  expect(reread).not.toHaveBeenCalled();
  refresh(view);
  expect(reread).toHaveBeenCalledOnce();
}

const open = { from: "2026-12-09T06:00:00Z", until: "2026-12-09T08:00:00Z", open: true, signers: ["a", "b"], content: "Qw==" };
afterEach(() => vi.unstubAllGlobals());

describe("C24: the answer to a signature stays on the screen", () => {
  it("on the incident page", async () => {
    const reread = vi.fn();
    const incident = {
      alert: 7, case_ref: "318/2026", since: "2026-12-09T06:00:00Z", released: false, differences: [], signatures: [],
      record: { account: "", session: "", cause: "c", restoration: "r" },
    };
    const view = drawn(() => IncidentView({ incident: incident as never, onChanged: reread }));
    await signsAndKeepsTheAnswer(view, sign(view), reread);
  });

  it("at the Lab Manager's signature of a window", async () => {
    const reread = vi.fn();
    const view = drawn(() => MaintenanceView({ window: open, role: "lab_manager", onChanged: reread }));
    const card = inside(view, "LabSignature");
    expect(sign(card).once).toBe(true);
    await signsAndKeepsTheAnswer(card, sign(card), reread);
  });

  it("and the card stays when the strip reads the window again and nothing is left to sign", () => {
    const signed = { ...open, content: "Qw==" };
    expect(cardToSign({ ...open, content: undefined }, signed)).toBe(signed);
    expect(cardToSign(null, signed)).toBe(signed);
    // A new text to sign takes the place of what was signed before.
    expect(cardToSign({ ...open, content: "new" }, signed)?.content).toBe("new");
    expect(cardToSign({ ...open, content: undefined }, undefined)).toBeUndefined();
  });

  it("at the end of a window and at a new one, on the Auditor's page", async () => {
    for (const [window, part] of [[open, ""], [null, "NewWindow"]] as const) {
      const reread = vi.fn();
      const view = drawn(() => MaintenancePageView({ window, windows: [], onChanged: reread }));
      const button = sign(part ? inside(view, part) : view);
      expect(button.once).toBe(true);
      await signsAndKeepsTheAnswer(view, button, reread);
      vi.unstubAllGlobals();
    }
  });

  it("at a comparison of the clock", async () => {
    const reread = vi.fn();
    const view = drawn(() => ClockRecordsView({ missing: "", records: [], onChanged: reread }));
    const button = sign(inside(view, "NewComparison"));
    expect(button.once).toBe(true);
    await signsAndKeepsTheAnswer(view, button, reread);
  });
});

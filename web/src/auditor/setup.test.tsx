// F5.6 on the Auditor server (FR-AUD-09, SDS §11.1): the same first-password
// screen, talking to the Auditor's own addresses. That server has no
// installation: it serves only the three account set-up calls and sign-in.
//
// Under test: <App accountsOnly /> in ./main, and AppView's prop accountsOnly.
import { renderToString } from "react-dom/server";
import { describe, expect, it, vi } from "vitest";
import { AppView } from "../App";
import { AUDITOR_SCREENS } from "./screens";

const rendered = vi.hoisted(() => [] as unknown[]);
vi.mock("react-dom/client", () => ({ createRoot: () => ({ render: (el: unknown) => rendered.push(el) }) }));

const noop = () => {};
const signedOut = (hash: string) =>
  renderToString(<AppView session={{ state: "signed_out" }} hash={hash} onSignedIn={noop} onSignOut={noop} screens={AUDITOR_SCREENS} accountsOnly />);

describe("the Auditor's pages before a sign-in", () => {
  it("lead from the sign-in page to the first password, and never to installation", () => {
    const out = signedOut("");
    expect(out).toContain('href="#/first-password"');
    expect(out).not.toContain("#/installation");
    expect(signedOut("#/first-password")).toContain('autoComplete="new-password"');
  });

  it("show the sign-in page at the address of installation", () => {
    expect(signedOut("#/installation")).toContain('name="otp"');
  });

  it("are built as pages that have accounts only", async () => {
    vi.stubGlobal("document", { getElementById: () => ({}) });
    await import("./main");
    vi.unstubAllGlobals();
    const root = rendered[0] as { props: { children: { props: { accountsOnly?: boolean } } } };
    expect(root.props.children.props.accountsOnly).toBe(true);
  });
});

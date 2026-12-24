// The Lab Manager's menu item "User changes" opens the list of proposals to confirm (FR-ADM-04): the list of the
// dashboard, without the case actions.
import { renderToString } from "react-dom/server";
import { describe, expect, it } from "vitest";
import { AppView } from "./App";
import { SCREENS } from "./screens";
import { userChangesOnly, WaitingView } from "./waiting";

const me = { user_id: "u-lm", name: "Arjun Rao", role: "lab_manager" as const, csrf_token: "t" };

describe("the page User changes", () => {
  it("is built", () => {
    const out = renderToString(<AppView session={{ state: "signed_in", me }} hash="#/user-changes" screens={SCREENS} onSignedIn={() => {}} onSignOut={() => {}} />);
    expect(out).toContain("User changes");
    expect(out).not.toContain("not built");
  });

  it("lists the proposals to confirm and no case action", () => {
    const change = { proposal: "p1", user_id: "u-an", name: "Asha Verma", role: "analyst" as const, cert_sha256: "aa", active: true, proposed_by: "Meera Nair" };
    const action = { id: "a1", action: "case.io_changed", case_ref: "311/2026", content: "e30=", started_by: "x", expires_at: "2026-12-09T04:00:00Z", signers: [] };
    const out = renderToString(<WaitingView data={userChangesOnly({ to_sign: [action], mine: [action], user_changes: [change] })} />);
    expect(out).toContain("Asha Verma");
    expect(out).toContain('href="#/cosign/p1"');
    expect(out).not.toContain("311/2026");
  });
});

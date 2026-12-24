// M2 review C5 (FR-ADM-04): the officer and the Auditor are told of a change to a user.
import { createElement } from "react";
import { renderToString } from "react-dom/server";
import { describe, expect, it } from "vitest";
import { AppView } from "./App";
import type { Me } from "./api";
import { NoticesView } from "./auditor/screens";

const html = (el: Parameters<typeof renderToString>[0]) => renderToString(el).replaceAll("<!-- -->", "");
const me: Me = { user_id: "u-an", role: "analyst", name: "Analyst Rao" };
const shell = (who: Me) => html(createElement(AppView, { session: { state: "ok", me: who }, hash: "", onSignedIn: () => {}, onSignOut: () => {}, screens: {} }));

describe("a change to the officer's account", () => {
  const change = {
    account_changed_at: "2026-12-09T04:00:00Z", account_changed_role: "analyst" as const, account_changed_active: "true" as const,
    account_changed_proposed_by: "Super Admin Sen", account_changed_confirmed_by: "Manager Meera",
  };

  it("is said on the officer's pages with who made it and when, in IST", () => {
    const out = shell({ ...me, ...change });
    for (const words of ["Your account was changed", "09 Dec 2026", "09:30", "Analyst", "Super Admin Sen", "Manager Meera"]) expect(out).toContain(words);
    expect(shell(me)).not.toContain("Your account was changed");
  });
});

describe("the Auditor's notices", () => {
  const change = { block: 48, at: "2026-12-09T04:00:00Z", user_id: "u-bose", name: "Analyst Bose", role: "analyst" as const, active: false, proposed_by: "u-sa", confirmed_by: "u-lm" };

  it("list the changes of users", () => {
    const out = html(<NoticesView notices={[]} changes={[change]} />);
    for (const words of ["Changes to users", "#48", "Analyst Bose", "u-bose", "Deactivated", "u-sa", "u-lm", "09:30"]) expect(out).toContain(words);
    expect(html(<NoticesView notices={[]} changes={[]} />)).toContain("No changes.");
  });
});

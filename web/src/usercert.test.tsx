// M2 audit S2 (FR-ADM-04): a replaced certificate is named, with its new fingerprint.
import { createElement } from "react";
import { renderToString } from "react-dom/server";
import { describe, expect, it } from "vitest";
import { alertTitle } from "./alerts";
import { AppView } from "./App";
import type { Me } from "./api";
import { NoticesView } from "./auditor/screens";

const html = (el: Parameters<typeof renderToString>[0]) => renderToString(el).replaceAll("<!-- -->", "");
const shell = (who: Me) => html(createElement(AppView, { session: { state: "ok", me: who }, hash: "", onSignedIn: () => {}, onSignOut: () => {}, screens: {} }));
const print = "ab".repeat(32);

describe("a replaced certificate", () => {
  const me: Me = {
    user_id: "u-an", role: "analyst", name: "Analyst Rao", account_changed_at: "2026-12-09T04:00:00Z", account_changed_role: "analyst",
    account_changed_active: "true", account_changed_proposed_by: "Sen", account_changed_confirmed_by: "Meera",
  };

  it("is said to the officer", () => {
    const out = shell({ ...me, account_changed_new_cert: print });
    for (const words of ["certificate was replaced", "SHA-256", print]) expect(out).toContain(words);
    expect(shell(me)).not.toContain("certificate was replaced");
  });

  it("is named in the Auditor's list of changes and alerts", () => {
    const change = { block: 48, at: "2026-12-09T04:00:00Z", user_id: "u-bose", name: "Bose", role: "analyst" as const, active: true, proposed_by: "u-sa", confirmed_by: "u-lm" };
    const out = html(<NoticesView notices={[]} changes={[{ ...change, new_cert_sha256: print }]} />);
    for (const words of ["Certificate replaced", print]) expect(out).toContain(words);
    expect(html(<NoticesView notices={[]} changes={[change]} />)).not.toContain("Certificate replaced");
    expect(alertTitle("certificate_and_reset")).not.toBe("Alert");
    expect(alertTitle("auditor_changed")).not.toBe("Alert");
    expect(alertTitle("second_setup")).not.toBe("Alert");
  });
});

describe("several changes since the sign-in before", () => {
  it("are all said, each with its block number", () => {
    const earlier = [{ block: 41, at: "2026-12-08T04:00:00Z", role: "team_lead", active: true, proposed_by: "Sen", confirmed_by: "Meera", new_cert: print }];
    const out = shell({
      user_id: "u-io", role: "io", name: "Inspector", account_changed_block: "43", account_changed_at: "2026-12-09T04:00:00Z",
      account_changed_role: "io", account_changed_active: "true", account_changed_proposed_by: "Sen", account_changed_confirmed_by: "Meera",
      account_changes_earlier: JSON.stringify(earlier),
    });
    for (const words of ["block #43", "block #41", "Team Lead", "08 Dec 2026", print]) expect(out).toContain(words);
  });
});

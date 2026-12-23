// F10.1 (FR-AUTH-06): an appointment among the changes that wait for a second officer, and the dashboard an acting
// officer asks for.
import { renderToString } from "react-dom/server";
import { describe, expect, it } from "vitest";
import { dashboardPath, type Me, type UserChange } from "./api";
import { UserChangeView, WaitingView } from "./waiting";

const change: UserChange = {
  proposal: "p1", user_id: "u-an", name: "K. Rao", role: "analyst", cert_sha256: "ab", active: true, proposed_by: "A. Admin",
  acting: { for: "u-tl", for_name: "L. Thomas", role: "team_lead", from: "2027-01-03T18:30:00Z", until: "2027-01-08T18:30:00Z" },
};
const text = (el: React.ReactElement) => renderToString(el).replaceAll("<!-- -->", "");

describe("an appointment that waits", () => {
  it("is named in the list as an appointment, not as a change of the account", () => {
    const html = text(<WaitingView data={{ to_sign: [], mine: [], user_changes: [change] }} />);
    expect(html).toContain("Acting officer · K. Rao for L. Thomas");
    expect(html).not.toContain("User change");
  });

  it("shows the second officer both officers, the role and the days in IST", () => {
    const html = text(<UserChangeView change={change} />);
    for (const s of ["Confirm an acting officer", "K. Rao", "L. Thomas", "Team Lead", "04 Jan 2027", "08 Jan 2027"]) expect(html).toContain(s);
    expect(html).not.toContain("09 Jan 2027");
    expect(html).not.toContain("Certificate fingerprint");
  });

  it("says when it is the end of an appointment", () => {
    const end = { ...change, acting: { ...change.acting!, ends: true } };
    expect(text(<UserChangeView change={end} />)).toContain("Confirm the end of an appointment");
    expect(text(<WaitingView data={{ to_sign: [], mine: [], user_changes: [end] }} />)).toContain("End of an appointment");
  });
});

describe("the dashboard asked for", () => {
  const me = { user_id: "u-an", role: "analyst" } as Me;
  it("is one's own, or that of the role acted in", () => {
    expect(dashboardPath(me, "analyst")).toBe("/api/dashboard");
    expect(dashboardPath(me, "team_lead")).toBe("/api/dashboard?as=team_lead");
  });
});

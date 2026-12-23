// F10.1 (FR-AUTH-06, FR-ADM-04): the page "acting": proposing an acting officer and the list of appointments.
//
// INTERFACE UNDER TEST
//   page "acting" in the menus of super_admin, lab_manager and auditor, with a screen in ./screens
//   ./acting  ActingView({ role, data, users })
//     data = the answer of GET /api/acting; users = those of GET /api/users (Super Admin only; else empty).
//     The Super Admin gets the form (acting officer, person acted for, first and last day) and may propose an
//     early end. The others confirm on the page "user-changes" or "cosign" as for a user change.
import { renderToString } from "react-dom/server";
import { describe, expect, it } from "vitest";
import { ActingView } from "./acting";
import type { Role } from "./api";
import { canOpen, type PageId } from "./nav";
import { SCREENS } from "./screens";

const page = "acting" as PageId;
const data = {
  appointments: [{ proposal: "p1", user_id: "u-an", name: "K. Rao", for: "u-tl", for_name: "L. Thomas", role: "team_lead" as Role,
    from: "2027-01-03T18:30:00Z", until: "2027-01-08T18:30:00Z" }],
};
const users = [
  { user_id: "u-an", name: "K. Rao", role: "analyst" as Role, certificate: "registered" as const, active: true },
  { user_id: "u-tl", name: "L. Thomas", role: "team_lead" as Role, certificate: "registered" as const, active: true },
  { user_id: "u-io", name: "R. Sharma", role: "io" as Role, certificate: "registered" as const, active: true },
];
const show = (role: Role, list = data) =>
  renderToString(<ActingView role={role} data={list} users={role === "super_admin" ? users : []} />).replaceAll("<!-- -->", "");

describe("acting officers page", () => {
  it("belongs to those who propose and confirm", () => {
    for (const role of ["super_admin", "lab_manager", "auditor"] as const) expect(canOpen(role, page)).toBe(true);
    for (const role of ["io", "team_lead", "analyst"] as const) expect(canOpen(role, page)).toBe(false);
    expect(SCREENS[page]).toBeDefined();
  });

  it("lists who acts for whom, from the first day to the last, in IST", () => {
    const html = show("lab_manager");
    for (const text of ["K. Rao", "L. Thomas", "Team Lead", "04 Jan 2027", "08 Jan 2027"]) expect(html).toContain(text);
    expect(html).not.toContain("09 Jan 2027");
    expect(show("lab_manager", { appointments: [] })).not.toContain("K. Rao");
  });

  it("gives the Super Admin alone the form, without officers who can have no part", () => {
    const admin = show("super_admin", { appointments: [] });
    expect(admin.match(/type="date"/g)).toHaveLength(2);
    expect(admin).toContain("K. Rao");
    expect(admin).not.toContain("R. Sharma");
    for (const role of ["lab_manager", "auditor"] as const) expect(show(role)).not.toContain('type="date"');
  });
});

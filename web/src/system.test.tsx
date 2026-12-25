// The Super Admin's pages about the system: Roles (F5.12).
import { renderToString } from "react-dom/server";
import { describe, expect, it } from "vitest";
import type { Me, RolesPage } from "./api";
import { canOpen, entries } from "./nav";
import { resolve } from "./pages";
import { SCREENS } from "./screens";
import { RolesView } from "./system";

const html = (el: React.ReactElement) => renderToString(el).replaceAll("<!-- -->", "");
const admin: Me = { user_id: "u", role: "super_admin" };

const page: RolesPage = {
  roles: [
    { role: "analyst", may: [{ words: "Sign a report", from: ["report.signed"] }], never: ["Release a report alone"] },
    { role: "super_admin", may: [{ words: "See what each role may do", from: ["GET /api/roles"] }], never: ["Open your own activity log"] },
  ],
  two_persons: [{ what: "Change the Investigating Officer", first: "lab_manager", then: ["io"], actions: ["case.io_changed"] }],
};

describe("Roles", () => {
  it("shows what each role may and may never do, and what needs two persons", () => {
    const out = html(<RolesView data={page} />);
    for (const words of ["Analyst", "Sign a report", "Release a report alone", "Super Admin", "Open your own activity log",
      "Change the Investigating Officer", "Lab Manager", "Investigating Officer"]) {
      expect(out).toContain(words);
    }
    expect(out).toContain("Not allowed: ");
    // Read only, and no name of the code.
    expect(out).not.toContain("<button");
    expect(out).not.toContain("<input");
    expect(out).not.toContain("report.signed");
    expect(out).not.toContain("/api/");
  });

  it("is in the menu of the Super Admin alone", () => {
    expect(entries("super_admin").map((m) => m.label)).toContain("Roles");
    for (const role of ["io", "lab_manager", "team_lead", "analyst", "auditor"] as const) expect(canOpen(role, "roles")).toBe(false);
    const { body } = resolve(admin, "#/roles", SCREENS);
    expect(html(<>{body}</>)).not.toContain("not built");
  });
});

// F8.6 (FR-SIG-03): the page of the lists of cancelled certificates, and the warning on every page of those who
// see it.
//
// INTERFACE UNDER TEST
//   page "revocation-lists" in the menus of super_admin and lab_manager, with a screen in ./screens
//   ./revocation  RevocationListsView({ role, data }), data = the answer of GET /api/revocation-lists
//   Me.list_warning (GET /api/me): shown as it is, on every page.
import { renderToString } from "react-dom/server";
import { describe, expect, it } from "vitest";
import { AppView } from "./App";
import { errorFor, type Role } from "./api";
import { canOpen, type PageId } from "./nav";
import { RevocationListsView } from "./revocation";
import { SCREENS } from "./screens";

const noop = () => {};
const page = "revocation-lists" as PageId;
const data = {
  lists: [{ issuer: "CN=Test CA", number: "41", this_update: "2026-12-09T06:17:12Z", next_update: "2026-12-16T06:17:12Z", sha256: "ab".repeat(32) }],
  waiting: [{ id: "w1", content: "e30=", started_by: "admin1", expires_at: "2026-12-10T06:17:12Z" }],
};
const show = (role: Role, d = data) => renderToString(<RevocationListsView role={role} data={d} />).replaceAll("<!-- -->", "");

describe("lists of cancelled certificates", () => {
  it("is a page of the Super Admin and the Lab Manager only", () => {
    for (const role of ["super_admin", "lab_manager"] as const) expect(canOpen(role, page)).toBe(true);
    for (const role of ["io", "team_lead", "analyst", "auditor"] as const) expect(canOpen(role, page)).toBe(false);
    expect(SCREENS[page]).toBeDefined();
  });

  it("shows the newest list with its number and dates in IST", () => {
    const html = show("super_admin");
    expect(html).toContain("CN=Test CA");
    expect(html).toContain("41");
    expect(html).toContain("09 Dec 2026 11:47:12");
    expect(html).toContain("16 Dec 2026 11:47:12");
  });

  it("lets the Super Admin bring a list and the Lab Manager confirm it", () => {
    const admin = show("super_admin", { ...data, waiting: [] });
    expect(admin).toContain('type="file"');
    const manager = show("lab_manager");
    expect(manager).not.toContain('type="file"');
    expect(manager).toContain("admin1");
    expect(manager).toMatch(/<button[^>]*>[^<]*(<[^>]*>[^<]*)*?Sign/);
  });

  it("has plain words for a refused list", () => {
    const general = errorFor(422).message;
    for (const code of ["list_unreadable", "list_issuer", "list_old", "list_dates"]) {
      expect(errorFor(422, "", null, code).message).not.toBe(general);
    }
  });
});

describe("old list warning", () => {
  const view = (list_warning?: string) =>
    renderToString(<AppView session={{ state: "ok", me: { user_id: "u1", name: "V. Kapoor", role: "lab_manager", ...{ list_warning } } }} hash="" onSignedIn={noop} onSignOut={noop} />);

  it("is shown when the server gives it", () => {
    const warning = "The newest list of cancelled certificates is more than 7 days old.";
    expect(view(warning)).toContain(warning);
    expect(view()).not.toContain("more than 7 days old");
  });
});

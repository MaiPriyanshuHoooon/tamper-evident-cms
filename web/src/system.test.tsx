// The Super Admin's pages about the system: Roles (F5.12), System health (F5.13) and Backups (F5.14).
import { renderToString } from "react-dom/server";
import { describe, expect, it } from "vitest";
import type { BackupsPage, HealthPage, LastRun, Me, RolesPage } from "./api";
import { canOpen, entries } from "./nav";
import { resolve } from "./pages";
import { SCREENS } from "./screens";
import { BackupsView, HealthView, RolesView } from "./system";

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

const health: HealthPage = {
  checked_at: "2026-12-25T06:00:00Z",
  database: { reachable: true, bytes: 52_428_800 },
  storage: { free: 250_000_000_000, total: 1_000_000_000_000 },
  database_disk: null,
  auditor: { last_contact: "2026-12-25T05:59:30Z", difference_ms: 1200 },
  waiting_receipts: 0,
  lists: [{ authority: "CN=Test CA", issued: "2026-12-24T06:00:00Z", next_due: "2027-01-23T06:00:00Z" }],
  version: "",
};
const shownHealth = (more: Partial<HealthPage> = {}) => html(<HealthView data={{ ...health, ...more }} />);
const problems = (out: string) => out.split('class="status problem"').length - 1;

describe("System health", () => {
  it("shows the figures, and says plainly which are not known", () => {
    const out = shownHealth();
    for (const words of ["Reachable", "52 MB", "250 GB free of 1 TB", "1.2 seconds", "CN=Test CA", "1 day old"]) expect(out).toContain(words);
    // The disk of the database and the version.
    expect(out.split("Not known").length - 1).toBe(2);
    expect(problems(out)).toBe(0);
    expect(entries("super_admin").map((m) => m.label)).toContain("System health");
  });

  it("marks a silent Auditor, a wrong clock, an old list and an unreachable database", () => {
    expect(shownHealth({ auditor: null })).toContain("has not answered");
    expect(problems(shownHealth({ auditor: null }))).toBe(1);
    expect(problems(shownHealth({ auditor: { last_contact: "2026-12-25T05:00:00Z", difference_ms: 0 } }))).toBe(1);
    expect(problems(shownHealth({ auditor: { last_contact: "2026-12-25T05:59:30Z", difference_ms: -61_000 } }))).toBe(1);
    expect(problems(shownHealth({ lists: [{ authority: "A", issued: "2026-12-10T06:00:00Z", next_due: "2027-01-01T00:00:00Z" }] }))).toBe(1);
    expect(problems(shownHealth({ database: { reachable: false, bytes: null } }))).toBe(1);
    // A figure that cannot be read is never shown as zero or as none.
    const unread = shownHealth({ waiting_receipts: null, lists: null, storage: null });
    expect(unread).not.toContain("0 records");
    expect(unread).not.toContain("No list");
    expect(shownHealth({ lists: [] })).toContain("No list");
  });
});

const ran: LastRun = { state: "ok", ended: "2026-12-24T17:30:00Z" };
const backups = (backup: LastRun, filecopy: LastRun = ran) =>
  html(<BackupsView data={{ checked_at: "2026-12-25T06:00:00Z", backup, filecopy } satisfies BackupsPage} />);

describe("Backups", () => {
  it("says when both ended, and that the Auditor server's backup is not seen here", () => {
    const out = backups(ran);
    expect(out).toContain("24 Dec 2026 23:00:00 IST");
    expect(out.split("Succeeded").length - 1).toBe(2);
    expect(out).toContain("Auditor server");
    expect(out).not.toContain('class="banner"');
    expect(entries("super_admin").map((m) => m.label)).toContain("Backups");
  });

  it.each([
    ["failed", "Failed", "2026-12-24T17:30:00Z"],
    ["old", "No run in the last 26 hours", "2026-12-20T17:30:00Z"],
    ["missing", "No record of a run", ""],
    ["unreadable", "The record cannot be read", ""],
  ] as const)("warns when a run is %s, and claims no success for it", (state, words, ended) => {
    const out = backups({ state, ended });
    expect(out).toContain(words);
    expect(out).toContain('class="banner"');
    expect(out.split("Succeeded").length - 1).toBe(1);
    if (!ended) expect(out).toContain("Not known");
  });
});

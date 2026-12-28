// F5.24 to F5.27: the bell, the search from anywhere, Settings and the filters of the tables.
import { renderToString } from "react-dom/server";
import { describe, expect, it } from "vitest";
import type { Me, Role, TeamLeadDashboard } from "./api";
import { AUDITOR_SCREENS } from "./auditor/screens";
import { AssignView, TeamLeadDashboardView } from "./dashboards";
import { Bell } from "./notices";
import { fits } from "./fits";
import { localHits, wordsOf } from "./palette";
import { canOpen, type PageId } from "./nav";
import { resolve } from "./pages";
import { SCREENS } from "./screens";
import { narrowed, Table } from "./ui";

const me = (role: Role, more: Partial<Me> = {}): Me => ({ user_id: "u", name: "N", role, ...more });
const text = (node: React.ReactNode) => renderToString(<>{node}</>).replaceAll("<!-- -->", "");

describe("the bell (F5.24)", () => {
  it("opens the notices, with the changes of the account and their number", () => {
    const html = text(<Bell me={me("io", { secrets_changed: '[{"factor":"password","at":"2026-12-08T13:14:00Z"}]' })} />);
    expect(html).toMatch(/<button[^>]*popoverTarget="notices"/i);
    expect(html).toMatch(/new-count">1</);
    expect(html).toContain("If you did not do this, tell the Auditor.");
  });

  it("says so when the number of alerts is not known", () => {
    expect(text(<Bell me={me("lab_manager")} />)).toContain("Alerts: number not known");
    expect(text(<Bell me={me("io")} />)).not.toContain("not known");
  });
});

describe("the search from anywhere (F5.25)", () => {
  it("needs every word, in any order and case", () => {
    expect(fits("Print a receipt", "RECEIPT print")).toBe(true);
    expect(fits("Print a receipt", "receipt sign")).toBe(false);
  });

  it("lists only the pages of the role", () => {
    const titles = (role: Role) => localHits(me(role), "").map((h) => h.title);
    expect(titles("io")).toContain("New case");
    expect(titles("super_admin")).not.toContain("New case");
    expect(titles("super_admin")).not.toContain("Find cases");
  });

  it("finds a Help topic of the role", () => {
    expect(localHits(me("io"), "register").map((h) => h.group)).toContain("Help");
    expect(localHits(me("analyst"), "register a case")).toEqual([]);
  });

  it("finds a word inside a page of the role, and never on a page that the role cannot open", () => {
    expect(localHits(me("lab_manager"), "acceptance").some((h) => h.group === "On other pages" && h.to === "#/dashboard")).toBe(true);
    for (const role of ["io", "lab_manager", "team_lead", "analyst", "auditor", "super_admin"] as const) {
      expect(Object.keys(wordsOf(role)).length, role).toBeGreaterThan(2);
      for (const page of Object.keys(wordsOf(role))) expect(canOpen(role, page as PageId), `${role} ${page}`).toBe(true);
    }
  });

  it("holds only words of the program, no data of a case", () => {
    const source = Object.values(import.meta.glob<string>(["./**/*.{ts,tsx}", "!./**/*.test.*"], { eager: true, query: "?raw", import: "default" })).join("\n");
    for (const role of ["io", "lab_manager", "team_lead", "analyst", "auditor", "super_admin"] as const)
      for (const { on, inside = [] } of Object.values(wordsOf(role))) for (const w of [...on, ...inside]) expect(source.includes(`"${w}"`), w).toBe(true);
  });
});

describe("Settings (F5.26)", () => {
  it("is on both servers for each role that signs in there", () => {
    for (const role of ["io", "lab_manager", "team_lead", "analyst", "auditor", "super_admin"] as const) {
      expect(text(resolve(me(role), "#/settings", SCREENS).body), role).toContain("Appearance");
    }
    expect(text(resolve(me("auditor"), "#/settings", AUDITOR_SCREENS).body)).toContain("Appearance");
  });
});

describe("the filters of a table (F5.27)", () => {
  const rows = ["Open", "Open", "Closed", "On hold", "Open"].map((status, n) => ({ n, status }));
  const columns = [{ head: "No", cell: (r: (typeof rows)[0]) => r.n }, { head: "Status", cell: (r: (typeof rows)[0]) => r.status, filter: (r: (typeof rows)[0]) => r.status }];
  const table = (some: typeof rows) => text(<Table label="x" rows={some} rowKey={(r) => String(r.n)} empty="none" columns={columns} />);

  it("keep the rows with the chosen word, and all rows with none", () => {
    expect(narrowed(rows, columns, { Status: "Open" }).map((r) => r.n)).toEqual([0, 1, 4]);
    expect(narrowed(rows, columns, {})).toEqual(rows);
  });

  it("offer each word once, and nothing on a short list", () => {
    expect(table(rows).match(/<option/g)).toHaveLength(4);
    expect(table(rows.slice(0, 4))).not.toContain("<select");
  });
});

describe("the Team Lead's two pages", () => {
  const data: TeamLeadDashboard = {
    awaiting_assignment: 1, in_examination: 0, awaiting_review: 1, returned: 0, analysts: [{ user_id: "an", name: "An", open_items: 1 }],
    assign: [{ case_ref: "299/2026", title: "t", priority: "urgent", accepted_at: "2026-12-08T13:14:00Z", items: [{ mark: "A", type: "computer", description: "Laptop" }] }],
    review: [{ case_ref: "300/2026", title: "r", priority: "urgent" }],
  };
  it("differ: the choice of an analyst is only on Assign analyst", () => {
    const first = text(<TeamLeadDashboardView data={data} />);
    expect(first).not.toContain("<select");
    expect(first).toContain("#/technical-review/300%2F2026");
    expect(text(<AssignView data={data} picks={{}} onPick={() => {}} />)).toContain("<select");
  });
});

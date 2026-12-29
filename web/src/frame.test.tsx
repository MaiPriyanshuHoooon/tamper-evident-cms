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
import type { Rule } from "./colfilter";
import { Status } from "./status";
import { Choice, filtersOf, FilterNote, narrowed, Table, withRules } from "./ui";

const me = (role: Role, more: Partial<Me> = {}): Me => ({ user_id: "u", name: "N", role, ...more });
const text = (node: React.ReactNode) => renderToString(<>{node}</>).replaceAll("<!-- -->", "");

describe("the bell (F5.24)", () => {
  it("opens the notices, with the changes of the account and their number", () => {
    const html = text(<Bell me={me("io", { secrets_changed: '[{"factor":"password","at":"2026-12-08T13:14:00Z"}]' })} />);
    expect(html).toMatch(/<button[^>]*popoverTarget="notices"/i);
    expect(html).toMatch(/new-count">1</);
    expect(html).toContain("If you did not do this, tell the Auditor.");
  });

  it("never says that there is nothing before its lists were read", () => {
    expect(text(<Bell me={me("io")} />)).toContain("Reading what waits for you");
    expect(text(<Bell me={me("io")} />)).not.toContain("Nothing new");
    expect(text(<Bell me={me("auditor", { alerts: 0 })} accountsOnly />)).toContain("Nothing new");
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

describe("the filter in the heading of a column (F5.32)", () => {
  const rows = [
    ["09 Dec 2026 11:47:12", "Open", "Phone"], ["09 Dec 2026 12:30:40", "Closed", "Laptop"], ["10 Dec 2026 08:00:00", "Open", "Disk of the phone"], ["—", "Open", "Card"],
  ].map(([time, status, title], n) => ({ n: n + 1, time: time!, status: status!, title: title! }));
  type Row = (typeof rows)[0];
  const columns = [
    { head: "No", cell: (r: Row) => <span className="mono">#{r.n}</span> },
    { head: "Time", cell: (r: Row) => <span className="mono">{r.time}</span> },
    { head: "Status", cell: (r: Row) => <Status kind="done" label={r.status} /> },
    { head: "Title", cell: (r: Row) => <strong>{r.title}</strong> },
    { head: "Open", cell: (r: Row) => <a href="#">Review<span className="sr-only"> {r.n}</span></a> },
  ];
  const can = filtersOf(rows, columns);
  const left = (rules: Record<string, Rule>) => narrowed(rows, columns, rules, can).map((r) => r.n);

  it("suits what the column shows, and is not there for a column of buttons", () => {
    expect(can.No?.kind).toBe("number");
    expect(can.Time?.kind).toBe("time");
    expect(can.Status).toEqual({ kind: "text", words: ["Closed", "Open"] });
    expect(can.Title).toEqual({ kind: "text", words: [] });
    expect(can.Open).toBeNull();
    expect(text(<Table label="x" rows={rows} rowKey={(r) => String(r.n)} empty="none" columns={columns} />).match(/class="col-filter/g)).toHaveLength(4);
  });

  it("reads the words that a column names itself when its cell cannot be read", () => {
    const Drawn = ({ of }: { of: string }) => <b>{of}</b>;
    const own = [{ head: "Result", cell: (r: Row) => <Drawn of={r.status} />, filter: (r: Row) => r.status }];
    const kinds = filtersOf(rows, own);
    expect(kinds.Result?.words).toEqual(["Closed", "Open"]);
    expect(narrowed(rows, own, { Result: { picked: ["Closed"] } }, kinds).map((r) => r.n)).toEqual([2]);
    expect(narrowed(rows, own, { Result: { text: "clo" } }, kinds).map((r) => r.n)).toEqual([2]);
  });

  it("keeps a day in full, a minute in full, and no row without a time", () => {
    expect(left({ Time: { to: "2026-12-09" } })).toEqual([1, 2]);
    expect(left({ Time: { from: "2026-12-09", fromTime: "12:00", to: "2026-12-09", toTime: "12:30" } })).toEqual([2]);
    expect(left({ Time: { from: "2026-12-10" } })).toEqual([3]);
  });

  it("joins the columns, and an empty rule hides nothing", () => {
    expect(left({ Title: { text: "phone" }, Status: { picked: ["Open"] }, No: { from: "2" } })).toEqual([3]);
    expect(left({ Title: { text: " " }, Status: { picked: [] } })).toEqual([1, 2, 3, 4]);
  });

  it("reads no field that is to be filled in, and keeps the kind of a rule in use when other rows come", () => {
    const field = [{ head: "Seal", cell: (r: Row) => <Choice legend="Seal" name={`s${r.n}`} value={r.n > 2 ? "yes" : "no"} onChange={() => {}} options={[["yes", "Intact"], ["no", "Not intact"]]} /> }];
    expect(filtersOf(rows, field).Seal).toBeNull();
    const now = { Ended: { kind: "text" as const, words: ["Not ended"] } };
    expect(withRules(now, { Ended: { from: "2026-12-10", kind: "date" } }).Ended?.kind).toBe("date");
    expect(withRules(now, { Ended: { kind: "date" } })).toEqual(now);
  });

  it("tells of a hidden row with a problem, on the screen and on paper", () => {
    const note = (rules: Record<string, Rule>, more?: boolean) => text(
      <FilterNote all={rows} rows={narrowed(rows, columns, rules, can)} bad={(r) => r.status === "Closed"} more={more} onClear={() => {}} />);
    const hidden = note({ Title: { text: "phone" } });
    expect(hidden).toContain("2 of 4 rows shown.");
    expect(hidden).toContain("<strong>1 row with a problem is hidden.</strong>");
    expect(hidden.replace(/<button.*?<\/button>/, "")).not.toContain("no-print");
    expect(note({ Status: { picked: ["Closed"] } })).not.toContain("hidden");
    expect(note({ Status: { picked: ["Closed"] } }, true)).toContain("Only the rows on this page are filtered.");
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

// Find cases (F5.15): the search page of the officers who have a list of cases.
import { renderToString } from "react-dom/server";
import { describe, expect, it } from "vitest";
import { HelpView } from "./help";
import { canOpen, entries } from "./nav";
import { resolve } from "./pages";
import { SCREENS } from "./screens";
import { searchPath, SearchResults, SearchView, type Found } from "./search";
import { CustodyScreen } from "./timeline";

const found: Found = {
  total: 60, page: 1, page_size: 50,
  cases: [
    { case_ref: "311/2026", title: "Online bank fraud", fir_no: "123/2026", police_station: "Central PS", officer: "Inspector Sharma", priority: "urgent", due_date: "2026-12-05", status: "in_examination", on_hold: false, overdue: true },
    { case_ref: "296/2026", title: "Vehicle theft", police_station: "Harbour Road", officer: "Inspector Iyer", priority: "routine", status: "released", on_hold: true, overdue: false },
  ],
};
const text = (html: string) => html.replace(/<!-- -->/g, "");

describe("Find cases", () => {
  it("shows the cases with the number over all pages, and says which is overdue or on hold", () => {
    const html = text(renderToString(<SearchResults data={found} onPage={() => {}} />));
    expect(html).toContain("60 cases");
    expect(html).toContain("Page 1 of 2");
    expect(html).toContain("#/custody/311%2F2026");
    expect(html).toContain("Overdue");
    expect(html).toContain("On hold");
    expect(html).toContain("Harbour Road");
    expect(html).toContain("05 Dec 2026");
    expect(html).toMatch(/disabled=""[^>]*>Previous/);
    expect(html).not.toMatch(/disabled=""[^>]*>Next/);
  });

  it("has an empty state and no pages for nothing", () => {
    const html = text(renderToString(<SearchResults data={{ ...found, total: 0, cases: [] }} onPage={() => {}} />));
    expect(html).toContain("No case found.");
    expect(html).toContain("0 cases");
    expect(html).not.toContain("Next");
  });

  it("says when holds are not known", () => {
    const html = renderToString(<SearchResults data={{ ...found, alert: { case_ref: "", unknown: true, detail: "not known" } }} onPage={() => {}} />);
    expect(html).toContain("Integrity alerts cannot be shown");
  });

  it("asks the server with what was chosen, and nothing else", () => {
    const none = { q: "", status: "", hold: false, overdue: false };
    expect(searchPath(none, 1)).toBe("/api/cases/search");
    expect(searchPath({ q: " a&b %_ ", status: "closed", hold: true, overdue: true }, 3)).toBe(
      "/api/cases/search?q=a%26b+%25_&status=closed&hold=1&overdue=1&page=3",
    );
  });

  it("limits the words typed", () => {
    const html = renderToString(<SearchView />);
    expect(html).toContain('maxLength="100"');
  });

  it("has a menu entry and a page of its own for the officers who have a list of cases, and for no other", () => {
    for (const role of ["io", "lab_manager", "team_lead", "analyst", "auditor", "super_admin"] as const) {
      const officer = role !== "auditor" && role !== "super_admin";
      expect(entries(role).some((e) => e.page === "search")).toBe(officer);
      expect(canOpen(role, "search")).toBe(officer);
    }
    expect(renderToString(<>{resolve({ user_id: "u", role: "analyst" }, "#/search", SCREENS).body}</>)).toContain("Find cases");
    expect(renderToString(<CustodyScreen caseRef="" />)).not.toContain("Find cases");
  });

  it("is in the Help of those officers", () => {
    for (const role of ["io", "lab_manager", "team_lead", "analyst", "auditor", "super_admin"] as const) {
      expect(renderToString(<HelpView role={role} />).includes("Find a case")).toBe(role !== "auditor" && role !== "super_admin");
    }
  });
});

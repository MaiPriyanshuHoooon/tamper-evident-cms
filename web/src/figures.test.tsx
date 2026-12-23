// F10.3 (FR-DASH-04): the Lab Manager's figures page. The server counts; the page shows.
//
// THE INTERFACE UNDER TEST
//
//   FiguresView({ data })  in figures.tsx; data is the answer of GET /api/figures (server/internal/api/figures_test.go)
//   nav.ts                 page "figures", in the Lab Manager's menu only
//   durations              "2 d 3 h", "3 h 30 min", "40 min"
import { renderToString } from "react-dom/server";
import { describe, expect, it } from "vitest";
import type { Role } from "./api";
import { FiguresView } from "./figures";
import { canOpen, entries, ROLE_NAMES, type PageId } from "./nav";

const html = (el: React.ReactElement) => renderToString(el).replaceAll("<!-- -->", "");

const data = {
  month: "2026-11",
  turnaround: { cases: 3, average_seconds: 2 * 86400 + 3 * 3600 },
  steps: [
    { state: "submitted", count: 5, average_seconds: 12600 },
    { state: "in_examination", count: 2, average_seconds: 2400 },
    { state: "resealed", count: 0, average_seconds: 0 },
  ],
  rejections: [{ unit: "Cyber Crime Unit", count: 1, cases: [{ case_ref: "501/2026", reason: "Seal photograph missing", at: "2026-11-30T11:00:00Z" }] }],
};

describe("the figures page", () => {
  it("shows the turnaround, the time at each step and each rejection with its reason", () => {
    const page = html(<FiguresView data={data} />);
    for (const part of ["2 d 3 h", "3 h 30 min", "40 min", "Cyber Crime Unit", "501/2026", "Seal photograph missing", "30 Nov 2026 16:30:00"]) {
      expect(page).toContain(part);
    }
  });

  it("says so when there is nothing in the month, and shows no time of nought", () => {
    const page = html(<FiguresView data={{ month: "2026-10", turnaround: { cases: 0, average_seconds: 0 }, steps: [], rejections: [] }} />);
    expect(page).toContain("No report was released in this month");
    expect(page).toContain("No case was sent back in this month");
    expect(page).not.toContain("0 min");
  });

  it("is the Lab Manager's alone", () => {
    const figures = "figures" as PageId;
    for (const role of Object.keys(ROLE_NAMES) as Role[]) {
      expect(canOpen(role, figures), role).toBe(role === "lab_manager");
    }
    expect(entries("lab_manager").map((m) => m.page)).toContain(figures);
  });
});

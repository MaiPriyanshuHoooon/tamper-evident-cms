// F5.17: charts on the Lab Manager's figures, and a monthly report to print.
//
// UNDER TEST
//   FiguresView({ data, printed? })  in figures.tsx: under the tables, bars drawn as SVG with the same numbers as
//                                    text; a heading and a note that show only on paper; a print button
import { renderToString } from "react-dom/server";
import { describe, expect, it } from "vitest";
import { FiguresView } from "./figures";

const html = (el: React.ReactElement) => renderToString(el).replaceAll("<!-- -->", "");
const data = {
  month: "2026-11",
  turnaround: { cases: 1, average_seconds: 3600 },
  steps: [
    { state: "submitted", count: 5, average_seconds: 12600 },
    { state: "in_examination", count: 2, average_seconds: 3150 },
    { state: "resealed", count: 0, average_seconds: 0 },
  ],
  rejections: [
    { unit: "Anti Narcotics Unit", count: 4, cases: [] },
    { unit: "Cyber Crime Unit", count: 1, cases: [] },
  ],
};
const charts = (page: string) => page.match(/<figure class="chart">[^]*?<\/figure>/g) ?? [];

describe("the charts of the figures", () => {
  it("draw each number of the tables as a bar with the number in words beside it", () => {
    const [steps = "", units = ""] = charts(html(<FiguresView data={data} />));
    expect(steps).toContain("Average time at each step");
    for (const part of ["Awaiting acceptance", "3 h 30 min", "52 min", "Examination"]) expect(steps).toContain(part);
    // The longest bar is full; the others are in proportion; a step with nothing finished has none.
    expect(steps.match(/class="chart-bar" width="[^"]*"/g)).toEqual(['class="chart-bar" width="100%"', 'class="chart-bar" width="25%"']);
    expect(steps).toContain("—");
    expect(units).toContain("Cases sent back by unit");
    for (const part of ["Anti Narcotics Unit", "4 cases", "Cyber Crime Unit", "1 case<"]) expect(units).toContain(part);
    expect(units.match(/class="chart-bar" width="[^"]*"/g)).toEqual(['class="chart-bar" width="100%"', 'class="chart-bar" width="25%"']);
    // The bar is a picture only: the words carry the number.
    expect(steps).toContain('aria-hidden="true"');
  });

  it("are left out for a month with nothing, and the tables stay", () => {
    const page = html(<FiguresView data={{ month: "2026-10", turnaround: { cases: 0, average_seconds: 0 }, steps: [{ state: "submitted", count: 0, average_seconds: 0 }], rejections: [] }} />);
    expect(charts(page)).toEqual([]);
    expect(page).toContain("Times finished");
  });
});

describe("the monthly report", () => {
  it("names the month and when it was made, and can be printed", () => {
    const page = html(<FiguresView data={data} printed={new Date("2026-12-26T10:00:00Z")} />);
    for (const part of ["Print the monthly report", "Monthly report for November 2026", "26 Dec 2026 15:30:00", "not signed"]) {
      expect(page).toContain(part);
    }
  });
});

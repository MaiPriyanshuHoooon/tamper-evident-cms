// The queue offers the reveal on each item the server marks, not only on the next one (M5 C2).
import { renderToString } from "react-dom/server";
import { describe, expect, it } from "vitest";
import type { AnalystDashboard } from "./api";
import { AnalystDashboardView } from "./dashboards";

const item = (mark: string, reveal?: boolean) =>
  ({ case_ref: "318/2026", mark, description: "Mobile phone", priority: "critical" as const, status: "received", on_hold: false, reveal });
const view = (d: Partial<AnalystDashboard>) =>
  renderToString(<AnalystDashboardView now={new Date("2026-12-10T00:00:00Z")} data={{ items_with_me: 3, critical: 3, on_hold: 0, returned: 0, items: [], ...d }} />).replaceAll("<!-- -->", "");
const buttons = (out: string) => out.split("Reveal lock PIN · Sign").length - 1;

describe("an analyst with several items", () => {
  it("can reveal each one that the server marks, also when another item is next", () => {
    const out = view({ items: [item("A"), item("B", true), item("C", true)], next: { case_ref: "318/2026", mark: "A", lock_held: false, steps: [] } });
    expect(buttons(out)).toBe(2);
    expect(out).toContain("Lock PIN · 318/2026, item B");
    expect(out).toContain("Lock PIN · 318/2026, item C");
    expect(out).not.toContain("Lock PIN · 318/2026, item A");
  });

  it("is told that the next item's lock is held, with no button while it cannot be revealed", () => {
    const out = view({ items: [item("A")], next: { case_ref: "318/2026", mark: "A", lock_held: true, steps: [] } });
    expect(out).toContain("Lock PIN · 318/2026, item A");
    expect(out).toContain("Held, hidden");
    expect(buttons(out)).toBe(0);
  });
});

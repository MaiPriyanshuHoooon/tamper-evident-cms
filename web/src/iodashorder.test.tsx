// The note over the IO's cases says the order the server gives: the queue's (M5 C11, FR-CASE-05).
import { renderToString } from "react-dom/server";
import { expect, it } from "vitest";
import { IoDashboardView } from "./dashboards";

it("says that the cases are sorted by priority and legal due date", () => {
  const out = renderToString(<IoDashboardView data={{ open_cases: 0, on_hold: 0, returned_to_me: 0, items_to_collect: 0, cases: [], collect: [], reports: [] }} />);
  expect(out).toContain("Sorted by priority, then legal due date");
  expect(out).not.toContain("Latest activity");
});

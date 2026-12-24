// The page shows nothing about the hourly check: the main server is not told when it last finished (M5 C10).
import { renderToString } from "react-dom/server";
import { expect, it } from "vitest";
import type { Timeline } from "./api";
import { TimelineView } from "./timeline";

it("does not say that the hourly check has not run", () => {
  // As the server answers it.
  const data: Timeline = {
    case_ref: "318/2026", title: "Threats", on_hold: false, case_blocks: { count: 1, missing: 0 },
    checks: { chain: "match", tables: "match", auditor_copy: "match", receipts: "match" }, steps: [], remaining: [], files: [],
  };
  const out = renderToString(<TimelineView data={data} />);
  expect(out).not.toContain("Hourly check");
  expect(out).not.toContain("Not run yet");
});

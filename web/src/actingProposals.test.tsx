// M10 review C5 (FR-AUTH-06): the page "acting" lists the proposals that wait for a second officer, marked as waiting.
import { renderToString } from "react-dom/server";
import { describe, expect, it } from "vitest";
import { ActingView } from "./acting";

const row = { proposal: "p2", user_id: "u-an", name: "K. Rao", for: "u-tl", for_name: "L. Thomas", role: "team_lead" as const,
  from: "2027-01-03T18:30:00Z", until: "2027-01-08T18:30:00Z" };
const show = (waiting: (typeof row & { ends?: boolean })[]) =>
  renderToString(<ActingView role="super_admin" data={{ appointments: [], waiting }} users={[]} />);

describe("proposals of acting officers that wait", () => {
  it("are listed and marked as waiting", () => {
    const html = show([row, { ...row, proposal: "p3", name: "M. Gill", ends: true }]);
    for (const text of ["Waiting for confirmation", "K. Rao", "L. Thomas", "04 Jan 2027", "New appointment", "M. Gill", "Early end"])
      expect(html).toContain(text);
  });

  it("have no card when nothing waits", () => {
    expect(show([])).not.toContain("Waiting for confirmation");
  });
});

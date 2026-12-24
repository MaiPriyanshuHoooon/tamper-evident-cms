// S4 of the security audit of M5: the present analyst is left out of the change of analyst by user ID, not by name.
import { renderToString } from "react-dom/server";
import { describe, expect, it } from "vitest";
import type { CaseRecord } from "./record";
import { AnalystChangeView } from "./several";
import { submitted } from "./testRecord";

describe("S4: change of analyst with two analysts of one name", () => {
  it("offers the namesake and not the present analyst", () => {
    const data: CaseRecord = {
      ...submitted, status: "in_examination",
      items: [{ mark: "A", type: "mobile", description: "Phone", status: "received", seal_no: "S", analyst: "Anil Das", analyst_id: "u-an", mine: false }],
    };
    const analysts = [{ user_id: "u-an", name: "Anil Das", open_items: 1 }, { user_id: "u-an7", name: "Anil Das", open_items: 0 }];
    const page = renderToString(<AnalystChangeView data={data} analysts={analysts} forms={{}} set={() => {}} />).replaceAll("<!-- -->", "");
    expect(page).toContain('value="u-an7"');
    expect(page).not.toContain('value="u-an"');
    expect(page).toContain("Analyst: Anil Das (u-an)");
  });
});

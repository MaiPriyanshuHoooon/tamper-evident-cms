// F11.1 (FR-RET-02): the retention period on the case page. The rules are the
// server's; here is what the officers are shown and what they sign.
//
// THE INTERFACE UNDER TEST, in caseItems.tsx
//
//   retentionData(keepUntil, reason)   the data of case.retention_set, or null
//   CaseItemsView                      data.retention {keep_until, reason}
import { renderToString } from "react-dom/server";
import { describe, expect, it } from "vitest";
import * as caseItems from "./caseItems";
import type { CaseRecord } from "./record";
import { submitted } from "./testRecord";

const html = (el: React.ReactElement) => renderToString(el).replaceAll("<!-- -->", "");
const page = (status: string, over: Record<string, unknown> = {}) => {
  const data = {
    ...submitted, status,
    items: [{ mark: "A", type: "mobile", description: "Mobile phone, Acme X1", status: "returned", seal_no: "S-1", analyst: "Anil Das", mine: true }],
    ...over,
  } as CaseRecord;
  return html(<caseItems.CaseItemsView data={data} form={caseItems.emptyItems()} set={() => {}} />);
};
const retention = { keep_until: "2036-12-31", reason: "Rule of the laboratory." };

describe("the retention period", () => {
  it("is shown, and says when none is set", () => {
    const shown = page("closed", { retention });
    expect(shown).toContain("31 Dec 2036");
    expect(shown).toContain("Rule of the laboratory.");
    expect(page("closed")).toContain("No retention period is set");
  });

  it("is signed with its day and reason, and not without both", () => {
    const { retentionData } = caseItems as unknown as { retentionData: (day: string, why: string) => unknown };
    expect(retentionData("2036-12-31", " Rule. ")).toEqual({ keep_until: "2036-12-31", reason: "Rule." });
    expect(retentionData("", "Rule.")).toBeNull();
    expect(retentionData("2036-12-31", "  ")).toBeNull();
  });
});

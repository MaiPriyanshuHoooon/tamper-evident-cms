// F11.2 (FR-RET-02): the erasure order on the case page. The rules are the
// server's; here is what the officers are shown and what they sign.
//
// THE INTERFACE UNDER TEST, in caseItems.tsx
//
//   erasureData(form)                  the data of erasure.ordered, or null. form: {ground, reason, method,
//                                      mediaBy, teamLead, orderNo, order: {sha256} | null}
//   CaseItemsView                      data.team_leads [{user_id, name}],
//                                      data.erasure {block, ground, order_no?, method, media_by, reason,
//                                      files_remaining}, status "erased"
import { renderToString } from "react-dom/server";
import { describe, expect, it } from "vitest";
import * as caseItems from "./caseItems";
import type { CaseRecord } from "./record";
import { HASH, submitted } from "./testRecord";

const html = (el: React.ReactElement) => renderToString(el).replaceAll("<!-- -->", "");
const page = (status: string, over: Record<string, unknown> = {}) => {
  const data = {
    ...submitted, status,
    items: [{ mark: "A", type: "mobile", description: "Mobile phone, Acme X1", status: "returned", seal_no: "S-1", analyst: "Anil Das", mine: true }],
    ...over,
  } as CaseRecord;
  return html(<caseItems.CaseItemsView data={data} form={caseItems.emptyItems()} set={() => {}} />);
};
const ORDER = "Order erasure of the files";

describe("the erasure order", () => {
  const form = { ground: "court_order", reason: "Ordered.", method: "destroy", mediaBy: "R. Singh", teamLead: "u-tl", orderNo: "CJM/45", order: { sha256: HASH } };
  const build = (f: Record<string, unknown>) =>
    (caseItems as unknown as { erasureData: (f: unknown) => unknown }).erasureData(f);

  it("is offered for a closed case that is not on hold", () => {
    const team_leads = [{ user_id: "u-tl", name: "Tara Lal" }];
    expect(page("closed", { team_leads })).toContain(ORDER);
    expect(page("closed", { team_leads })).toContain("Tara Lal");
    expect(page("released", { team_leads })).not.toContain(ORDER);
    expect(page("closed", { team_leads, on_hold: true })).not.toContain(ORDER);
  });

  it("signs the ground, the method, who handles the media and the second officer", () => {
    expect(build(form)).toEqual({
      ground: "court_order", reason: "Ordered.", method: "destroy", media_by: "R. Singh", team_lead: "u-tl",
      order_no: "CJM/45", order: { alg: "SHA-256", sha256: HASH },
    });
    expect(build({ ...form, ground: "period_over", orderNo: "", order: null })).toEqual({
      ground: "period_over", reason: "Ordered.", method: "destroy", media_by: "R. Singh", team_lead: "u-tl",
    });
    for (const missing of [{ reason: " " }, { method: "" }, { mediaBy: "" }, { teamLead: "" }, { orderNo: "" }, { order: null }]) {
      expect(build({ ...form, ...missing })).toBeNull();
    }
  });

  it("leaves an erased case with its record, and says what was ordered and what is still stored", () => {
    const erasure = { block: 44, ground: "court_order", order_no: "CJM/45", method: "destroy", media_by: "R. Singh", reason: "Ordered.", files_remaining: 3 };
    const shown = page("erased", { erasure });
    for (const part of ["erased", "CJM/45", "destroy", "R. Singh", "3 files are still in the storage"]) {
      expect(shown.toLowerCase()).toContain(part.toLowerCase());
    }
    expect(shown).not.toContain("Reopen for an amended report");
    expect(shown).not.toContain(ORDER);
  });
});

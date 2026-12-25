// Q28 (FR-AUTH-06, FR-LED-05): the Lab Manager is offered the correction of an acceptance that an acting officer
// signed, when the server says so; and an appointment may name today.
import { renderToString } from "react-dom/server";
import { describe, expect, it } from "vitest";
import { CaseItemsView, emptyItems } from "./caseItems";
import type { CaseRecord } from "./record";
import { submitted } from "./testRecord";

const page = (acceptance: { mine: boolean; may_correct?: boolean }) => {
  const data = {
    ...submitted, status: "accepted", items: [],
    acceptance: { block: 9, ...acceptance, data: { checks: { notes: "Box dented" }, items: [] } },
  } as CaseRecord;
  return renderToString(<CaseItemsView data={data} form={emptyItems()} set={() => {}} />);
};

describe("an acceptance that an acting officer signed", () => {
  it("can be corrected by the Lab Manager only when the server says so", () => {
    expect(page({ mine: false, may_correct: true })).toContain("Correct the acceptance");
    expect(page({ mine: false })).not.toContain("Correct the acceptance");
  });
});

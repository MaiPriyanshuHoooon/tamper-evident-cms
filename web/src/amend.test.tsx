// F10.2 (FR-WF-16): the pages of a reopening. The rules are the server's; here is what the officers are shown and
// what they sign.
//
// THE INTERFACE UNDER TEST
//
//   reopenData(marks: Record<mark, boolean>, reason)  in caseItems.tsx: the data of case.reopened, or null
//   reportErrors(mark, form, reopened)                in examine.tsx: form.changes is needed for a reopened item
//   reportData(mark, form)                            adds "changes" when the form has it
//   CaseRecord                                        items[].reopened, items[].versions [{version, sha256,
//                                                     released_at, changes?}], items[].report.changes
//   IoDashboard cases[].reopened
import { renderToString } from "react-dom/server";
import { describe, expect, it } from "vitest";
import type { IoDashboard, LabManagerDashboard } from "./api";
import { CaseItemsView, emptyItems, reopenData } from "./caseItems";
import { IoDashboardView, LabManagerDashboardView } from "./dashboards";
import { emptyWork, reportData, reportErrors, WorkView } from "./examine";
import type { CaseRecord } from "./record";
import { emptyReview, ReviewView } from "./review";
import { HASH, HASH2, submitted } from "./testRecord";

const html = (el: React.ReactElement) => renderToString(el).replaceAll("<!-- -->", "");
const noop = () => {};
const file = (sha256: string) => ({ name: "f.pdf", size: 3, sha256 });
const report = { sha256: HASH, log: HASH2, tool: "Cellebrite", tool_version: "7.6", by: "Anil Das" };

const record = (status: string, over: Record<string, unknown> = {}, rec: Partial<CaseRecord> = {}): CaseRecord => ({
  ...submitted, status,
  items: [{ mark: "A", type: "mobile", description: "Mobile phone, Acme X1", status: "reported", seal_no: "S-1", analyst: "Anil Das", mine: true, report, ...over }],
  ...rec,
});

const items = (data: CaseRecord) => html(<CaseItemsView data={data} form={emptyItems()} set={noop} />);
const OFFER = "Reopen for an amended report";

describe("reopening by the Lab Manager", () => {
  it("is offered for a released or closed case only", () => {
    expect(items(record("released"))).toContain(OFFER);
    expect(items(record("closed", { status: "returned" }))).toContain(OFFER);
    for (const data of [record("resealed", { status: "resealed" }), record("final_review"), record("released", {}, { on_hold: true })]) {
      expect(items(data)).not.toContain(OFFER);
    }
  });

  it("signs the chosen items and the reason, and nothing without both", () => {
    expect(reopenData({ A: true, B: false }, " The court asked for more. ")).toEqual({ items: ["A"], reason: "The court asked for more." });
    expect(reopenData({ A: true }, "  ")).toBeNull();
    expect(reopenData({ A: false }, "x")).toBeNull();
  });

  it("can be reached from the dashboard for a closed case", () => {
    const data: LabManagerDashboard = {
      awaiting_acceptance: 0, awaiting_final_review: 0, on_hold: 0, awaiting_return: 0, analysts: [],
      cases: [{ case_ref: "296/2026", title: "Vehicle theft", requested: "routine", analysts: [], status: "closed", on_hold: false }],
    };
    expect(html(<LabManagerDashboardView data={data} now={new Date("2026-12-09T05:00:00Z")} />)).toContain("#/case-items/296%2F2026");
  });

  it("lists every released version of an item", () => {
    const page = items(record("released", {
      versions: [
        { version: 1, sha256: HASH, released_at: "2026-12-08T11:40:00Z" },
        { version: 2, sha256: HASH2, released_at: "2026-12-20T11:40:00Z", changes: "Adds the deleted messages." },
      ],
    }));
    for (const part of ["Version 1", "Version 2", HASH, HASH2, "Adds the deleted messages.", "20 Dec 2026 17:10:00"]) {
      expect(page).toContain(part);
    }
  });
});

describe("the amended report", () => {
  const full = { report: file(HASH), log: file(HASH2), tool: "Cellebrite", version: "7.6" };

  it("needs a statement of what changed, which is signed", () => {
    expect(Object.keys(reportErrors("A", full, true))).toEqual(["A.changes"]);
    expect(Object.keys(reportErrors("A", { ...full, changes: "  " }, true))).toEqual(["A.changes"]);
    expect(reportErrors("A", { ...full, changes: "Adds messages." }, true)).toEqual({});
    expect(reportData("A", { ...full, changes: " Adds messages. " }).reports[0]).toMatchObject({ changes: "Adds messages." });
    expect(reportData("A", full).reports[0]).not.toHaveProperty("changes");
  });

  it("asks for the statement on a reopened item only", () => {
    const work = (reopened: boolean) =>
      html(<WorkView data={record("in_examination", { status: "verified", reopened })} form={emptyWork()} set={noop} shown={{}} onShow={noop} />);
    expect(work(true)).toContain("What changed in this version");
    expect(work(false)).not.toContain("What changed in this version");
  });

  it("shows the statement to the reviewer who approves it", () => {
    const data = record("tech_review", { reopened: true, report: { ...report, changes: "Adds the deleted messages." } });
    const page = html(<ReviewView data={data} stage="technical" form={emptyReview()} set={noop} shown={false} onShow={noop} />);
    expect(page).toContain("Adds the deleted messages.");
  });
});

describe("the IO", () => {
  it("is told that the case is reopened, and keeps the released report", () => {
    const data: IoDashboard = {
      open_cases: 1, on_hold: 0, returned_to_me: 0, items_to_collect: 0, collect: [],
      cases: [{ case_ref: "296/2026", title: "Vehicle theft", status: "in_examination", on_hold: false, reopened: true } as IoDashboard["cases"][number]],
      reports: [{ case_ref: "296/2026", kind: "report", released_at: "2026-12-08T11:40:00Z" }],
    };
    const page = html(<IoDashboardView data={data} />);
    expect(page).toContain("Reopened for an amended report");
    expect(page).toContain("report of case 296/2026");
  });
});

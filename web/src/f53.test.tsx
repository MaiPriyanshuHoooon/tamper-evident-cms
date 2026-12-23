// The rest of F5.3: the report files on the review pages, naming an analyst for re-sealing, and removing an item
// from a draft or from a returned case that is sent again.
//
// THE INTERFACE UNDER TEST
//
//   ReviewView          a link to GET /api/cases/file for the report and the tool log of every reported item
//   several.tsx         ResealNaming, emptyNaming(), resealAssignedData(form), ResealNamingView({data, analysts,
//                       form, set}), TeamView({data}) which also lists data.reseal
//   reopen.ts           removeItem({items, docs, again}, mark) -> {items, docs, again}
//   intake.tsx          ItemsTable takes onRemove
import { renderToString } from "react-dom/server";
import { describe, expect, it } from "vitest";
import type { TeamLeadDashboard } from "./api";
import { ItemsTable, type Doc } from "./intake";
import { fromRecord, removeItem, stillToAttach } from "./reopen";
import type { CaseRecord } from "./record";
import { emptyReview, ReviewView } from "./review";
import { emptyNaming, resealAssignedData, ResealNamingView, TeamView } from "./several";
import { HASH, HASH2, submitted } from "./testRecord";

const html = (el: React.ReactElement) => renderToString(el).replaceAll("<!-- -->", "").replaceAll("&amp;", "&");
const noop = () => {};
const report = { sha256: HASH2, log: HASH, tool: "Cellebrite", tool_version: "7.6", by: "Anil Das" };
const item = (mark: string, status: string, type: "mobile" | "digital_files" = "mobile") => ({
  mark, type, description: `Phone ${mark}`, status, seal_no: `S-${mark}`, analyst: "Anil Das", mine: false,
  report: status === "reported" ? report : undefined,
});

describe("report files on the review pages (FR-WF-07)", () => {
  const data: CaseRecord = { ...submitted, status: "tech_review", items: [item("A", "reported"), item("B", "not_examined")] };
  const view = (d: CaseRecord, stage: "technical" | "final") =>
    html(<ReviewView data={d} stage={stage} form={emptyReview()} set={noop} shown={false} onShow={noop} />);

  it.each(["technical", "final"] as const)("links the report and the tool log of a reported item: %s", (stage) => {
    const page = view(data, stage);
    for (const kind of ["report", "log"]) {
      expect(page).toMatch(new RegExp(`<a[^>]*href="/api/cases/file\\?case=318%2F2026&mark=A&kind=${kind}"`));
    }
    expect(page).not.toContain("mark=B&kind=");
    expect(page).not.toContain("cannot be opened");
  });

  it("links no file of a held case", () => {
    expect(view({ ...data, on_hold: true }, "technical")).not.toContain("/api/cases/file");
  });
});

describe("naming an analyst for re-sealing (FR-WF-18)", () => {
  const data: CaseRecord = {
    ...submitted, status: "released",
    items: [item("A", "reported"), item("B", "not_examined"), item("C", "resealed"), item("D", "reported", "digital_files")],
  };
  const analysts = [{ user_id: "u-an2", name: "Bela Roy", items: 0 }];
  const filled = () => ({ ...emptyNaming(), analyst: "u-an2", marks: { A: true, B: true }, reasons: { A: " On leave ", B: "On leave" } });
  const view = (d: CaseRecord, form = emptyNaming()) =>
    html(<ResealNamingView data={d} analysts={analysts as never} form={form} set={noop} />);

  it("builds exactly the data the server takes", () => {
    expect(resealAssignedData(filled())).toEqual({
      items: ["A", "B"], analyst: "u-an2", reasons: [{ mark: "A", reason: "On leave" }, { mark: "B", reason: "On leave" }],
    });
  });

  it.each([
    ["no analyst", { analyst: "" }],
    ["no item", { marks: {} }],
    ["an item without a reason", { reasons: { A: "On leave", B: "  " } }],
  ])("gives nothing to sign with %s", (_, change) => {
    const form = { ...filled(), ...change };
    expect(resealAssignedData(form)).toBeNull();
    expect(view(data, form)).toMatch(/<button[^>]*disabled=""[^>]*>(?:(?!<\/button>).)*Sign/s);
  });

  it("offers only devices that are still to be re-sealed", () => {
    const page = view(data);
    expect(page).toContain("Phone A");
    expect(page).toContain("Phone B");
    expect(page).not.toContain("Phone C");
    expect(page).not.toContain("Phone D");
    expect(page).toContain("Bela Roy");
  });

  it("offers nothing on a held case or before release", () => {
    expect(view({ ...data, on_hold: true }, filled())).not.toContain("<select");
    expect(view({ ...data, status: "final_review" }, filled())).not.toContain("<select");
  });

  it("is reached from the Team page", () => {
    const dashboard = { analysts: [], assign: [], reassign: [], reseal: [{ case_ref: "318/2026", title: "Threat messages" }],
      awaiting_assignment: 0, in_examination: 0, awaiting_review: 0, returned: 0 } as TeamLeadDashboard;
    const page = html(<TeamView data={dashboard} />);
    expect(page).toContain('href="#/team/318%2F2026"');
    expect(page).toMatch(/re-seal/i);
  });
});

describe("removing an item before a draft or a returned case is signed (FR-WF-02, FR-CASE-03)", () => {
  const photo = (sha256: string) => ({ alg: "SHA-256", sha256 });
  const [a, b] = submitted.registration.data.items!;
  const letterSha = "11".repeat(32), photoA = "22".repeat(32), photoB = "33".repeat(32), uploadB = "44".repeat(32);
  const record: CaseRecord = {
    ...submitted, status: "rejected",
    registration: {
      ...submitted.registration,
      data: {
        ...submitted.registration.data,
        documents: [
          { kind: "request_letter", name: "letter.pdf", sha256: letterSha, alg: "SHA-256" },
          { kind: "other", mark: "B", name: "export.zip", sha256: uploadB, alg: "SHA-256" },
        ],
        items: [
          { ...a!, condition_seized: { ...a!.condition_seized, photographs: [photo(photoA)] } },
          { ...b!, condition_seized: { ...b!.condition_seized, photographs: [photo(photoB)] } },
        ],
      },
    },
  };

  it("drops the item, its attached files and the files still asked for because of it", () => {
    const start = fromRecord(record);
    const attached: Doc[] = [{ kind: "other", mark: "B", name: "export.zip", size: 1, sha256: uploadB }];
    const left = removeItem({ items: start.items, docs: attached, again: start.again }, "B");
    expect(left.items.map((i) => i.mark)).toEqual(["A"]);
    expect(left.docs).toEqual([]);
    expect(stillToAttach(left.again, left.docs, left.items, []).map((f) => f.sha256).sort()).toEqual([letterSha, photoA]);
  });

  it("keeps a file that another item or the case still needs", () => {
    const start = fromRecord({ ...record, registration: { ...record.registration, data: { ...record.registration.data,
      items: record.registration.data.items!.map((i) => ({ ...i, condition_seized: { ...i.condition_seized, photographs: [photo(HASH)] } })) } } });
    const left = removeItem({ items: start.items, docs: [], again: start.again }, "B");
    expect(stillToAttach(left.again, [], left.items, []).map((f) => f.sha256)).toContain(HASH);
  });

  const buttons = (page: string) => [...page.matchAll(/aria-label="Remove item ([^"]+)"/g)].map((m) => m[1]);

  it("has a Remove button on each item of the form, and none where the form is only shown", () => {
    const { items } = fromRecord(record);
    expect(buttons(html(<ItemsTable items={items} docs={[]} onEdit={noop} onRemove={noop} />))).toEqual(["A", "B"]);
    expect(buttons(html(<ItemsTable items={items} docs={[]} onEdit={noop} />))).toEqual([]);
  });
});

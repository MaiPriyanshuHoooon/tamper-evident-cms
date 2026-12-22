// What the pages take from the server as it is: its refusal codes, the file's
// fingerprint at upload, a correction in the history, and the signing of a new case.
import { renderToString } from "react-dom/server";
import { afterEach, describe, expect, it, vi } from "vitest";
import { errorFor, request, uploadFile, type Timeline } from "./api";
import { registration, Review } from "./intake";
import { EMPTY_DETAILS, newItem, type DetailsForm } from "./intakeData";
import { TimelineView } from "./timeline";

const html = (el: React.ReactElement) => renderToString(el).replaceAll("<!-- -->", "");
const hash = "cd".repeat(32);
afterEach(() => vi.unstubAllGlobals());

describe("a refusal", () => {
  it("is shown in the words for its code, and keeps its kind", () => {
    const held = errorFor(409, "server text", null, "held");
    expect([held.kind, held.code, held.message]).toEqual(["rejected", "held", "The case is on hold. No action can be taken on it."]);
    expect(errorFor(404, "", null, "not_prepared").message).toContain("no longer waiting");
    expect(errorFor(403, "", null, "not_allowed").kind).toBe("refused");
    expect(errorFor(429, "", null, "too_many").message).toContain("waiting");
    // A code the page does not know is treated as no code.
    expect(errorFor(429, "", "5", "toString").message).toBe("Too many tries. Try again after 5 seconds.");
  });

  it("takes the code from the header Cms-Error", async () => {
    vi.stubGlobal("fetch", async () => new Response("x", { status: 409, headers: { "Cms-Error": "check_failed" } }));
    await expect(request("GET", "/api/cases/timeline?case=1%2F2026")).rejects.toThrow("did not pass its check");
  });
});

describe("an upload", () => {
  it("sends the fingerprint made on this computer after the file", async () => {
    let sent: FormData | undefined;
    vi.stubGlobal("fetch", async (_: string, init: RequestInit) => {
      sent = init.body as FormData;
      return new Response(JSON.stringify({ sha256: hash, alg: "SHA-256" }), { headers: { "Content-Type": "application/json" } });
    });
    await uploadFile("a.pdf", new Blob(["x"]), hash);
    expect([...(sent?.keys() ?? [])]).toEqual(["file", "sha256"]);
    expect(sent?.get("sha256")).toBe(hash);
  });
});

describe("a correction in the history", () => {
  it("shows the old value, the new value and the reason", () => {
    const data: Timeline = {
      case_ref: "318/2026", title: "Threats", on_hold: false, case_blocks: { count: 2, missing: 0 },
      checks: { chain: "match", tables: "match", auditor_copy: "pending", receipts: "pending" },
      steps: [{
        case_seq: 2, time: "2026-12-22T05:00:00Z", step: "–", action: "Record corrected", officer: "A. Verma", role: "io", signature: "dsc", ledger_block: 9, receipt: false,
        correction: { corrects: 8, reason: "Typing error", changes: [{ field: "seal_no", mark: "A", old: "S-1", new: "S-2" }, { field: "court", old: "", new: "JMIC" }] },
      }],
      remaining: [], files: [],
    };
    const out = html(<TimelineView data={data} />);
    // Checks that have not run are not reported as failed ones.
    expect(out).toContain("Some checks have not run yet");
    expect(out).not.toContain("Do not rely on this page");
    expect(out).toContain("Corrects block #8. Reason: Typing error");
    expect(out).toContain("Item A, seal no: was <q>S-1</q>, now <q>S-2</q>");
    expect(out).toContain("court: was <q>empty</q>, now <q>JMIC</q>");
  });
});

describe("signing a new case", () => {
  const details: DetailsForm = { ...EMPTY_DETAILS, case_ref: "318/2026", offence: "Threats", priority_requested: "urgent", pending: "no" };
  const items = [{ ...newItem("mobile", "A"), make: "Acme", model: "X1", seal_no: "S-1" }];
  const docs = [{ kind: "request_letter" as const, name: "letter.pdf", size: 3, sha256: hash }];

  it("is one case.registered block with the three keys the server reads", () => {
    const a = registration(details, items, docs);
    expect([a.action, a.case_ref]).toEqual(["case.registered", "318/2026"]);
    expect(Object.keys(a.data as object)).toEqual(["case", "documents", "items"]);
  });

  it("lists what is signed", () => {
    const out = html(<Review details={details} items={items} docs={docs} officer="A. Verma" onEdit={() => {}} />);
    for (const words of ["318/2026", "Threats", "A. Verma", "letter.pdf", "Acme X1", "S-1", "Sign"]) expect(out).toContain(words);
  });
});

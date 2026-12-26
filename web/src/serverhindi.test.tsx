// Every refusal that the server words for a page, and every step it says is still ahead of a case, has its Hindi.
// The source of the two servers is read, so that a sentence added or changed there fails here. The action names of
// the ledger stay English (ADR-055) and are not asked for.
import { renderToString } from "react-dom/server";
import { afterEach, describe, expect, it } from "vitest";
import { asApiError, errorFor } from "./api";
import { setLang } from "./i18n";
import { serverSentence } from "./serverWords";
import { TimelineView } from "./timeline";
import { Loaded } from "./ui";

const go = Object.entries(import.meta.glob<string>("../../server/internal/{api,auditor,auth}/*.go", { query: "?raw", import: "default", eager: true }))
  .filter(([path]) => !path.endsWith("_test.go"));
const of = (dir: string) => go.filter(([path]) => path.includes(`/${dir}/`)).map(([, source]) => source).join("\n");
const api = of("api");

const STATUS: Record<string, number> = {
  BadRequest: 400, Unauthorized: 401, Forbidden: 403, NotFound: 404, Conflict: 409, RequestEntityTooLarge: 413,
  UnsupportedMediaType: 415, UnprocessableEntity: 422, TooManyRequests: 429, ServiceUnavailable: 503, InsufficientStorage: 507,
};

const TEXT = String.raw`"(?:[^"\\]|\\.)*"`;
/** A Go expression of texts and names, joined: a name, such as an item's mark, is stood in for by "A". */
const joined = (expression: string) => [...expression.matchAll(new RegExp(`${TEXT}|[\\w.]+`, "g"))].map(([p]) => (p.startsWith('"') ? JSON.parse(p) as string : "A")).join("");

const refusals = [...`${api}\n${of("auditor")}`.matchAll(new RegExp(String.raw`(?:refusal|pageError)\{\s*http\.Status(\w+),\s*"(\w+)",\s*((?:(?:${TEXT}|[\w.]+)\s*\+?\s*)+)\}`, "g"))]
  .filter(([, , , words]) => words!.includes('"'))
  .map(([, status, code, words]) => ({ status: status!, code: code!, words: joined(words!) }));

/** What is sent with no code: the steps without a sign-in. */
const plain = [
  ...[...api.matchAll(new RegExp(String.raw`http\.Error\([\w.]+, (${TEXT}), http\.Status(\w+)\)`, "g"))].map(([, words, status]) => ({ status: status!, words: joined(words!) })),
  ...[...api.matchAll(new RegExp(String.raw`refused\("\w+", (${TEXT}), http\.Status(\w+)\)`, "g"))].map(([, words, status]) => ({ status: status!, words: joined(words!) })),
  { status: "UnprocessableEntity", words: joined(/const badCertificate = (".*")/.exec(api)![1]!) },
  // The limits of a new password are numbers of the source.
  { status: "UnprocessableEntity", words: joined(/ErrPasswordLength = fmt\.Errorf\((".*?")/.exec(of("auth"))![1]!).replace("%d", "12").replace("%d", "1024") },
];

afterEach(() => setLang("en"));

describe("the server's words in Hindi", () => {
  it("has a Hindi text for every refusal of the two servers", () => {
    expect(refusals.length).toBeGreaterThan(50);
    expect(plain.length).toBeGreaterThan(8);
    setLang("hi");
    const english = [...refusals, ...plain.map((p) => ({ ...p, code: "" }))].filter(({ status, code, words }) => {
      expect(STATUS[status], status).toBeDefined();
      const shown = errorFor(STATUS[status]!, words, null, code).message;
      return shown.includes(words) || !/[\u0900-\u097F]/.test(shown);
    });
    expect(english.map((r) => r.words)).toEqual([]);
  });

  it("has a Hindi text for every step still ahead of a case", () => {
    const list = /var stepsAhead = [\s\S]*?\n\}\{([\s\S]*?)\n\}/.exec(api)![1]!;
    const steps = [...list.matchAll(/\{\d+, "([^"]+)"\}/g)].map((found) => found[1]!);
    expect(steps.length).toBeGreaterThan(9);
    setLang("hi");
    expect(steps.filter((s) => serverSentence(s) === s)).toEqual([]);
  });
});

// A refusal that fills the page is worded when the page is drawn: a change of language reaches it (picture 32 of the
// walk showed it in English under Hindi headings).
describe("a refusal that is on the screen", () => {
  const shown = (error: ReturnType<typeof errorFor>) =>
    renderToString(<Loaded load={{ state: "error", error }} retry={() => {}}>{() => null}</Loaded>);

  it("follows the chosen language", () => {
    const words = "This case did not pass its check, so nothing is shown or released. The refusal has been recorded. Tell the Lab Manager.";
    const refused = errorFor(409, words, null, "check_failed");
    const lost = asApiError(new TypeError("no network"));
    expect(shown(refused)).toContain(words);
    setLang("hi");
    for (const error of [refused, lost]) expect(shown(error)).toMatch(/<p>[^<]*[\u0900-\u097F]/);
    expect(shown(refused)).not.toContain("did not pass");
    expect(lost.message).toMatch(/[\u0900-\u097F]/);
    setLang("en");
    expect(refused.message).toBe(words);
  });
});

describe("the steps still ahead in the custody history", () => {
  it("are shown in the chosen language", () => {
    setLang("hi");
    const html = renderToString(<TimelineView data={{
      case_ref: "318/2026", title: "t", on_hold: false, checks: { chain: "match", tables: "match", auditor_copy: "match", receipts: "match" }, case_blocks: { count: 0, missing: 0 },
      steps: [], files: [], remaining: [{ step: 3, action: "Acceptance by the Lab Manager", state: "awaiting" }],
    }} />);
    expect(html).not.toContain("Acceptance by the Lab Manager");
  });
});

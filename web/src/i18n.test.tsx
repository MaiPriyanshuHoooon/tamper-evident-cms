// The screens in Hindi (F5.19). The source of every page is read, so that a text that is added without its Hindi,
// or written past t(), fails here.
import { renderToString } from "react-dom/server";
import { parseAst } from "vite";
import { afterEach, describe, expect, it } from "vitest";
import { en, m, setLang, t, tx, words } from "./i18n";
import { HI } from "./hi";
import roles from "../../server/internal/api/roles.go?raw";
import { ReportDocument, type Report } from "./auditor/report";
import { TopBar } from "./ui";

afterEach(() => setLang("en"));

const sources = import.meta.glob<string>("./**/*.{ts,tsx}", { query: "?raw", import: "default", eager: true });
const files = Object.keys(sources).map((path) => path.slice(2)).filter((f) => !/\.(test|d)\.|^hi\.ts|testRecord/.test(f));

type Node = { type: string; start: number; [key: string]: unknown };
const isNode = (v: unknown): v is Node => typeof v === "object" && v !== null && typeof (v as Node).type === "string";

/** Attributes and properties whose value a person reads. */
const READ = new Set(["title", "aria-label", "placeholder", "label", "legend", "note", "trail", "head", "empty", "alt", "text", "message", "words", "change", "about"]);

/** Words that are the same in both languages, and English that must stay English. */
const SAME = new Set([
  // Names of standards, of the system's parts and of languages.
  "SHA-256", "IST", "DSC", "IMEI", "UIN", "UID", "ICCID", "MAC", "PIN", "OTP", "QR", "English", "हिन्दी", "Language / भाषा",
]);

interface Found { key: string; where: string }

function scan(file: string) {
  const code = sources[`./${file}`]!;
  const keys: Found[] = [];
  const bare: string[] = [];
  const where = (n: Node) => `${file}:${code.slice(0, n.start).split("\n").length}`;
  const literals = (n: unknown, into: Found[]) => {
    if (!isNode(n)) return;
    if (n.type === "Literal" && typeof n.value === "string") into.push({ key: n.value, where: where(n) });
    else if (n.type === "ConditionalExpression") [n.consequent, n.alternate].forEach((v) => literals(v, into));
    else if (n.type === "LogicalExpression") [n.left, n.right].forEach((v) => literals(v, into));
  };
  const walk = (n: unknown) => {
    if (Array.isArray(n)) return n.forEach(walk);
    if (!isNode(n)) return;
    if (n.type === "CallExpression") {
      const callee = n.callee as Node;
      if (["t", "tx", "m", "en"].includes(callee.name as string)) literals((n.arguments as unknown[])[0], keys);
    }
    // What stays English is marked so on the page, and is read so by a screen reader.
    if (n.type === "JSXElement" && code.slice(n.start, (n.openingElement as { end: number }).end).includes(' lang="en"')) return;
    if (n.type === "JSXText" && /[A-Za-z]{2}/.test((n.value as string).replace(/SHA-256|\bIST\b/g, ""))) bare.push(`${where(n)} ${(n.value as string).trim()}`);
    const name = n.type === "JSXAttribute" ? (n.name as Node).name : n.type === "Property" && isNode(n.key) ? (n.key.name ?? n.key.value) : undefined;
    if (READ.has(name as string)) {
      const found: Found[] = [];
      const value = n.value as Node | null;
      literals(value?.type === "JSXExpressionContainer" ? value.expression : value, found);
      for (const f of found) if (/[A-Za-z]{2}/.test(f.key) && !SAME.has(f.key)) bare.push(`${f.where} ${String(name)}="${f.key}"`);
    }
    Object.values(n).forEach(walk);
  };
  walk(parseAst(code, { lang: file.endsWith("x") ? "tsx" : "ts" }));
  return { keys, bare };
}

const scanned = files.map(scan);
const used = scanned.flatMap((s) => s.keys);
const blanks = (text: string) => (text.match(/\{\w+\}/g) ?? []).sort().join(" ");

describe("screens in Hindi (F5.19)", () => {
  it("has a Hindi text for every text of the pages", () => {
    expect(used.length).toBeGreaterThan(500);
    expect(used.filter((u) => !HI[u.key]?.trim()).map((u) => `${u.where} ${u.key}`)).toEqual([]);
  });

  it("has the same blanks in Hindi as in English", () => {
    expect(Object.entries(HI).filter(([k, v]) => blanks(k) !== blanks(v))).toEqual([]);
  });

  it("holds no Hindi for a text that no page shows", () => {
    const keys = new Set(used.map((u) => u.key));
    expect(Object.keys(HI).filter((k) => !keys.has(k))).toEqual([]);
  });

  it("writes no text of a page past t()", () => {
    expect(scanned.flatMap((s) => s.bare)).toEqual([]);
  });

  it("never says that the system cannot be tampered with", () => {
    expect(Object.values(HI).filter((v) => /टैम्पर[- ]?प्रूफ|छेड़छाड़[- ]?(रहित|मुक्त|असंभव)|अभेद्य/.test(v))).toEqual([]);
  });

  it("is in English until Hindi is chosen, and shows a text without Hindi in English", () => {
    expect(t("Sign out")).toBe("Sign out");
    setLang("hi");
    expect(t("Sign out")).toBe(HI["Sign out"]);
    expect(t("A text nobody translated, {n}", { n: 3 })).toBe("A text nobody translated, 3");
    expect(en("Sign out")).toBe("Sign out");
    expect(m("Sign out")).toBe("Sign out");
  });

  it("fills the blanks, also with parts of the page, and keeps the values of a choice", () => {
    expect(t("{n} items", { n: 2 })).toBe("2 items");
    expect(renderToString(<p>{tx("Case {ref} is open", { ref: <b>318/2026</b> })}</p>).replaceAll("<!-- -->", "")).toBe("<p>Case <b>318/2026</b> is open</p>");
    setLang("hi");
    expect(words([["yes", "Yes"]])).toEqual([["yes", HI["Yes"]]]);
  });

  it("has a switch in the top bar, signed in or not", () => {
    const html = renderToString(<TopBar />);
    expect(html).toContain("English");
    expect(html).toContain("हिन्दी");
    setLang("hi");
    expect(renderToString(<TopBar />)).toContain(HI["Digital evidence and chain of custody"]);
  });

  it("has a Hindi text for every word the server gives about a role", () => {
    const sentences = [...roles.matchAll(/"([A-Z][^"]* [^"]*)"/g)].map((found) => found[1]!).filter((s) => !/^[A-Z]+ /.test(s));
    expect(sentences.length).toBeGreaterThan(60);
    expect(sentences.filter((s) => !HI[s])).toEqual([]);
  });

  it("leaves the printed report of the Auditor in English", () => {
    const at = "2026-12-01T06:00:00Z";
    const report: Report = {
      from: "2026-12-01", to: "2026-12-15", made: at, by: { user_id: "u-au", name: "A. Auditor" }, version: "abc123",
      checks: [{ kind: "full", run: 1, matched: 1, mismatched: 0, first: at, last: at, gap_over_seconds: 10800, gap_count: 0, gaps: [] }],
      case_checks: 0, alerts: [{ kind: "mismatch", count: 1 }], hold_count: 1,
      holds: [{ alert: 4, case_ref: "", since: at, released: null, signers: [] }], incidents: [],
      clock: [{ month: "2026-12", ended: false, records: [{ source: "NPL", difference_ms: 2000, by: "u-au" }] }], windows: [],
      files: { runs_finished: 0, runs_cut: 0, store_unread: 0, results: [], until: at, named: 0, read: 0, erased: 0, unknown: false },
      checkpoints: { count: 0, last: null },
    };
    const english = renderToString(<ReportDocument report={report} />);
    setLang("hi");
    expect(renderToString(<ReportDocument report={report} />)).toBe(english);
  });
});

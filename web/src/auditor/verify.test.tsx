// F6.19: the Auditor's page "Verify a case". The answer is that of GET /api/verify
// (server/internal/auditor/verify.go).
import { renderToString } from "react-dom/server";
import { describe, expect, it } from "vitest";
import { entries } from "../nav";
import { AUDITOR_SCREENS } from "./screens";
import { VerifyView, type Verification } from "./verify";

const html = (el: React.ReactElement) => renderToString(el).replaceAll("<!-- -->", "");
const at = "2026-12-15T09:00:00Z";
const part = (key: string, result: string, notes: string[] = []) => ({ key, result, time: at, notes, done: 0, total: 0 });
const check: Verification = {
  case: "318/2026", by: "u-au", asked: at, finished: at, failed: false, differences: [],
  parts: [part("records", "match"), part("signatures", "match"), part("checkpoint", "match"), part("tables", "match"), part("files", "match")],
};

describe("Verify a case (F6.19)", () => {
  it("is in the Auditor's menu and nowhere else", () => {
    expect(entries("auditor").map((m) => m.label)).toContain("Verify a case");
    expect(entries("lab_manager").map((m) => m.page)).not.toContain("verify");
    expect(AUDITOR_SCREENS).toHaveProperty("verify");
  });

  it("asks for a case and says when none has been checked", () => {
    const out = html(<VerifyView check={null} />);
    for (const words of ["Verify a case", "Case reference", "Check this case", "No case has been checked"]) expect(out).toContain(words);
  });

  it("shows each part with its result and time", () => {
    const out = html(<VerifyView check={check} />);
    for (const words of ["318/2026", "Blocks of the case", "Signatures and receipts", "last checkpoint", "Case tables",
      "Files of the case", "15 Dec 2026 14:30:00", "Match", "No difference"]) {
      expect(out).toContain(words);
    }
    expect(out).not.toContain("Mismatch");
  });

  it("names what differs and what was not checked", () => {
    const out = html(<VerifyView check={{
      ...check,
      parts: [check.parts[0]!, check.parts[1]!, check.parts[2]!,
        part("tables", "not_checked", ["Not checked: the main server could not be read."]), part("files", "mismatch")],
      differences: [{ table: "files", case: "318/2026", key: "ba7816bf", field: "", what: "changed", right: "", found: "" }],
    }} />);
    for (const words of ["Mismatch", "Not checked: the main server could not be read.", "Evidence file", "ba7816bf", "changed", "#/alerts"]) {
      expect(out).toContain(words);
    }
    expect(out).not.toContain("No difference");
  });

  it("never says that all matched when a part was not checked", () => {
    const out = html(<VerifyView check={{ ...check, parts: [...check.parts.slice(0, 4), part("files", "not_checked")] }} />);
    expect(out).toContain("not every part was checked");
  });

  it("shows the progress and takes no second case while one runs", () => {
    const out = html(<VerifyView check={{
      ...check, finished: null,
      parts: [...check.parts.slice(0, 4), { ...part("files", "running"), time: null, done: 3, total: 12 }],
    }} />);
    expect(out).toContain("3 of 12 files read");
    expect(out).toMatch(/<button[^>]*disabled/);
    expect(out).toContain("may leave this page");
  });

  it("says when a check could not be finished", () => {
    expect(html(<VerifyView check={{ ...check, failed: true }} />)).toContain("could not be finished");
  });
});

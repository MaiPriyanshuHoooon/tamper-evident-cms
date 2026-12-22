// What is signed is shown in plain words: field names, roles and officers (F5.3).
import { renderToString } from "react-dom/server";
import { describe, expect, it } from "vitest";
import { signedRows } from "./labels";
import { CosignView } from "./waiting";

const html = (el: React.ReactElement) => renderToString(el).replaceAll("<!-- -->", "");
const names = { "u-io2": "Inspector Iyer", "u-lm": "Manager Meera" };

describe("the values of what is signed", () => {
  it("have plain labels, with the officer's name beside the user ID", () => {
    expect(signedRows({ new_io: "u-io2", reason: "Transfer" }, names)).toEqual([["New Investigating Officer", "Inspector Iyer (u-io2)"], ["Reason", "Transfer"]]);
    expect(signedRows({ lab_manager: "u-lm", block: 7, changes: [{ field: "serial_no", value: "SN-2", mark: "A" }] }, names)).toEqual([
      ["Corrects ledger block", "7"], ["Changes › 1 › What is corrected", "Serial number"], ["Changes › 1 › Item", "A"], ["Changes › 1 › New value", "SN-2"], ["Lab Manager", "Manager Meera (u-lm)"],
    ]);
  });

  it("keep a field that is not known under its raw name", () => {
    expect(signedRows({ surprise_field: "x", empty: [] }, names)).toEqual([["empty", "(empty list)"], ["surprise_field", "x"]]);
  });

  it("show the role in words and the first officer by name", () => {
    const content = btoa(JSON.stringify({ actor: "u-lm", role: "lab_manager", id: "1", time: "2026-12-22T05:00:00Z", data: { new_io: "u-io2" } }));
    const out = html(<CosignView item={{ id: "a", action: "case.io_changed", case_ref: "1/2026", content, started_by: "Manager Meera", expires_at: "2026-12-22T06:00:00Z",
      signers: [{ user_id: "u-lm", name: "Manager Meera", role: "lab_manager", signed: true }, { user_id: "u-io2", name: "Inspector Iyer", role: "io", signed: false }] }} />);
    expect(out).toContain("Lab Manager");
    expect(out).toContain("Manager Meera (u-lm)");
    expect(out).toContain("Inspector Iyer (u-io2)");
    expect(out).not.toContain("lab_manager");
    expect(out).not.toContain("new_io");
  });
});

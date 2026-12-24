// M2 review R2 (D-9): the installation page shows who proposed each record.
import { createElement } from "react";
import { renderToString } from "react-dom/server";
import { describe, expect, it } from "vitest";
import { InstallationView } from "./installation";

const sa = { user_id: "u-sa", name: "Meera Nair", role: "super_admin" as const, cert_sha256: "aa" };
const au = { user_id: "u-au", name: "Kavita Iyer", role: "auditor" as const, cert_sha256: "cc" };
const view = (proposals: object[], users: object[] = []) =>
  renderToString(createElement(InstallationView, { state: { open: true, users, proposals } as never }))
    .replaceAll("<!-- -->", "").replace(/<[^>]*>/g, " ").replace(/\s+/g, " ");

describe("the records of installation", () => {
  it("say who proposed each, by name where the proposer has a record", () => {
    const out = view([{ ...sa, id: "p1", proposer: "u-sa" }, { ...au, id: "p2", proposer: "u-sa" }]);
    expect(out).toContain("Proposed by");
    expect(out).toContain("Meera Nair (u-sa)");
  });

  it("say it again where the record is confirmed, also for a proposer unknown to the list", () => {
    const lm = { user_id: "u-lm", name: "Arjun Rao", role: "lab_manager" as const, cert_sha256: "bb" };
    const out = view([{ ...sa, id: "p1", proposer: "u-sa" }, { ...lm, id: "p2", proposer: "u-lm" }, { ...au, id: "p3", proposer: "u-stranger" }]);
    expect(out).toContain("You confirm Kavita Iyer (u-au), proposed by u-stranger.");
  });
});

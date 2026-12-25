// The screens that start an action of several signers (F5.3, FR-WF-09): change
// of IO, change of analyst, an identity correction and a change of a user.
import { renderToString } from "react-dom/server";
import { describe, expect, it } from "vitest";
import { analystChangeData, AnalystChangeView, emptyChange, ioChangeData } from "./several";
import { correctionData, correctionErrors, emptyCorrection, fieldsOf } from "./correct";
import type { CaseRecord } from "./record";
import { submitted } from "./testRecord";
import { certChain, emptyUserForm, userErrors, userRecord } from "./userChange";
import { shouldRefresh } from "./waiting";

const html = (el: React.ReactElement) => renderToString(el).replaceAll("<!-- -->", "");
const noop = () => {};
const item = (mark: string, status: string, analyst: string) => ({ mark, type: "mobile" as const, description: `Phone ${mark}`, status, seal_no: "S", analyst, analyst_id: "u-an", mine: false });
const data: CaseRecord = {
  ...submitted, status: "in_examination", registration: { ...submitted.registration, mine: true },
  officers: [{ user_id: "u-lm", name: "Manager Meera" }],
  items: [item("A", "received", "Anil Das"), item("B", "reported", "Anil Das")],
};
const analysts = [{ user_id: "u-an", name: "Anil Das", open_items: 2 }, { user_id: "u-an2", name: "Bina Roy", open_items: 0 }];

describe("change of Investigating Officer", () => {
  it("needs the new officer and a reason", () => {
    expect(ioChangeData("", "x")).toBeNull();
    expect(ioChangeData("u-io2", " ")).toBeNull();
    expect(ioChangeData("u-io2", " Transfer ")).toEqual({ new_io: "u-io2", reason: "Transfer" });
  });
});

describe("change of analyst", () => {
  it("sends one item, the new analyst and the reason for an absence only when given", () => {
    expect(analystChangeData("A", emptyChange())).toBeNull();
    expect(analystChangeData("A", { analyst: "u-an2", absent: false, why: "" })).toEqual({ items: ["A"], analyst: "u-an2" });
    expect(analystChangeData("A", { analyst: "u-an2", absent: true, why: " " })).toBeNull();
    expect(analystChangeData("A", { analyst: "u-an2", absent: true, why: "On leave" })).toEqual({ items: ["A"], analyst: "u-an2", absent_reason: "On leave" });
  });

  it("is offered before the report, without the present analyst in the list", () => {
    const page = html(<AnalystChangeView data={data} analysts={analysts} forms={{}} set={noop} />);
    expect(page.match(/<select/g)).toHaveLength(1);
    expect(page).toContain("Bina Roy");
    expect(page).not.toContain('value="u-an"');
  });

  it("says in a reopened case that the device need not come back (F10.6)", () => {
    expect(html(<AnalystChangeView data={data} analysts={analysts} forms={{}} set={noop} />)).not.toContain("need not come back");
    const reopened: CaseRecord = { ...data, reopened: { items: ["A"], reason: "More asked for" } };
    expect(html(<AnalystChangeView data={reopened} analysts={analysts} forms={{}} set={noop} />)).toContain("The device need not come back");
  });
});

describe("a correction of what a case or device is", () => {
  it("names a Lab Manager, only for such a field", () => {
    const fields = fieldsOf(data, "registration").map((f) => f.key);
    expect(fields).toContain("A.model");
    expect(fields).toContain("pending_before_2024_07_01");
    const form = { ...emptyCorrection(), field: "A.model", value: "X2", reason: "Misread" };
    expect(Object.keys(correctionErrors(data, "registration", form))).toEqual(["manager"]);
    expect(correctionData(data, "registration", { ...form, manager: "u-lm" })).toEqual({ block: 7, reason: "Misread", lab_manager: "u-lm", changes: [{ mark: "A", field: "model", value: "X2" }] });
    const plain = { ...emptyCorrection(), field: "offence", value: "Abuse", reason: "r", manager: "u-lm" };
    expect(correctionData(data, "registration", plain)).not.toHaveProperty("lab_manager");
  });

  it("sends the answer about 1 July 2024 as yes or no", () => {
    const form = { field: "pending_before_2024_07_01", value: "Yes", reason: "r", manager: "u-lm" };
    expect(correctionData(data, "registration", form).changes[0]?.value).toBe(true);
    expect(correctionErrors(data, "registration", { ...form, value: "No" }).value).toContain("same");
  });
});

describe("a change of a user", () => {
  it("needs an ID, a name, a role, and a certificate for a new user", () => {
    expect(Object.keys(userErrors(emptyUserForm(), []))).toEqual(["user_id", "name", "role", "chain"]);
    const existing = [{ user_id: "u-an", name: "Anil Das", role: "analyst" as const, certificate: "registered" as const, active: true }];
    const form = { user_id: "u-an", name: "Anil Das", role: "team_lead" as const, active: true, chain: [] };
    expect(userErrors(form, existing)).toEqual({});
    expect(userRecord(form)).toEqual({ user_id: "u-an", name: "Anil Das", role: "team_lead", active: true });
    expect(userRecord({ ...form, chain: ["QUJD"] })).toMatchObject({ chain: ["QUJD"] });
  });

  it("reads a certificate file in either form", () => {
    const pem = "-----BEGIN CERTIFICATE-----\nQUJD\nREVG\n-----END CERTIFICATE-----\n";
    expect(certChain(new TextEncoder().encode(pem + pem))).toEqual(["QUJDREVG", "QUJDREVG"]);
    expect(certChain(new Uint8Array([0x30, 0x82, 0x01]))).toEqual([btoa("\x30\x82\x01")]);
    expect(certChain(new TextEncoder().encode("not a certificate"))).toEqual([]);
  });
});

describe("the waiting list", () => {
  it("is refreshed only while the page is in view and in use, so that an unattended sign-in still ends", () => {
    expect(shouldRefresh(true, 1000)).toBe(true);
    expect(shouldRefresh(false, 1000)).toBe(false);
    expect(shouldRefresh(true, 6 * 60 * 1000)).toBe(false);
  });
});

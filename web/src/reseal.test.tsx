// Re-sealing of each item (step 11) and keeping an item with a reason (F5.3).
import { renderToString } from "react-dom/server";
import { describe, expect, it } from "vitest";
import { CaseItemsView, emptyItems, keptData } from "./caseItems";
import { emptyWork, resealData, resealErrors, WorkView, type ResealForm } from "./examine";
import { NO_CONDITION } from "./intakeData";
import type { CaseRecord } from "./record";
import { HASH, HASH2, submitted } from "./testRecord";

const html = (el: React.ReactElement) => renderToString(el).replaceAll("<!-- -->", "");
const noop = () => {};
const item = (mark: string, status: string, type: CaseRecord["items"][number]["type"] = "mobile") => ({ mark, type, description: `Item ${mark}`, status, seal_no: `S-${mark}`, analyst: "Anil Das", mine: true });
const released: CaseRecord = { ...submitted, status: "released", items: [item("A", "reported"), item("B", "reported", "digital_files"), item("C", "resealed")] };
const full: ResealForm = {
  seal: " L-9 ", impression: { name: "seal.jpg", size: 3, sha256: HASH2 },
  condition: { ...NO_CONDITION, power: "off", isolation: "shielded_bag", photographs: [{ name: "a.jpg", size: 3, sha256: HASH }] },
};

describe("re-sealing", () => {
  it("needs the new seal number, its impression and the condition with a photograph", () => {
    expect(Object.keys(resealErrors("A", "S-A", undefined)).sort()).toEqual(["A.impression", "A.isolation", "A.photographs", "A.power", "A.seal"]);
    expect(resealErrors("A", "S-A", full)).toEqual({});
    expect(resealErrors("A", "S-A", { ...full, seal: "s-a" })["A.seal"]).toContain("new number");
    expect(resealErrors("A", "S-A", { ...full, seal: "L 9" })["A.seal"]).toContain("no spaces");
    expect(resealData("A", full)).toEqual({
      items: ["A"],
      reseals: [{ mark: "A", new_seal_no: "L-9", seal_impression: { alg: "SHA-256", sha256: HASH2 }, condition_resealed: { power: "off", isolation: "shielded_bag", photographs: [{ alg: "SHA-256", sha256: HASH }] } }],
    });
  });

  it("is offered for each device after release, and never for an uploaded file", () => {
    const page = html(<WorkView data={released} form={emptyWork()} set={noop} shown={{}} onShow={noop} />);
    expect(page.match(/New seal number/g)).toHaveLength(1);
    expect(page).toContain("An uploaded file has no seal to renew.");
    expect(html(<WorkView data={{ ...released, status: "final_review" }} form={emptyWork()} set={noop} shown={{}} onShow={noop} />)).not.toContain("New seal number");
  });
});

describe("keeping an item", () => {
  it("needs a reason and is offered after release for each item still with the laboratory", () => {
    expect(keptData("A", " ")).toBeNull();
    expect(keptData("A", "Court order")).toEqual({ items: ["A"], reasons: [{ mark: "A", reason: "Court order" }] });
    const page = html(<CaseItemsView data={released} form={emptyItems()} set={noop} />);
    expect(page.match(/Reason for keeping item/g)).toHaveLength(3);
    expect(html(<CaseItemsView data={{ ...released, status: "final_review" }} form={emptyItems()} set={noop} />)).not.toContain("Reason for keeping");
  });
});

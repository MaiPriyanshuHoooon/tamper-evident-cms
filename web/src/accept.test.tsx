// The Lab Manager's acceptance check and rejection (step 3, F5.3).
import { renderToString } from "react-dom/server";
import { describe, expect, it } from "vitest";
import { acceptData, acceptErrors, AcceptView, emptyAccept, rejectData, type AcceptForm } from "./accept";
import { detailsForm, itemForm } from "./record";
import { HASH, HASH2, submitted } from "./testRecord";

const html = (el: React.ReactElement) => renderToString(el).replaceAll("<!-- -->", "");
const noop = () => {};
const view = (form: AcceptForm, shown = false) => html(<AcceptView data={submitted} form={form} set={noop} shown={shown} onShow={noop} />);

const arrived = { power: "off", isolation: "shielded_bag", battery: "35", damage: "", sim_present: "yes", card_present: "", photographs: [{ name: "a.jpg", size: 9, sha256: HASH2 }] } as const;
const full: AcceptForm = {
  seals: "yes", documents: "yes", described: "no", notes: "Screen cracked", handedBy: "SI Rao", handedRank: "SI", handedId: "",
  receivedBy: "HC Singh", receivedRank: "", receivedId: "P-9", priority: "critical", reason: "",
  items: { A: { ...arrived, photographs: [...arrived.photographs] }, B: { ...arrived, photographs: [...arrived.photographs], power: "not_applicable" } },
};

describe("acceptance", () => {
  it("asks for every field the server requires, each by its name", () => {
    const errors = acceptErrors(submitted, emptyAccept("Meera"));
    for (const key of ["seals", "documents", "described", "handedBy", "priority", "A.power", "A.isolation", "A.photographs", "B.photographs"]) {
      expect(Object.keys(errors)).toContain(key);
    }
    expect(Object.keys(errors)).not.toContain("receivedBy"); // filled in with the officer's name
    expect(acceptErrors(submitted, full)).toEqual({});
    expect(Object.keys(acceptErrors(submitted, { ...full, items: { ...full.items, A: { ...full.items.A!, battery: "140" } } }))).toEqual(["A.battery"]);
  });

  it("uses the names the server reads, and leaves empty values out", () => {
    expect(acceptData(submitted, full)).toEqual({
      checks: { seals_intact: true, documents_present: true, condition_as_described: false, notes: "Screen cracked" },
      handed_over_by: { name: "SI Rao", rank: "SI" },
      received_by: { name: "HC Singh", id: "P-9" },
      priority: "critical",
      items: [
        { mark: "A", condition_arrived: { power: "off", isolation: "shielded_bag", battery: 35, sim_present: true, photographs: [{ alg: "SHA-256", sha256: HASH2 }] } },
        { mark: "B", condition_arrived: { power: "not_applicable", isolation: "shielded_bag", battery: 35, sim_present: true, photographs: [{ alg: "SHA-256", sha256: HASH2 }] } },
      ],
    });
  });

  it("chooses nothing for the officer and shows the requested priority beside the choice", () => {
    const page = view(emptyAccept("Meera"));
    expect(page).not.toContain("checked=");
    expect(page).toContain("Requested by the Investigating Officer");
    expect(page).toContain("Urgent");
    expect(page).toContain("Threat to a witness");
    expect(page).toContain("letter.pdf");
    expect(page).toContain("S-1");
    expect(page).not.toContain("field-error");
    // Missing Part A of an uploaded file is said at acceptance (FR-CRT-03).
    expect(page).toContain("Part A certificate from the source: not attached");
  });

  it("puts each message at its field once the officer asks to sign", () => {
    const page = view(emptyAccept("Meera"), true);
    expect(page).toMatch(/Handed over by[^<]*<input[^>]*aria-invalid="true"[^>]*\/><span class="field-error">/);
    expect(page.match(/class="field-error"/g)!.length).toBeGreaterThanOrEqual(8);
  });

  it("shows the server's texts as text", () => {
    const hostile = { ...submitted, priority_reason: "<img src=x onerror=alert(1)>" };
    expect(html(<AcceptView data={hostile} form={emptyAccept("")} set={noop} shown={false} onShow={noop} />)).not.toContain("<img src=x");
  });

  it("rejects only with a reason", () => {
    expect(rejectData("  ")).toBeNull();
    expect(rejectData(" Seal photograph missing ")).toEqual({ reason: "Seal photograph missing" });
  });
});

describe("a signed registration read back into the forms", () => {
  it("gives the values the officer typed", () => {
    const data = submitted.registration.data;
    expect(detailsForm("318/2026", data.case)).toMatchObject({ case_ref: "318/2026", sections: "BNS 351; IT Act 66", pending: "no", fir_no: "31", gd_no: "", due_date: "" });
    const [a, b] = data.items!.map(itemForm);
    expect(a).toMatchObject({ mark: "A", seized_at: "2026-12-07T16:05", battery: "40", colour: "", lock_held: true });
    // A time written with another offset is shown as the time in India.
    expect(b!.seized_at).toBe("2026-12-07T16:30");
    expect(a!.photographs).toEqual([{ name: "Photograph already recorded", size: 0, sha256: HASH }]);
  });
});

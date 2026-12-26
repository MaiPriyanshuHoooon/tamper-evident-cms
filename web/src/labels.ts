import { m } from "./i18n";
// Plain words for the values of a signed content. The signing program has its own
// list (server/internal/signer): it must not depend on this page. A field that is
// not listed is shown under its own name, never left out.

const FIELDS: Record<string, string> = {
  new_io: "New Investigating Officer", reason: "Reason", lab_manager: "Lab Manager", analyst: "New analyst",
  absent_reason: "Reason the present analyst does not sign", items: "Items", mark: "Item", block: "Corrects ledger block",
  changes: "Changes", field: "What is corrected", value: "New value",
  keep_until: "Keep the files until", ground: "Ground", method: "Method ordered for the media", media_by: "Who handles the media",
  team_lead: "Team Lead who signs next", order_no: "Number of the court order", order: "Court order file",
};

/** The names of record fields, as a correction names them. */
/** The legal details of the case form that can be corrected (D-76). */
export const LEGAL_NAMES: Record<string, string> = {
  fir_no: m("FIR number"), fir_date: m("FIR date"), gd_no: m("General Diary number"), gd_date: m("General Diary date"),
  order_no: m("Court order number"), order_date: m("Court order date"), sections: m("Sections of law"),
  court: m("Forwarding court"), police_station: m("Police station"),
};

/** Said of a correction that sent its case back (D-77). */
export const SENT_BACK = m("This correction sent the case back to the Team Lead. A new technical review is needed before release.");

export const RECORD_FIELDS: Record<string, string> = {
  offence: m("Nature of offence"), exam_required: m("Examination required"), priority_reason: m("Reason for the priority"),
  due_reason: m("Reason for the legal due date"), pending_before_2024_07_01: m("Pending before 1 July 2024"), notes: m("Acceptance notes"),
  colour: m("Colour"), seized_place: m("Place of seizure"), damage: m("Damage seen"), make: m("Make"), model: m("Model"), serial_no: m("Serial number"),
  imei: "IMEI", uin: "UIN", uid: "UID", mac: m("MAC address"), cloud_id: m("Account ID"),
  ...LEGAL_NAMES,
};

const OFFICERS: ReadonlySet<string> = new Set(["new_io", "lab_manager", "analyst", "team_lead"]);

/** Every value with the labels that lead to it. `names` gives an officer's name by user ID. */
export function signedRows(value: unknown, names: Record<string, string>, path: string[] = [], key = ""): [string, string][] {
  const label = path.join(" › ");
  if (value !== null && typeof value === "object") {
    const entries: [string, unknown][] = Array.isArray(value)
      ? value.map((v, i) => [String(i + 1), v])
      : Object.entries(value).sort(([a], [b]) => (a < b ? -1 : 1));
    if (entries.length) {
      return entries.flatMap(([k, v]) => signedRows(v, names, [...path, Array.isArray(value) ? k : (FIELDS[k] ?? k)], Array.isArray(value) ? key : k));
    }
    return path.length ? [[label, Array.isArray(value) ? "(empty list)" : "(empty group)"]] : [];
  }
  if (value === "") return [[label, "(empty text)"]];
  const text = String(value);
  if (typeof value === "boolean") return [[label, value ? "Yes" : "No"]];
  if (OFFICERS.has(key) && names[text]) return [[label, `${names[text]} (${text})`]];
  if (key === "field" && RECORD_FIELDS[text]) return [[label, RECORD_FIELDS[text]]];
  return [[label, text]];
}

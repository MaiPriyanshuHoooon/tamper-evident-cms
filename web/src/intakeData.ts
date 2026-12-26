import { m, t } from "./i18n";
// The registration form and how it becomes the data of case.registered. The
// names and allowed values are those the server parses (server/internal/cases).

export type Answer = "" | "yes" | "no";

export interface DetailsForm {
  case_ref: string;
  registered_on: string;
  unit: string;
  offence: string;
  exam_required: string;
  priority_requested: "" | "critical" | "urgent" | "routine";
  priority_reason: string;
  fir_no: string;
  fir_date: string;
  gd_no: string;
  gd_date: string;
  order_no: string;
  order_date: string;
  police_station: string;
  sections: string;
  court: string;
  due_date: string;
  due_reason: string;
  pending: Answer;
}

export const EMPTY_DETAILS: DetailsForm = {
  case_ref: "", registered_on: "", unit: "", offence: "", exam_required: "", priority_requested: "", priority_reason: "",
  fir_no: "", fir_date: "", gd_no: "", gd_date: "", order_no: "", order_date: "", police_station: "", sections: "",
  court: "", due_date: "", due_reason: "", pending: "",
};

export const ITEM_TYPES = [
  ["mobile", m("Mobile phone / tablet"), "mobile"],
  ["computer", m("Computer / laptop"), "laptop"],
  ["storage_media", m("Storage media"), "card"],
  ["cctv", m("CCTV recorder"), "cctv"],
  ["drone", m("Drone"), "drone"],
  ["sim", m("SIM card"), "chip"],
  ["digital_files", m("Digital files"), "files"],
  ["online_account", m("Online account data"), "cloud"],
] as const;
export type ItemType = (typeof ITEM_TYPES)[number][0];

const DEVICES: ReadonlySet<ItemType> = new Set(["mobile", "computer", "storage_media", "cctv", "drone"]);
export const isDevice = (t: ItemType) => DEVICES.has(t);

export interface Attached {
  name: string;
  size: number;
  sha256: string;
}

export interface ItemForm {
  mark: string;
  type: ItemType;
  make: string;
  model: string;
  colour: string;
  serial_no: string;
  imei: string;
  mac: string;
  uin: string;
  cloud_id: string;
  iccid: string;
  seal_no: string;
  seized_by: string;
  seized_at: string;
  seized_place: string;
  power: "" | "on" | "off" | "not_applicable";
  isolation: "" | "flight_mode" | "shielded_bag" | "none" | "not_applicable";
  battery: string;
  damage: string;
  sim_present: Answer;
  card_present: Answer;
  photographs: Attached[];
  /** Whether a lock secret is held. The secret itself is never part of this form. */
  lock_held: boolean;
}

/** Marks run A, B, C … */
export function nextMark(used: string[]): string {
  for (let i = 0; ; i++) {
    const mark = (i >= 26 ? String.fromCharCode(64 + Math.floor(i / 26)) : "") + String.fromCharCode(65 + (i % 26));
    if (!used.includes(mark)) return mark;
  }
}

export const newItem = (type: ItemType, mark: string): ItemForm => ({
  mark, type, make: "", model: "", colour: "", serial_no: "", imei: "", mac: "", uin: "", cloud_id: "", iccid: "",
  seal_no: "", seized_by: "", seized_at: "", seized_place: "", power: "", isolation: "", battery: "", damage: "",
  sim_present: "", card_present: "", photographs: [], lock_held: false,
});

/** Leaves out empty values: the server refuses null and empty optional keys. */
const given = (o: Record<string, string>) => Object.fromEntries(Object.entries(o).filter(([, v]) => v !== ""));
const bool = (a: Answer) => (a === "" ? {} : a === "yes");

export function detailsData(f: DetailsForm) {
  const ref = (no: string, date: string) => (no || date ? { no, date } : undefined);
  return {
    registered_on: f.registered_on, unit: f.unit, offence: f.offence, exam_required: f.exam_required,
    police_station: f.police_station, court: f.court,
    sections: f.sections.split(";").map((s) => s.trim()).filter(Boolean),
    ...(f.pending && { pending_before_2024_07_01: f.pending === "yes" }),
    priority_requested: f.priority_requested, priority_reason: f.priority_reason,
    fir: ref(f.fir_no, f.fir_date), gd: ref(f.gd_no, f.gd_date), order: ref(f.order_no, f.order_date),
    ...given({ due_date: f.due_date, due_reason: f.due_reason }),
  };
}

export type ConditionForm = Pick<ItemForm, "power" | "isolation" | "battery" | "damage" | "sim_present" | "card_present" | "photographs">;

export const NO_CONDITION: ConditionForm = { power: "", isolation: "", battery: "", damage: "", sim_present: "", card_present: "", photographs: [] };

/** A condition as the server reads it, at seizure, at arrival and at re-sealing. */
export function conditionData(i: ConditionForm) {
  return {
    power: i.power,
    isolation: i.isolation,
    ...(i.battery && { battery: Number(i.battery) }),
    ...given({ damage: i.damage }),
    ...(i.sim_present && { sim_present: bool(i.sim_present) }),
    ...(i.card_present && { card_present: bool(i.card_present) }),
    photographs: i.photographs.map((p) => ({ alg: "SHA-256", sha256: p.sha256 })),
  };
}

export function itemData(i: ItemForm) {
  return {
    mark: i.mark, type: i.type, seal_no: i.seal_no, seized_place: i.seized_place, seized_by: i.seized_by,
    // The officer types the time as read in India.
    seized_at: i.seized_at && `${i.seized_at}:00+05:30`,
    ...given({ make: i.make, model: i.model, colour: i.colour, serial_no: i.serial_no, imei: i.imei, mac: i.mac, uin: i.uin, cloud_id: i.cloud_id }),
    type_fields: given({ iccid: i.iccid }),
    condition_seized: conditionData(i),
    lock_held: i.lock_held,
  };
}

const REQUIRED: [keyof DetailsForm, string][] = [
  ["registered_on", m("Enter the date registered.")],
  ["unit", m("Enter the unit.")],
  ["offence", m("Enter the nature of the offence.")],
  ["exam_required", m("Enter the examination required.")],
  ["priority_requested", m("Choose the priority requested.")],
  ["priority_reason", m("Enter the reason for the priority.")],
  ["police_station", m("Enter the police station.")],
  ["court", m("Enter the forwarding court.")],
  ["pending", m("Say whether the matter was pending before 1 July 2024.")],
];
const REFS = [["fir_no", "fir_date"], ["gd_no", "gd_date"], ["order_no", "order_date"]] as const;

// Rules of the server that are checked here too, so that nothing is signed that it would refuse. The values of
// server/internal/cases/testdata/rules.json are tried on both sides.
const sealForm = /^[A-Za-z0-9/._-]+$/; // cases.SealNumber
const plain = /^[\x00-\x7f]*$/; // numbers and identifiers: no look-alike characters
const thisYear = () => new Date(Date.now() + 5.5 * 3600_000).getUTCFullYear(); // in India

/** A case reference as the server takes it (D-13). */
function caseRefTaken(ref: string) {
  const year = Number(/^[1-9][0-9]{0,5}\/([0-9]{4})$/.exec(ref)?.[1]);
  return year >= 2000 && year <= thisYear();
}

/** 15 digits whose last digit passes the Luhn check. */
const imeiTaken = (s: string) =>
  /^[0-9]{15}$/.test(s) && [...s].reverse().reduce((sum, d, i) => sum + (i % 2 ? (Number(d) * 2) % 9 || (d === "9" ? 9 : 0) : Number(d)), 0) % 10 === 0;

/** What the server (cases.ParseDetails) would refuse, by the field to show it at. Checked before step 2. */
export function detailsFieldProblems(f: DetailsForm): Partial<Record<keyof DetailsForm, string>> {
  const out: Partial<Record<keyof DetailsForm, string>> = {};
  const blank = (key: keyof DetailsForm) => !f[key].trim();
  if (!caseRefTaken(f.case_ref)) out.case_ref = t("Enter the case reference as number/year, for example 311/2026: no leading zero, and a year from 2000 to this year.");
  for (const [key, message] of REQUIRED) if (blank(key)) out[key] = t(message);
  if (!f.sections.split(";").some((s) => s.trim())) out.sections = t("Enter at least one section of law.");
  if (REFS.every(([no, date]) => blank(no) && blank(date))) out.fir_no = t("Give the number and date of the FIR, the General Diary entry or the court order.");
  for (const [no, date] of REFS) {
    if (blank(no) !== blank(date)) out[blank(no) ? no : date] = t("Each FIR, General Diary entry or court order needs both its number and its date.");
  }
  if (f.due_date && blank("due_reason")) out.due_reason = t("Give the reason for the legal due date.");
  if (!f.due_date && !blank("due_reason")) out.due_date = t("Give the legal due date for this reason, or clear the reason.");
  return out;
}

export const detailsProblems = (f: DetailsForm) => [...new Set(Object.values(detailsFieldProblems(f)))];

/** What is missing or wrong in one item, by the field to show it at. */
export function itemFieldProblems(i: ItemForm): Partial<Record<keyof ItemForm, string>> {
  const out: Partial<Record<keyof ItemForm, string>> = {};
  const need = (keys: (keyof ItemForm)[], message: string) => keys.forEach((k) => i[k] || (out[k] = message));
  need(["seal_no", "seized_by", "seized_at", "seized_place"], t("Give the seal number, who seized the item, when and where."));
  if (isDevice(i.type)) need(["make", "model"], t("Give the make and model."));
  need(["power", "isolation"], t("Give the power state and how the item was isolated."));
  if (i.seal_no && !sealForm.test(i.seal_no)) out.seal_no = t("A seal number may have only letters, digits and - / . _ with no spaces.");
  for (const k of ["serial_no", "uin", "cloud_id", "iccid"] as const) if (!plain.test(i[k])) out[k] = t("A serial number, UIN, account ID or ICCID may have only plain letters, digits and signs.");
  if (i.imei && !imeiTaken(i.imei)) out.imei = t("The IMEI is 15 digits, and the last one is a check digit that must be right.");
  if (i.battery && !/^(100|[1-9]?[0-9])$/.test(i.battery)) out.battery = t("Battery level is a whole number from 0 to 100.");
  if (i.photographs.length === 0) out.photographs = t("Attach at least one photograph.");
  return out;
}

export const itemProblems = (i: ItemForm) => [...new Set(Object.values(itemFieldProblems(i)))];

export const identification = (i: ItemForm) =>
  i.imei ? `IMEI ${i.imei}` : i.iccid ? `ICCID ${i.iccid}` : i.serial_no ? `Serial ${i.serial_no}` : i.uin || i.mac || i.cloud_id || "—";

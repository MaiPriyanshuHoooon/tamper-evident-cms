import { t } from "./text";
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
  ["mobile", "Mobile phone / tablet", "mobile"],
  ["computer", "Computer / laptop", "laptop"],
  ["storage_media", "Storage media", "card"],
  ["cctv", "CCTV recorder", "cctv"],
  ["drone", "Drone", "drone"],
  ["sim", "SIM card", "chip"],
  ["digital_files", "Digital files", "files"],
  ["online_account", "Online account data", "cloud"],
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
  ["registered_on", "Enter the date registered."],
  ["unit", "Enter the unit."],
  ["offence", "Enter the nature of the offence."],
  ["exam_required", "Enter the examination required."],
  ["priority_requested", "Choose the priority requested."],
  ["priority_reason", "Enter the reason for the priority."],
  ["police_station", "Enter the police station."],
  ["court", "Enter the forwarding court."],
  ["pending", "Say whether the matter was pending before 1 July 2024."],
];
const REFS = [["fir_no", "fir_date"], ["gd_no", "gd_date"], ["order_no", "order_date"]] as const;

// Rules of the server that are checked here too, so that nothing is signed that it would refuse. The values of
// server/internal/cases/testdata/rules.json are tried on both sides.
const sealForm = /^[A-Za-z0-9/._-]+$/; // cases.SealNumber
const plain = /^[\x00-\x7f]*$/; // numbers and identifiers: no look-alike characters
const macForm = /^[0-9A-Fa-f]{2}(:[0-9A-Fa-f]{2}){5}$/;
const inIndia = () => new Date(Date.now() + 5.5 * 3600_000).toISOString();
const thisYear = () => Number(inIndia().slice(0, 4));

// The rule for every text of a record: ledger.CheckText. The signs written before a number in Arabic script show, so
// they are not hidden; the two joiners are allowed in Hindi.
const LONGEST = 500;
const visible = /(?!\p{Default_Ignorable_Code_Point})[\p{L}\p{Nd}]/u;
const hidden = /(?![\u0600-\u0605\u06dd\u070f\u0890\u0891\u08e2\u{110bd}\u{110cd}])[\p{Cf}\p{Zl}\p{Zp}\p{Default_Ignorable_Code_Point}]/u;
const hindi = /(?=\p{Script=Devanagari})\p{L}/u;

/** What the server would refuse in a text, or "". */
export function textProblem(s: string): string {
  if (!visible.test(s)) return t("Write at least one letter or digit. A sign such as - alone is not taken.");
  if ([...s].length > LONGEST) return t("This is too long: at most {n} characters.", { n: LONGEST });
  if (/\p{Cc}/u.test(s)) return t("Write this on one line. Put a semicolon where a new line would start.");
  if (hidden.test(hindi.test(s) ? s.replace(/[\u200c\u200d]/g, "") : s)) return t("This text holds a character that cannot be seen. Type it again by hand.");
  return "";
}

/** Adds the message of each filled text that has none yet. */
function checkTexts<K extends string>(form: Record<K, unknown>, keys: readonly K[], out: Partial<Record<K, string>>) {
  for (const key of keys) {
    const problem = form[key] !== "" && !out[key] && textProblem(String(form[key]));
    if (problem) out[key] = problem;
  }
}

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
  checkTexts(f, ["unit", "offence", "exam_required", "priority_reason", "police_station", "court", "due_reason", "fir_no", "gd_no", "order_no"], out);
  const sections = detailsData(f).sections;
  const wrong = sections.map(textProblem).find(Boolean);
  if (wrong) out.sections = wrong;
  else if (new Set(sections).size < sections.length) out.sections = t("The same section is written twice.");
  for (const key of ["registered_on", "fir_date", "gd_date", "order_date", "due_date"] as const) {
    if (f[key].length > 10) out[key] = t("Write the year with four digits.");
  }
  if (!out.registered_on && f.registered_on > inIndia().slice(0, 10)) out.registered_on = t("The date registered cannot be after today.");
  for (const [, date] of REFS) if (!out[date] && !out.registered_on && f[date] > f.registered_on) out[date] = t("This date cannot be after the date registered.");
  return out;
}

/** Before "Next", a message stands only at a field that was left with something wrong in it, not at an empty one. */
export const atLeft = <K extends string>(problems: Partial<Record<K, string>>, form: Record<K, unknown>, left: ReadonlySet<string>) =>
  Object.fromEntries(Object.entries(problems).filter(([key]) => left.has(key) && form[key as K] !== "")) as Partial<Record<K, string>>;

export const detailsProblems = (f: DetailsForm) => [...new Set(Object.values(detailsFieldProblems(f)))];

/** What is missing or wrong in one item, by the field to show it at. */
export function itemFieldProblems(i: ItemForm): Partial<Record<keyof ItemForm, string>> {
  const out: Partial<Record<keyof ItemForm, string>> = {};
  const need = (keys: (keyof ItemForm)[], message: string) => keys.forEach((k) => i[k] || (out[k] = message));
  need(["seal_no", "seized_by", "seized_at", "seized_place"], t("Give the seal number, who seized the item, when and where."));
  if (isDevice(i.type)) need(["make", "model"], t("Give the make and model."));
  need(["power", "isolation"], t("Give the power state and how the item was isolated."));
  if (i.seal_no && !sealForm.test(i.seal_no)) out.seal_no = t("A seal number may have only letters, digits and - / . _ with no spaces, for example S-12/2026.");
  for (const k of ["serial_no", "uin", "cloud_id", "iccid"] as const) if (!plain.test(i[k])) out[k] = t("A serial number, UIN, account ID or ICCID may have only plain letters, digits and signs.");
  if (i.imei && !imeiTaken(i.imei)) out.imei = t("The IMEI is 15 digits, and the last one is a check digit that must be right.");
  if (i.battery && !/^(100|[1-9]?[0-9])$/.test(i.battery)) out.battery = t("Battery level is a whole number from 0 to 100.");
  if (i.mac && !macForm.test(i.mac)) out.mac = t("A MAC address is six pairs of 0 to 9 and A to F, separated by colons, for example 00:1A:2B:3C:4D:5E.");
  if (i.seized_at && !(Date.parse(`${i.seized_at}:00+05:30`) <= Date.now())) out.seized_at = t("Give a date and time that is not in the future.");
  checkTexts(i, ["seal_no", "seized_by", "seized_place", "make", "model", "colour", "serial_no", "uin", "cloud_id", "iccid", "damage"], out);
  if (i.photographs.length === 0) out.photographs = t("Attach at least one photograph.");
  return out;
}

export const itemProblems = (i: ItemForm) => [...new Set(Object.values(itemFieldProblems(i)))];

export const identification = (i: ItemForm) =>
  i.imei ? `IMEI ${i.imei}` : i.iccid ? `ICCID ${i.iccid}` : i.serial_no ? `Serial ${i.serial_no}` : i.uin || i.mac || i.cloud_id || "—";

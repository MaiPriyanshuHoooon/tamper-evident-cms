// The record of one case (GET /api/cases/record): what the next step on it is
// taken on. The data of a signed block is read back into the forms here.
import { t } from "./i18n";
import { EMPTY_DETAILS, newItem, type Answer, type DetailsForm, type ItemForm, type ItemType } from "./intakeData";
import { useLoad } from "./ui";

export interface SignedItem {
  mark: string;
  type: ItemType;
  make?: string;
  model?: string;
  colour?: string;
  serial_no?: string;
  imei?: string;
  mac?: string;
  uin?: string;
  cloud_id?: string;
  seal_no: string;
  seized_at: string;
  seized_place: string;
  seized_by: string;
  type_fields?: { iccid?: string };
  condition_seized: SignedCondition;
  lock_held: boolean;
}
export interface SignedCondition {
  power: string;
  isolation: string;
  battery?: number;
  damage?: string;
  sim_present?: boolean;
  card_present?: boolean;
  photographs: { alg: string; sha256: string }[];
}
export interface SignedDocument {
  kind: "request_letter" | "seizure_list" | "seal_impression" | "source_part_a" | "other";
  name: string;
  sha256: string;
  alg: string;
  mark?: string;
}
export type SignedCase = Record<string, unknown>;

export interface CaseItem {
  mark: string;
  type: ItemType;
  description: string;
  status: string;
  /** The number of the seal the item has now. */
  seal_no: string;
  analyst: string;
  /** The user ID of the analyst, "" when there is none: two of one name are told apart by it. */
  analyst_id?: string;
  mine: boolean;
  /** The officer asking received this item as its analyst, so may not review a report of the case (FR-WF-11). */
  held_by_you?: boolean;
  /** What the analyst noted, while the Lab Manager's decision on a broken seal is awaited. */
  seal_note?: string;
  report?: { sha256: string; log: string; tool: string; tool_version: string; by: string; changes?: string };
  /** True while the item is examined again for an amended report. */
  reopened?: boolean;
  /** The released reports of the item, oldest first. */
  versions?: { version: number; sha256: string; released_at: string; changes?: string }[];
}

export interface CaseRecord {
  case_ref: string;
  title: string;
  status: string;
  on_hold: boolean;
  /** Why a released case is being amended, and which items. Absent otherwise. */
  reopened?: { reason: string; items: string[] };
  priority_requested: "critical" | "urgent" | "routine";
  priority_reason: string;
  priority_approved?: "critical" | "urgent" | "routine";
  /** Why the case or an item was last sent back. */
  returned: { mark: string; reason: string }[];
  /** The last day, in IST, on which the files are kept. Absent while none is set. */
  retention?: { keep_until: string; reason: string };
  /** The Team Leads who may sign an erasure order; given to the Lab Manager on a closed case. */
  team_leads?: { user_id: string; name: string }[];
  /** The erasure order of an erased case, and how many of its files are still in the storage; no number while the server cannot count them. */
  erasure?: { block: number; ground: "period_over" | "court_order"; order_no?: string; method: string; media_by: string; reason: string; files_remaining?: number };
  /** Whom an action of several signers may name: an IO for the Lab Manager, a Lab Manager for the IO. */
  officers?: { user_id: string; name: string }[];
  /** Each correction of the record, oldest first, with the values before and after. */
  corrections?: { corrects: number; reason: string; by: string; at: string; sent_back?: boolean; changes: { field: string; mark?: string; old: string; new: string }[] }[];
  /** The registration as it counts now, with its corrections. */
  registration: { block: number; mine: boolean; data: { case: SignedCase; documents?: SignedDocument[]; items?: SignedItem[] } };
  /** may_correct: an acting officer signed it and this Lab Manager may now correct it. */
  acceptance?: { block: number; mine: boolean; may_correct?: boolean; data: { checks: { notes?: string }; items: { mark: string; condition_arrived: SignedCondition }[] } };
  items: CaseItem[];
}

export const useRecord = (caseRef: string) => useLoad<CaseRecord>(`/api/cases/record?case=${encodeURIComponent(caseRef)}`);

const text = (v: unknown) => (typeof v === "string" ? v : "");

export function detailsForm(caseRef: string, c: SignedCase): DetailsForm {
  const ref = (key: string) => (c[key] ?? {}) as { no?: string; date?: string };
  const pending = c.pending_before_2024_07_01;
  const plain = Object.fromEntries(
    Object.keys(EMPTY_DETAILS).map((k) => [k, text(c[k])]),
  ) as unknown as DetailsForm;
  return {
    ...plain,
    case_ref: caseRef,
    fir_no: text(ref("fir").no), fir_date: text(ref("fir").date),
    gd_no: text(ref("gd").no), gd_date: text(ref("gd").date),
    order_no: text(ref("order").no), order_date: text(ref("order").date),
    sections: Array.isArray(c.sections) ? c.sections.join("; ") : "",
    pending: typeof pending === "boolean" ? (pending ? "yes" : "no") : "",
  };
}

/** A signed time as the value of a date and time field, in IST. */
function fieldTime(signed: string): string {
  const t = Date.parse(signed);
  return Number.isNaN(t) ? "" : new Date(t + 5.5 * 3600 * 1000).toISOString().slice(0, 16);
}

const answer = (v?: boolean): Answer => (v === undefined ? "" : v ? "yes" : "no");

/** An item of a registration or a draft. A photograph is known only by its fingerprint. */
export function itemForm(i: Partial<SignedItem> & Pick<SignedItem, "mark" | "type">): ItemForm {
  const c: Partial<SignedCondition> = i.condition_seized ?? {};
  return {
    ...newItem(i.type, i.mark),
    make: text(i.make), model: text(i.model), colour: text(i.colour), serial_no: text(i.serial_no), imei: text(i.imei),
    mac: text(i.mac), uin: text(i.uin), cloud_id: text(i.cloud_id), iccid: text(i.type_fields?.iccid),
    seal_no: text(i.seal_no), seized_by: text(i.seized_by), seized_place: text(i.seized_place),
    seized_at: fieldTime(text(i.seized_at)),
    power: (c.power ?? "") as ItemForm["power"], isolation: (c.isolation ?? "") as ItemForm["isolation"],
    battery: c.battery === undefined ? "" : String(c.battery), damage: text(c.damage),
    sim_present: answer(c.sim_present), card_present: answer(c.card_present),
    photographs: (c.photographs ?? []).map((p) => ({ name: t("Photograph already recorded"), size: 0, sha256: p.sha256 })),
    lock_held: i.lock_held === true,
  };
}

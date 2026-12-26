// A correction of a record after acceptance (FR-LED-05, F5.3): one value, with
// its old value beside the new one and a reason. A change that says what a case or
// device is names a Lab Manager, who signs after the officer.
import { m, t, tx } from "./i18n";
import { useState } from "react";
import { formatDateTime } from "./format";
import { Area, Pickone, SignForm, YES_NO, type Errors } from "./forms";
import { Field, FieldError } from "./intake";
import { RECORD_FIELDS, SENT_BACK } from "./labels";
import type { CaseRecord } from "./record";
import { Card } from "./ui";

export type Which = "registration" | "acceptance";

export interface CorrectionForm {
  field: string;
  value: string;
  reason: string;
  /** The Lab Manager who signs a change of what a case or device is. */
  manager?: string;
}
export const emptyCorrection = (): CorrectionForm => ({ field: "", value: "", reason: "" });

export interface Correctable {
  key: string;
  label: string;
  field: string;
  mark?: string;
  value: string;
}

const CASE_FIELDS = [["offence", m("Nature of offence")], ["exam_required", m("Examination required")], ["priority_reason", m("Reason for the priority")], ["due_reason", m("Reason for the legal due date")]] as const;

const recorded = (label: string, field: string, value: unknown, mark?: string): Correctable[] =>
  typeof value === "string" && value !== "" ? [{ key: mark ? `${mark}.${field}` : field, label: mark ? t("Item {mark}: {label}", { mark, label: t(label) }) : t(label), field, mark, value }] : [];

/** Only a value that was recorded can be replaced (SDS §3.5). */
export function correctionFields(data: CaseRecord, which: Which): Correctable[] {
  if (which === "acceptance") {
    const signed = data.acceptance?.data;
    return [
      ...recorded(m("Acceptance notes"), "notes", signed?.checks.notes),
      ...(signed?.items ?? []).flatMap((i) => recorded(m("damage seen on arrival"), "damage", i.condition_arrived.damage, i.mark)),
    ];
  }
  const signed = data.registration.data;
  return [
    ...CASE_FIELDS.flatMap(([field, label]) => recorded(label, field, signed.case[field])),
    ...(signed.items ?? []).flatMap((i) => [
      ...recorded(m("colour"), "colour", i.colour, i.mark),
      ...recorded(m("place of seizure"), "seized_place", i.seized_place, i.mark),
      ...recorded(m("damage seen at seizure"), "damage", i.condition_seized.damage, i.mark),
    ]),
  ];
}

/** The legal details of the case form (D-76), by the field of a correction. */
const LEGAL = ["fir_no", "fir_date", "gd_no", "gd_date", "order_no", "order_date", "sections", "court", "police_station"] as const;
const isLegal = (field: string) => (LEGAL as readonly string[]).includes(field);

/** A recorded legal detail as text: a number and its date are held together, the sections as a list. */
function legal(c: Record<string, unknown>, field: string): unknown {
  const [ref, key] = field.split("_");
  if (key === "no" || key === "date") return (c[ref!] as Record<string, unknown> | undefined)?.[key];
  const v = c[field];
  return Array.isArray(v) ? v.join("; ") : v;
}

const IDENTITY = ["make", "model", "serial_no", "imei", "uin", "uid", "mac", "cloud_id"] as const;
const PENDING = "pending_before_2024_07_01";
const isIdentity = (field: string) => field === PENDING || isLegal(field) || (IDENTITY as readonly string[]).includes(field);

/** The recorded values that say what a case or device is (SDS §3.5). The acceptance holds none. */
export function identityFields(data: CaseRecord, which: Which): Correctable[] {
  if (which === "acceptance") return [];
  const signed = data.registration.data;
  const pending = signed.case[PENDING];
  return [
    ...LEGAL.flatMap((f) => recorded(RECORD_FIELDS[f]!, f, legal(signed.case, f))),
    ...recorded(RECORD_FIELDS[PENDING]!, PENDING, typeof pending === "boolean" ? (pending ? m("Yes") : m("No")) : ""),
    ...(signed.items ?? []).flatMap((i) => IDENTITY.flatMap((f) => recorded(RECORD_FIELDS[f]!, f, (i as unknown as Record<string, unknown>)[f], i.mark))),
  ];
}
export const fieldsOf = (data: CaseRecord, which: Which) => [...correctionFields(data, which), ...identityFields(data, which)];

export function correctionErrors(data: CaseRecord, which: Which, form: CorrectionForm): Errors {
  const errors: Errors = {};
  const chosen = fieldsOf(data, which).find((f) => f.key === form.field);
  if (!chosen) errors.field = t("Choose what to correct.");
  if (!form.value.trim()) errors.value = t("Enter the new value.");
  else if (form.value.trim() === chosen?.value) errors.value = t("The new value is the same as the old one.");
  if (chosen && isIdentity(chosen.field) && !form.manager) errors.manager = t("Choose the Lab Manager who signs after you.");
  if (!form.reason.trim()) errors.reason = t("Give the reason for the correction.");
  return errors;
}

export function correctionData(data: CaseRecord, which: Which, form: CorrectionForm) {
  const chosen = fieldsOf(data, which).find((f) => f.key === form.field)!;
  const block = which === "acceptance" ? data.acceptance!.block : data.registration.block;
  const value = chosen.field === PENDING ? form.value === "Yes"
    : chosen.field === "sections" ? form.value.split(";").map((s) => s.trim()).filter(Boolean)
    : form.value.trim();
  return {
    block, reason: form.reason.trim(), changes: [{ mark: chosen.mark, field: chosen.field, value }],
    ...(isIdentity(chosen.field) && { lab_manager: form.manager }),
  };
}

export function CorrectionView({ data, which, form, set, shown, onShow }: {
  data: CaseRecord;
  which: Which;
  form: CorrectionForm;
  set: (f: CorrectionForm) => void;
  shown: boolean;
  onShow: () => void;
}) {
  const fields = fieldsOf(data, which);
  const chosen = fields.find((f) => f.key === form.field);
  const errors = correctionErrors(data, which, form);
  const see: Errors = shown ? errors : {};
  return (
    <Card title={which === "acceptance" ? t("Correct the acceptance") : t("Correct the registration")} note={t("The old value stays in the record")}>
      <div className="form one" data-form>
        <Pickone legend={t("What to correct")} name={`${which}-field`} value={form.field} error={see.field}
          set={(field) => set({ ...form, field, value: "" })} options={fields.map((f) => [f.key, f.label])} />
        {chosen && (
          <dl className="pairs">
            <div className="pair"><dt>{t("Old value")}</dt><dd>{chosen.field === PENDING ? t(chosen.value) : chosen.value}</dd></div>
            <div className="pair"><dt>{t("New value")}</dt><dd>{form.value.trim() ? (chosen.field === PENDING ? t(form.value.trim()) : form.value.trim()) : "—"}</dd></div>
          </dl>
        )}
        {chosen?.field === PENDING ? (
          <Pickone legend={t("New value")} name={`${which}-value`} value={form.value === "Yes" || form.value === "No" ? form.value : ""}
            set={(value) => set({ ...form, value })} options={YES_NO.map(([, label]) => [label, t(label)])} error={see.value} />
        ) : (
          <Field label={chosen?.field === "sections" ? t("New value (separate the sections with ;)") : t("New value")} value={form.value}
            type={chosen?.field.endsWith("_date") ? "date" : "text"} set={(value) => set({ ...form, value })} error={see.value} />
        )}
        <Area label={t("Reason for the correction")} value={form.reason} set={(reason) => set({ ...form, reason })} error={see.reason} />
        {chosen && isIdentity(chosen.field) && (
          <label className="field">
            {t("Lab Manager who signs after you")}
            <select value={form.manager ?? ""} onChange={(ev) => set({ ...form, manager: ev.target.value })} aria-invalid={see.manager ? true : undefined}>
              <option value="">{t("Choose the Lab Manager")}</option>
              {(data.officers ?? []).map((o) => <option key={o.user_id} value={o.user_id}>{o.name} ({o.user_id})</option>)}
            </select>
            <FieldError message={see.manager} />
          </label>
        )}
        <div className="card-foot">
          <SignForm errors={errors} onShow={onShow}
            actions={() => [{ action: "record.corrected", case_ref: data.case_ref, data: correctionData(data, which, form) }]} />
          <span className="sub">{t("You sign the new value and the reason.")}</span>
        </div>
      </div>
    </Card>
  );
}

/** What was corrected in the record, with the old and the new value. Nothing is shown while there is none. */
export function CorrectionsCard({ data }: { data: CaseRecord }) {
  if (!data.corrections?.length) return null;
  return (
    <Card title={t("Corrections of the record")} note={t("The old value stays in the record")}>
      {data.corrections.map((c, n) => (
        <p className="note" key={n}>
          {c.changes.map((ch) => (
            <span className="sub" key={`${ch.mark ?? ""} ${ch.field}`}>
              {ch.mark ? `${t("Item {mark},", { mark: ch.mark })} ` : ""}
              {tx("{field}: was {old}, now {new}", { field: RECORD_FIELDS[ch.field] ? t(RECORD_FIELDS[ch.field]!) : ch.field, old: <q>{ch.old || t("empty")}</q>, new: <q>{ch.new || t("empty")}</q> })}
            </span>
          ))}
          <span className="sub">{c.by}, {formatDateTime(c.at)}. {t("Reason: {reason}", { reason: c.reason })}</span>
          {c.sent_back && <span className="sub"><b>{t(SENT_BACK)}</b></span>}
        </p>
      ))}
    </Card>
  );
}

/** The states in which a record can be corrected: after acceptance, before release. */
export const correctable = (data: CaseRecord) => !data.on_hold && ["accepted", "assigned", "in_examination", "tech_review", "final_review"].includes(data.status);

export function Correction({ data, which }: { data: CaseRecord; which: Which }) {
  const [form, set] = useState(emptyCorrection);
  const [shown, setShown] = useState(false);
  return <CorrectionView data={data} which={which} form={form} set={set} shown={shown} onShow={() => setShown(true)} />;
}

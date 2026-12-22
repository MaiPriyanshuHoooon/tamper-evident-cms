// A correction of a record after acceptance (FR-LED-05, F5.3): one value, with
// its old value beside the new one and a reason, signed by one officer. A change
// that says what a case or device is needs a second signer and is not offered here.
import { useState } from "react";
import { Area, Pickone, SignForm, type Errors } from "./forms";
import { Field } from "./intake";
import type { CaseRecord } from "./record";
import { Card, Note } from "./ui";

export type Which = "registration" | "acceptance";

export interface CorrectionForm {
  field: string;
  value: string;
  reason: string;
}
export const emptyCorrection = (): CorrectionForm => ({ field: "", value: "", reason: "" });

export interface Correctable {
  key: string;
  label: string;
  field: string;
  mark?: string;
  value: string;
}

const CASE_FIELDS = [["offence", "Nature of offence"], ["exam_required", "Examination required"], ["priority_reason", "Reason for the priority"], ["due_reason", "Reason for the legal due date"]] as const;

const recorded = (label: string, field: string, value: unknown, mark?: string): Correctable[] =>
  typeof value === "string" && value !== "" ? [{ key: mark ? `${mark}.${field}` : field, label: mark ? `Item ${mark}: ${label}` : label, field, mark, value }] : [];

/** Only a value that was recorded can be replaced (SDS §3.5). */
export function correctionFields(data: CaseRecord, which: Which): Correctable[] {
  if (which === "acceptance") {
    const signed = data.acceptance?.data;
    return [
      ...recorded("Acceptance notes", "notes", signed?.checks.notes),
      ...(signed?.items ?? []).flatMap((i) => recorded("damage seen on arrival", "damage", i.condition_arrived.damage, i.mark)),
    ];
  }
  const signed = data.registration.data;
  return [
    ...CASE_FIELDS.flatMap(([field, label]) => recorded(label, field, signed.case[field])),
    ...(signed.items ?? []).flatMap((i) => [
      ...recorded("colour", "colour", i.colour, i.mark),
      ...recorded("place of seizure", "seized_place", i.seized_place, i.mark),
      ...recorded("damage seen at seizure", "damage", i.condition_seized.damage, i.mark),
    ]),
  ];
}

export function correctionErrors(data: CaseRecord, which: Which, form: CorrectionForm): Errors {
  const errors: Errors = {};
  const chosen = correctionFields(data, which).find((f) => f.key === form.field);
  if (!chosen) errors.field = "Choose what to correct.";
  if (!form.value.trim()) errors.value = "Enter the new value.";
  else if (form.value.trim() === chosen?.value) errors.value = "The new value is the same as the old one.";
  if (!form.reason.trim()) errors.reason = "Give the reason for the correction.";
  return errors;
}

export function correctionData(data: CaseRecord, which: Which, form: CorrectionForm) {
  const chosen = correctionFields(data, which).find((f) => f.key === form.field)!;
  const block = which === "acceptance" ? data.acceptance!.block : data.registration.block;
  return { block, reason: form.reason.trim(), changes: [{ mark: chosen.mark, field: chosen.field, value: form.value.trim() }] };
}

export function CorrectionView({ data, which, form, set, shown, onShow }: {
  data: CaseRecord;
  which: Which;
  form: CorrectionForm;
  set: (f: CorrectionForm) => void;
  shown: boolean;
  onShow: () => void;
}) {
  const fields = correctionFields(data, which);
  const chosen = fields.find((f) => f.key === form.field);
  const errors = correctionErrors(data, which, form);
  const see: Errors = shown ? errors : {};
  return (
    <Card title={which === "acceptance" ? "Correct the acceptance" : "Correct the registration"} note="The old value stays in the record">
      <div className="form one" data-form>
        <Pickone legend="What to correct" name={`${which}-field`} value={form.field} error={see.field}
          set={(field) => set({ ...form, field, value: "" })} options={fields.map((f) => [f.key, f.label])} />
        {chosen && (
          <dl className="pairs">
            <div className="pair"><dt>Old value</dt><dd>{chosen.value}</dd></div>
            <div className="pair"><dt>New value</dt><dd>{form.value.trim() || "—"}</dd></div>
          </dl>
        )}
        <Field label="New value" value={form.value} set={(value) => set({ ...form, value })} error={see.value} />
        <Area label="Reason for the correction" value={form.reason} set={(reason) => set({ ...form, reason })} error={see.reason} />
        <Note icon="info">A change of what a case or device is, such as a serial number, needs a second signer. It is not made here.</Note>
        <div className="card-foot">
          <SignForm errors={errors} onShow={onShow}
            actions={() => [{ action: "record.corrected", case_ref: data.case_ref, data: correctionData(data, which, form) }]} />
          <span className="sub">You sign the new value and the reason.</span>
        </div>
      </div>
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

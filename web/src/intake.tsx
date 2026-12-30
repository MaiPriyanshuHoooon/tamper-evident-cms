// New case (ui-spec §4.1: intake-a, intake-b). Step 3, review and sign, has no
// approved design yet: it is a plain list of what is signed, built from the
// cards of steps 1 and 2.
import { t } from "./text";
import { useEffect, useRef, useState, type FocusEvent, type FormEvent, type InputHTMLAttributes } from "react";
import { asApiError, checkForm, createDraft, saveDraft, saveLock, type Me, type SignedDraft } from "./api";
import { formatDate, formatDateTime } from "./format";
import { fileSize, PickFile, RemoveFile } from "./files";
import { Icon } from "./icons";
import { markSaved, markTyped } from "./leave";
import {
  atLeft, detailsData, detailsFieldProblems, detailsProblems, EMPTY_DETAILS, identification, isDevice, ITEM_TYPES, itemData, itemFieldProblems, itemProblems, newItem, nextMark, textProblem,
  type Answer, type Attached, type DetailsForm, type ItemForm, type ItemType,
} from "./intakeData";
import { ActionButton, useSlidingHighlight, type Outcome } from "./motion";
import { documentName, incomplete, removeItem, stillToAttach, type Again, type Start } from "./reopen";
import { failureText, SignButton, type Signable } from "./sign";
import { Status } from "./status";
import { Banner, Card, Choice, Hash, Note, PageHead, Table } from "./ui";

export interface Doc extends Attached {
  kind: "request_letter" | "seizure_list" | "seal_impression" | "source_part_a" | "other";
  mark?: string;
}

const DOC_KINDS = [["request_letter", "Request letter"], ["seizure_list", "Seizure list"], ["seal_impression", "Seal impression"], ["other", "Other document"]] as const;
const YES_NO: [Answer, string][] = [["yes", "Yes"], ["no", "No"]];
const PRIORITIES: [DetailsForm["priority_requested"], string][] = [["critical", "Critical"], ["urgent", "Urgent"], ["routine", "Routine"]];
const POWER: [ItemForm["power"], string][] = [["on", "On"], ["off", "Off"], ["not_applicable", "Not applicable"]];
const ISOLATION: [ItemForm["isolation"], string][] = [["flight_mode", "Flight mode"], ["shielded_bag", "Shielded bag"], ["none", "None"], ["not_applicable", "Not applicable"]];
/** The words of a chosen value, as its buttons show them. */
const chosen = <V extends string>(options: [V, string][], value: V) => {
  const label = options.find((o) => o[0] === value)?.[1];
  return label ? t(label) : value;
};
const typeName = (type: ItemType) => {
  const known = ITEM_TYPES.find((entry) => entry[0] === type)?.[1];
  return known ? t(known) : type;
};

export function draftBody(details: DetailsForm, items: ItemForm[], docs: Doc[]) {
  return {
    case_ref: details.case_ref,
    case: detailsData(details),
    documents: docs.map((d) => ({ kind: d.kind, name: d.name, sha256: d.sha256, alg: "SHA-256", mark: d.mark })),
    items: items.map(itemData),
  };
}

/** The one signed block that registers the case and all its items (SDS §10.3). */
export function registration(details: DetailsForm, items: ItemForm[], docs: Doc[], action: Start["action"] = "case.registered"): Signable {
  const { case_ref, ...data } = draftBody(details, items, docs);
  return { action, case_ref, data };
}

/** Notes the fields that the officer has left, by their data-field, for the messages before "Next". */
function useLeft() {
  const [left, setLeft] = useState<ReadonlySet<string>>(new Set());
  const onBlur = (ev: FocusEvent) => {
    const key = (ev.target as HTMLElement).dataset.field;
    if (key) setLeft((all) => (all.has(key) ? all : new Set(all).add(key)));
  };
  return { left, onBlur };
}

export function FieldError({ message }: { message?: string }) {
  return message ? <span className="field-error">{message}</span> : null;
}

export function Field({ label, value, set, wide, error, ...input }: {
  error?: string;
  label: string;
  value: string;
  set?: (v: string) => void;
  wide?: boolean;
} & Omit<InputHTMLAttributes<HTMLInputElement>, "value">) {
  return (
    <label className={["field", wide && "wide", input.required && "must"].filter(Boolean).join(" ")}>
      {label}
      <input {...input} value={value} readOnly={!set} onChange={(ev) => set?.(ev.target.value)} aria-invalid={error ? true : undefined} />
      <FieldError message={error} />
    </label>
  );
}

function Stepper({ step }: { step: 1 | 2 | 3 }) {
  return (
    <ol className="stepper">
      {["Case details", "Evidence items", "Review and sign"].map((name, i) => (
        <li key={name} className={i + 1 === step ? "on" : i + 1 < step ? "done" : undefined} aria-current={i + 1 === step ? "step" : undefined}>
          <b aria-hidden="true">{i + 1 < step ? <Icon name="check" size={13} /> : i + 1}</b>
          {t(name)}
          {i + 1 < step && <span className="sr-only"> {" "}{t("(done)")}</span>}
        </li>
      ))}
    </ol>
  );
}

export function Problems({ list }: { list: string[] }) {
  if (list.length === 0) return null;
  return (
    <Banner icon="warning" title={t("Complete these first")}>
      {list.join(" ")}
    </Banner>
  );
}

export function CaseDetails({ form, set, officer, docs, addDoc, removeDoc, errors = {}, fixedRef, onBlur }: {
  onBlur?: (ev: FocusEvent) => void;
  /** The reference of a case that exists already cannot be changed. */
  fixedRef?: boolean;
  errors?: ReturnType<typeof detailsFieldProblems>;
  form: DetailsForm;
  set: (patch: Partial<DetailsForm>) => void;
  officer: string;
  docs: Doc[];
  addDoc: (d: Doc) => void;
  removeDoc?: (d: Doc) => void;
}) {
  const field = (key: keyof DetailsForm) => ({ value: form[key], set: (v: string) => set({ [key]: v }), error: errors[key], "data-field": key });
  // The FIR is mandatory while neither of the other two is given; a number needs its date, and a date its number.
  const has = (ref: "fir" | "gd" | "order") => !!(form[`${ref}_no`] || form[`${ref}_date`]);
  const needs = (ref: "fir" | "gd" | "order") => has(ref) || (ref === "fir" && !has("gd") && !has("order"));
  return (
    <div className="stack" onBlur={onBlur}>
        <Card title={t("Case information")}>
          <div className="form">
            <Field label={t("Case reference")} {...field("case_ref")} set={fixedRef ? undefined : field("case_ref").set} required placeholder={t("Number/year")} />
            <Field label={t("Date registered")} {...field("registered_on")} type="date" required />
            <Field label={t("Unit")} {...field("unit")} required />
            <Field label={t("Investigating Officer")} value={officer} />
            <Field label={t("Nature of offence")} {...field("offence")} required />
            <label className="field wide must">
              {t("Examination required, in order of importance")}
              <textarea rows={3} required data-field="exam_required" value={form.exam_required} onChange={(ev) => set({ exam_required: ev.target.value })} aria-invalid={errors.exam_required ? true : undefined} />
              <FieldError message={errors.exam_required} />
            </label>
            <div className="field">
              <Choice required legend={t("Priority requested")} name="priority" value={form.priority_requested} onChange={(v) => set({ priority_requested: v })}
                options={PRIORITIES} />
              <FieldError message={errors.priority_requested} />
            </div>
            <Field label={t("Reason")} {...field("priority_reason")} required />
          </div>
        </Card>
        <Card title={t("Legal details")} note={t("At least one of FIR, General Diary or court order")}>
          <div className="form">
            <Field label={t("FIR number")} {...field("fir_no")} required={needs("fir")} />
            <Field label={t("FIR date")} {...field("fir_date")} type="date" required={needs("fir")} />
            <Field label={t("Police station")} {...field("police_station")} required />
            <details className="more wide" open={errors.gd_no || errors.gd_date || errors.order_no || errors.order_date ? true : undefined}>
              <summary>{t("General Diary entry or court order")}</summary>
              <div className="form">
                <Field label={t("General Diary number")} {...field("gd_no")} required={needs("gd")} />
                <Field label={t("General Diary date")} {...field("gd_date")} type="date" required={needs("gd")} />
                <Field label={t("Court order number")} {...field("order_no")} required={needs("order")} />
                <Field label={t("Court order date")} {...field("order_date")} type="date" required={needs("order")} />
              </div>
            </details>
            <Field label={t("Sections of law (separate with a semicolon)")} {...field("sections")} required wide />
            <Field label={t("Forwarding court")} {...field("court")} required />
            <Field label={t("Legal due date")} {...field("due_date")} type="date" required={!!form.due_reason} />
            <Field label={t("Reason for this date")} {...field("due_reason")} required={!!form.due_date} />
            <div className="wide">
              <Choice required legend={t("Was this matter pending before 1 July 2024?")} name="pending" value={form.pending} onChange={(v) => set({ pending: v })} options={YES_NO} />
              <FieldError message={errors.pending} />
              <span className="sub">{t("This decides which certificate the court needs.")}</span>
            </div>
          </div>
        </Card>
      <div className="even">
        <Card title={t("Documents")}>
          <ul>
            {DOC_KINDS.map(([kind, name]) => (
              <li className="row" key={kind}>
                <span className="tile-icon"><Icon name={kind === "seal_impression" ? "image" : "file"} /></span>
                <span className="grow">
                  {t(name)}
                  {kind === "other" && <span className="sub">{t("Optional")}</span>}
                  {docs.filter((d) => d.kind === kind && !d.mark).map((d) => (
                    <span className="sub" key={d.sha256}>
                      {d.name} · {fileSize(d.size)} · SHA-256 <Hash value={d.sha256} />
                      {removeDoc && <> <RemoveFile name={d.name} onRemove={() => removeDoc(d)} /></>}
                    </span>
                  ))}
                </span>
                <PickFile label={t("Attach {name}", { name: t(name).toLowerCase() })} text={t("Attach")} onPicked={(f) => addDoc({ ...f, kind })} />
              </li>
            ))}
          </ul>
        </Card>
        <Card title={t("Before you continue")}>
          <ul>
            <li><Note icon="file">{t("Each document receives a SHA-256 fingerprint when you attach it.")}</Note></li>
            <li><Note icon="clock">{t("Enter the legal due date yourself. The system does not calculate it.")}</Note></li>
            <li><Note icon="flag">{t("The Lab Manager decides the final priority. Your request is kept beside it.")}</Note></li>
            <li><Note icon="usb">{t("You sign once with your DSC in step 3. One signature covers the case and all its items.")}</Note></li>
          </ul>
        </Card>
      </div>
    </div>
  );
}

const DOTS = ["1", "2", "3", "4", "5", "6", "7", "8", "9"];
export type Lock = { kind: "pin" | "password" | "pattern"; value: string };
const NO_LOCK: Lock = { kind: "pin", value: "" };

/** The device's lock, not the DSC PIN. What is typed stays hidden. */
export function LockField({ held, lock, set, error }: { held: boolean; lock: Lock; set: (l: Lock) => void; error?: string }) {
  return (
    <div className="lock">
      <h3>{t("Device lock PIN or pattern, if known")}</h3>
      {held && <strong className="held"><Icon name="lock" size={16} />{t("Held, hidden")}</strong>}
      <Choice legend={t("Kind of lock")} name="lock-kind" value={lock.kind} onChange={(kind) => set({ kind, value: "" })}
        options={[["pin", "PIN"], ["password", "Password"], ["pattern", "Pattern"]]} />
      {lock.kind === "pattern" && (
        <div className="pattern" role="group" aria-label={t("Draw the pattern dot by dot")}>
          {DOTS.map((d) => (
            <button type="button" key={d} aria-label={t("Dot {n}", { n: d })} aria-pressed={lock.value.includes(d)} onClick={(ev) => {
              markTyped(ev.currentTarget);
              if (!lock.value.includes(d)) set({ ...lock, value: lock.value + d });
            }} />
          ))}
          <p className="sub" role="status">{t("{n} dots entered", { n: lock.value.length })}</p>
          <button type="button" className="link" onClick={() => set({ ...lock, value: "" })}>{t("Clear")}</button>
        </div>
      )}
      {lock.kind !== "pattern" && (
        <label className="field">
          {lock.kind === "pin" ? t("Device lock PIN") : t("Device lock password")}
          <input type="password" autoComplete="off" value={lock.value} onChange={(ev) => set({ ...lock, value: ev.target.value })} />
        </label>
      )}
      <FieldError message={error} />
      <p className="sub">{t("Only the analyst assigned to this item can reveal it. Each reveal is signed and recorded.")}</p>
    </div>
  );
}

/** Receipt compares an uploaded file with the one fingerprint registered for its item (FR-WF-05). */
export const uploadProblems = (item: ItemForm, docs: Doc[]) =>
  item.type === "digital_files" && !docs.some((d) => d.kind === "other" && d.mark === item.mark) ? [t("Attach the uploaded file.")] : [];

/** The server takes a file once in a case, and reads its name as a text of the record. Shown where files are attached. */
export const fileProblems = (docs: Doc[]) => [...new Set(docs.flatMap((d) => [
  ...(docs.some((o) => o !== d && o.sha256 === d.sha256) ? [t("The file {name} is attached in two places. Remove it from one of them.", { name: d.name })] : []),
  ...(textProblem(d.name) ? [t("The name of the file {name} cannot be recorded. Give the file another name and attach it again.", { name: d.name })] : []),
]))];

/** One uploaded file for each item: a new one takes the place of the earlier one. */
export const withUpload = (docs: Doc[], file: Doc) => [...docs.filter((d) => !(d.kind === "other" && d.mark === file.mark)), file];

/** The item in the form, the lock typed for it and the files it had when it was opened. */
export interface OpenItem {
  item: ItemForm;
  lock: Lock;
  filed: Doc[];
}

const filesOfItem = (docs: Doc[], mark: string) => docs.filter((d) => d.mark === mark);

/** The list with this item in its place, in the order of the marks. */
const placed = (items: ItemForm[], item: ItemForm) =>
  [...items.filter((i) => i.mark !== item.mark), item].sort((a, b) => a.mark.length - b.mark.length || a.mark.localeCompare(b.mark));

/** The items as the draft keeps them: with the open form, finished or not, when it holds something. */
export function withOpenItem(items: ItemForm[], open: ItemForm | null, docs: Doc[], lock: Lock): ItemForm[] {
  if (!open) return items;
  const empty = lock.value === "" && filesOfItem(docs, open.mark).length === 0 && JSON.stringify(open) === JSON.stringify(newItem(open.type, open.mark));
  return empty ? items : placed(items, open);
}

/**
 * What happens to the attached files when the open item is dropped for another one: null when the officer keeps it.
 * The files and certificates of its mark go with what is dropped, so a mark never carries a file to another item.
 */
export function leaveItem({ item, lock, filed }: OpenItem, items: ItemForm[], docs: Doc[], ask: (question: string) => boolean): Doc[] | null {
  const saved = items.find((i) => i.mark === item.mark);
  const changed =
    lock.value !== "" ||
    JSON.stringify(item) !== JSON.stringify(saved ?? newItem(item.type, item.mark)) ||
    JSON.stringify(filesOfItem(docs, item.mark)) !== JSON.stringify(filed);
  const question = saved
    ? t("Discard the changes to item {mark} that are not saved?", { mark: item.mark })
    : t("Item {mark} is not saved. Discard what is typed in it and the files attached to it?", { mark: item.mark });
  if (changed && !ask(question)) return null;
  return changed ? [...docs.filter((d) => d.mark !== item.mark), ...filed] : docs;
}

export function ItemEditor({ item, lock, partA, uploaded = [], set, setLock, addPartA, addUpload, removeDoc, onSave, problems, lockError }: {
  removeDoc?: (d: Doc) => void;
  lockError?: string;
  item: ItemForm;
  lock: Lock;
  partA: Doc[];
  uploaded?: Doc[];
  addUpload?: (f: Attached) => void;
  set: (patch: Partial<ItemForm>) => void;
  setLock: (l: Lock) => void;
  addPartA: (f: Attached) => void;
  onSave: () => void;
  problems: string[];
}) {
  // A wrong value has its message when the field is left; after "Save item" the missing ones have theirs too.
  const { left, onBlur } = useLeft();
  const wrong = itemFieldProblems(item);
  const errors = problems.length ? wrong : atLeft(wrong, item as unknown as Record<keyof ItemForm, unknown>, left);
  const field = (key: "make" | "model" | "colour" | "serial_no" | "imei" | "mac" | "uin" | "cloud_id" | "iccid" | "seal_no" | "seized_by" | "seized_at" | "seized_place" | "battery" | "damage") => ({
    value: item[key],
    set: (v: string) => set({ [key]: v }),
    error: errors[key],
    "data-field": key,
  });
  const name = typeName(item.type);
  const out = (d: Doc) => removeDoc && <> <RemoveFile name={d.name} onRemove={() => removeDoc(d)} /></>;
  const submit = (ev: FormEvent) => {
    ev.preventDefault();
    onSave();
  };
  return (
    <Card title={t("Item {mark} · {description}", { mark: item.mark, description: name })} note={t("Editing")}>
      <Problems list={problems} />
      <form className="two-halves" onSubmit={submit} onBlur={onBlur} noValidate>
        <div>
          <h3>{t("Device details, for the court certificate")}</h3>
          <div className="form">
            <Field label={t("Make")} {...field("make")} required={isDevice(item.type)} />
            <Field label={t("Model")} {...field("model")} required={isDevice(item.type)} />
            <Field label={t("Colour")} {...field("colour")} />
            <Field label={t("Serial number")} {...field("serial_no")} className="mono" />
            {item.type === "mobile" && <Field label="IMEI" {...field("imei")} inputMode="numeric" className="mono" />}
            {item.type === "computer" && <Field label={t("MAC address")} {...field("mac")} className="mono" />}
            {item.type === "drone" && <Field label="UIN" {...field("uin")} className="mono" />}
            {item.type === "sim" && <Field label="ICCID" {...field("iccid")} className="mono" />}
            {item.type === "online_account" && <Field label={t("Account ID")} {...field("cloud_id")} />}
          </div>
          <h3>{t("Seizure")}</h3>
          <div className="form">
            <Field label={t("Seal number")} {...field("seal_no")} required className="mono" />
            <Field label={t("Seized by")} {...field("seized_by")} required />
            <Field label={t("Seized on (IST)")} {...field("seized_at")} type="datetime-local" required />
            <Field label={t("Place")} {...field("seized_place")} required />
          </div>
          {item.type === "digital_files" && addUpload && (
            <>
              <h3 className="must">{t("The uploaded file")}</h3>
              {uploaded.map((d) => <p className="sub" key={d.sha256}>{d.name} · {fileSize(d.size)} · SHA-256 <Hash value={d.sha256} />{out(d)}</p>)}
              <PickFile label={t("Attach the uploaded file")} onPicked={addUpload} />
              <p className="sub">{t("The analyst checks the file against this fingerprint when receiving it.")}</p>
            </>
          )}
          <h3 className="must">{t("Photographs")}</h3>
          <ul>
            {item.photographs.map((p) => (
              <li className="row" key={p.sha256}>
                <Icon name="image" />
                <span className="grow">{p.name} · {fileSize(p.size)} · SHA-256 <Hash value={p.sha256} /></span>
                <RemoveFile name={p.name} onRemove={() => set({ photographs: item.photographs.filter((o) => o.sha256 !== p.sha256) })} />
              </li>
            ))}
          </ul>
          <PickFile label={t("Attach photograph")} onPicked={(f) => set({ photographs: [...item.photographs.filter((p) => p.sha256 !== f.sha256), f] })} />
          <FieldError message={errors.photographs} />
          <h3>{t("Part A certificate from the source, if any")}</h3>
          {partA.map((d) => <p className="sub" key={d.sha256}>{d.name} · SHA-256 <Hash value={d.sha256} />{out(d)}</p>)}
          <PickFile label={t("Attach Part A certificate")} onPicked={addPartA} />
        </div>
        <div>
          <h3>{t("Condition at seizure")}</h3>
          <div className="form">
            <div className="field">
              <Choice required legend={t("Power")} name="power" value={item.power} onChange={(v) => set({ power: v })} options={POWER} />
              <FieldError message={errors.power} />
            </div>
            <div className="field">
              <Choice required legend={t("Flight mode or shielded bag")} name="isolation" value={item.isolation} onChange={(v) => set({ isolation: v })}
                options={ISOLATION} />
              <FieldError message={errors.isolation} />
            </div>
            <Field label={t("Battery level (%)")} {...field("battery")} inputMode="numeric" />
            <Field label={t("Visible damage")} {...field("damage")} />
            {item.type === "mobile" && (
              <>
                <Choice legend={t("SIM card present")} name="sim" value={item.sim_present} onChange={(v) => set({ sim_present: v })} options={YES_NO} />
                <Choice legend={t("Memory card present")} name="card" value={item.card_present} onChange={(v) => set({ card_present: v })} options={YES_NO} />
              </>
            )}
          </div>
          <LockField held={item.lock_held} lock={lock} set={setLock} error={lockError} />
          <button className="btn primary wide">{t("Save item")}</button>
        </div>
      </form>
    </Card>
  );
}

export function ItemsTable({ items, docs, onEdit, onRemove }: {
  items: ItemForm[];
  docs: Doc[];
  onEdit: (i: ItemForm) => void;
  /** Only where the form is still being filled in. */
  onRemove?: (i: ItemForm) => void;
}) {
  return (
    <Card title={t("Items in this case")} note={`${items.length} ${items.length === 1 ? "item" : "items"}`}>
      <Table
        label={t("Items in this case")}
        empty={t("No item is added yet. Choose a type above.")}
        rows={items}
        rowKey={(i) => i.mark}
        columns={[
          { head: t("Mark"), cell: (i) => <button type="button" className="link" aria-label={t("Edit item {mark}", { mark: i.mark })} onClick={() => onEdit(i)}>{i.mark}</button> },
          { head: t("Item"), cell: (i) => <strong>{[typeName(i.type), i.make, i.model].filter(Boolean).join(" ")}</strong> },
          { head: t("Identification"), cell: (i) => <span className="mono">{identification(i)}</span> },
          { head: t("Seal number"), cell: (i) => <span className="mono">{i.seal_no}</span> },
          { head: t("Lock"), cell: (i) => (i.lock_held ? t("Held, hidden") : "—") },
          { head: t("Part A certificate from the source"), cell: (i) => (docs.some((d) => d.kind === "source_part_a" && d.mark === i.mark) ? <Status kind="done" label={t("Attached")} /> : "—") },
          { head: t("Status"), cell: () => <Status kind="waiting" label={t("To be deposited")} /> },
          ...(onRemove ? [{ head: t("Remove"), cell: (i: ItemForm) => <button type="button" className="link" aria-label={t("Remove item {mark}", { mark: i.mark })} onClick={() => onRemove(i)}>{t("Remove")}</button> }] : []),
        ]}
      />
    </Card>
  );
}

const given = (...parts: string[]) => parts.filter(Boolean).join(". ");
const written = (rows: [string, string][]) => rows.filter(([, v]) => v !== "");

/** The case details that have a value, each with its name, in the words of the form. */
export function detailRows(details: DetailsForm, officer = ""): [string, string][] {
  const dated = (no: string, date: string) => [no && t("No. {n}", { n: no }), date && t("dated {date}", { date: formatDate(date) })].filter(Boolean).join(", ");
  return written([
    [t("Case reference"), details.case_ref], [t("Date registered"), formatDate(details.registered_on)], [t("Unit"), details.unit], [t("Investigating Officer"), officer],
    [t("Nature of offence"), details.offence], [t("Examination required"), details.exam_required],
    [t("Priority requested"), given(chosen(PRIORITIES, details.priority_requested), details.priority_reason)],
    [t("FIR"), dated(details.fir_no, details.fir_date)], [t("General Diary"), dated(details.gd_no, details.gd_date)], [t("Court order"), dated(details.order_no, details.order_date)],
    [t("Police station"), details.police_station], [t("Sections of law"), details.sections], [t("Forwarding court"), details.court],
    [t("Legal due date"), given(formatDate(details.due_date), details.due_reason)], [t("Pending before 1 July 2024"), chosen(YES_NO, details.pending)],
  ]);
}

/** Everything of one item that is signed. Photographs are listed apart, with their fingerprints. */
export function itemRows(i: ItemForm): [string, string][] {
  return written([
    [t("Kind of item"), typeName(i.type)], [t("Make"), i.make], [t("Model"), i.model], [t("Colour"), i.colour],
    [t("Serial number"), i.serial_no], ["IMEI", i.imei], [t("MAC address"), i.mac], ["UIN", i.uin], ["ICCID", i.iccid], [t("Account ID"), i.cloud_id],
    [t("Seal number"), i.seal_no], [t("Seized by"), i.seized_by], [t("Seized on (IST)"), i.seized_at && formatDateTime(`${i.seized_at}:00+05:30`)], [t("Place"), i.seized_place],
    [t("Power"), chosen(POWER, i.power)], [t("Flight mode or shielded bag"), chosen(ISOLATION, i.isolation)], [t("Battery level"), i.battery && `${i.battery}%`],
    [t("Visible damage"), i.damage], [t("SIM card present"), chosen(YES_NO, i.sim_present)], [t("Memory card present"), chosen(YES_NO, i.card_present)],
    [t("Device lock"), i.lock_held ? t("Held, hidden") : t("Not given")],
  ]);
}

function Pairs({ rows }: { rows: [string, string][] }) {
  return (
    <dl className="pairs">
      {rows.map(([name, value]) => (
        <div className="pair" key={name}>
          <dt>{name}</dt>
          <dd>{value}</dd>
        </div>
      ))}
    </dl>
  );
}

/** The files of the earlier form that are not attached yet, each to be attached again or left out. */
export function AttachAgain({ files, onLeaveOut }: { files: Again[]; onLeaveOut: (sha256: string) => void }) {
  if (files.length === 0) return null;
  return (
    <Card title={t("Attach these files again")} note={t("Or leave a file out")}>
      <p className="sub">{t("Choose each file again, so that you sign only files that you have.")}</p>
      <ul>
        {files.map((f) => (
          <li className="row" key={`${f.what} ${f.sha256}`}>
            <span className="tile-icon"><Icon name="file" /></span>
            <span className="grow">{f.what}{f.name && `: ${f.name}`}<span className="sub">SHA-256 <Hash value={f.sha256} /></span></span>
            <button type="button" className="link" aria-label={t("Leave out {what} {name}", { what: f.what, name: f.name })} onClick={() => onLeaveOut(f.sha256)}>{t("Leave out")}</button>
          </li>
        ))}
      </ul>
    </Card>
  );
}

/** A draft is kept only until the case is signed: the server drops it then. */
export function SaveDraft({ signed, act, resetKey }: { signed: boolean; act: () => Promise<Outcome>; resetKey: string }) {
  return signed ? null : <ActionButton act={act} resetKey={resetKey}>{t("Save draft")}</ActionButton>;
}

/** Step 3: what the officer signs. The signing program shows the same content before it signs it. */
export function Review({ details, items, docs, officer, onEdit, action, blocked, onSigned, draft }: {
  onSigned?: () => void;
  /** The saved draft that the signature is made from, if one is. */
  draft?: SignedDraft;
  details: DetailsForm; items: ItemForm[]; docs: Doc[]; officer: string; onEdit: (i: ItemForm) => void;
  action?: Start["action"];
  /** Whether something is still missing, so that the form cannot be signed yet. */
  blocked?: boolean;
}) {
  return (
    <div className="stack">
      <Card title={t("Check before you sign")}>
        <Pairs rows={detailRows(details, officer)} />
      </Card>
      <Card title={t("Documents")}>
        {docs.length === 0 && <p className="empty">{t("No document is attached.")}</p>}
        <ul>
          {docs.map((d) => (
            <li className="row" key={`${d.mark ?? ""} ${d.sha256}`}>
              <span className="tile-icon"><Icon name="file" /></span>
              <span className="grow">{documentName(d)}: {d.name}<span className="sub">SHA-256 <Hash value={d.sha256} /></span></span>
            </li>
          ))}
        </ul>
      </Card>
      <ItemsTable items={items} docs={docs} onEdit={onEdit} />
      {items.map((i) => (
        <Card key={i.mark} title={t("Item {mark} as signed", { mark: i.mark })}>
          <Pairs rows={itemRows(i)} />
          <ul>
            {i.photographs.map((p) => <li className="sub" key={p.sha256}>{t("Photograph: {name}", { name: p.name })} · SHA-256 <Hash value={p.sha256} /></li>)}
          </ul>
        </Card>
      ))}
      <section className="card pad">
        <Note icon="usb">{t("One signature covers the case and all its items.")}</Note>
        {blocked && <p className="field-error">{t("Complete the items and attach or leave out each earlier file before you sign.")}</p>}
        <SignButton wide disabled={blocked} onDone={onSigned} actions={[{ ...registration(details, items, docs, action), draft }]} />
      </section>
    </div>
  );
}

function Kinds({ chosen, onChoose }: { chosen?: ItemType; onChoose: (type: ItemType) => void }) {
  const box = useRef<HTMLDivElement>(null);
  useSlidingHighlight(box, chosen ?? "");
  return (
    <div className="tiles" ref={box}>
      <span className="highlight" aria-hidden="true" />
      {ITEM_TYPES.map(([type, name, icon]) => (
        <button type="button" key={type} className={chosen === type ? "tile on" : "tile"} aria-pressed={chosen === type} onClick={() => onChoose(type)}>
          <Icon name={icon} size={20} />
          {t(name)}
        </button>
      ))}
    </div>
  );
}

/** Whether the form holds anything that is lost when it is closed without saving. */
export const isTyped = (details: DetailsForm, docs: Doc[], items: ItemForm[], editing: ItemForm | null) =>
  docs.length > 0 || items.length > 0 || editing !== null || Object.values(details).some((v) => v !== "");
let typed = false;
/** For the message when the sign-in ends while New case is open. */
export const newCaseTyped = () => typed;

export function NewCaseScreen({ me, start }: { me: Me; start?: Start }) {
  const [{ step, way }, setAt] = useState<{ step: 1 | 2 | 3; way?: string }>({ step: 1 });
  const setStep = (next: 1 | 2 | 3) => setAt((a) => (a.step === next ? a : { step: next, way: next > a.step ? "step-next" : "step-back" }));
  const [details, setDetails] = useState(start?.details ?? EMPTY_DETAILS);
  const [docs, setDocs] = useState<Doc[]>(start?.docs ?? []);
  const [items, setItems] = useState<ItemForm[]>(start?.items ?? []);
  const [leftOut, setLeftOut] = useState<string[]>([]);
  const [editing, setEditing] = useState<ItemForm | null>(null);
  const [lock, setLock] = useState<Lock>(NO_LOCK);
  // The files of the open item as they were when it was opened, and how many times an item was opened: each
  // opening is a new form, so a file still being read for the one before never lands in this one.
  const [opened, setOpened] = useState<{ n: number; filed: Doc[] }>({ n: 0, filed: [] });
  const [problems, setProblems] = useState<string[]>([]);
  // Set by "Next": the messages at the fields then follow what is typed.
  const [checked, setChecked] = useState(false);
  const [draftId, setDraftId] = useState(start?.draftId ?? "");
  // What an opened draft or a returned case still asks for. Removing an item shortens both.
  const [stillAsked, setAsked] = useState(start?.again ?? []);
  const [locks, setLocks] = useState(start?.locksToType ?? []);
  // The name of the lock secret that the server holds for what this form says of each item.
  const [lockIds, setLockIds] = useState(start?.lockIds ?? {});
  const [savedAt, setSavedAt] = useState("");
  // The case is in the record: nothing of this form is saved or changed any more.
  const [signed, setSigned] = useState(false);
  const [saveError, setSaveError] = useState<{ title: string; text: string } | null>(null);

  useEffect(() => {
    typed = !signed && isTyped(details, docs, items, editing);
    return () => {
      typed = false;
    };
  }, [signed, details, docs, items, editing]);

  const addDoc = (d: Doc) => setDocs((all) => [...all.filter((o) => !(o.sha256 === d.sha256 && o.mark === d.mark)), d]);

  const store = async (list: ItemForm[]) => {
    const body = draftBody(details, list, docs);
    const id = draftId || (await createDraft(body)).id;
    if (draftId) await saveDraft(id, body);
    setDraftId(id);
    setSavedAt(formatDateTime(new Date().toISOString()).slice(12, 17));
    return id;
  };
  // The name of the stored secret goes with the signature: without it the server takes the lock for another form's.
  const keepLock = async (id: string, mark: string) => {
    const ref = await saveLock(id, mark, lock.kind, lock.value);
    setLockIds((all) => ({ ...all, [mark]: ref }));
  };
  const draftItems = withOpenItem(items, editing, docs, lock);
  const save = async (): Promise<Outcome> => {
    try {
      // A typed lock of the open item goes to the draft as with "Save item".
      const item = editing && lock.value ? { ...editing, lock_held: true } : editing;
      const id = await store(withOpenItem(items, item, docs, lock));
      if (item && lock.value) {
        await keepLock(id, item.mark);
        setEditing(item);
        setLock(NO_LOCK);
      }
    } catch (e) {
      return { ok: false, message: `${t("The draft was not saved.")} ${failureText(e)}` };
    }
    markSaved();
    return { ok: true, message: "" };
  };

  const saveItem = async () => {
    if (!editing) return;
    const found = [...itemProblems(editing), ...uploadProblems(editing, docs)];
    setProblems(found);
    if (found.length) return;
    const item = { ...editing, lock_held: editing.lock_held || lock.value !== "" };
    const list = placed(items, item);
    setSaveError(null);
    try {
      // The lock secret is only kept by the server, so the draft must be saved with it.
      if (lock.value) await keepLock(await store(list), item.mark);
    } catch (e) {
      setSaveError({ title: t("The item was not saved"), text: failureText(e) });
      return;
    }
    setItems(list);
    setEditing(null);
    setLock(NO_LOCK);
  };

  const remove = async ({ mark }: ItemForm) => {
    if (!window.confirm(t("Remove item {mark} and the files attached to it?", { mark }))) return;
    const next = removeItem({ items, docs, again: stillAsked }, mark);
    setSaveError(null);
    // The server forgets the lock secret of a removed item when the draft is saved without it, and the mark can then
    // be given to another item. So the draft is saved first.
    try {
      if (draftId) await saveDraft(draftId, draftBody(details, withOpenItem(next.items, editing?.mark === mark ? null : editing, next.docs, lock), next.docs));
    } catch (e) {
      setSaveError({ title: t("Item {mark} was not removed", { mark }), text: failureText(e) });
      return;
    }
    setItems(next.items);
    setDocs(next.docs);
    setAsked(next.again);
    setLocks((all) => all.filter((m) => m !== mark));
    if (editing?.mark === mark) {
      setEditing(null);
      setLock(NO_LOCK);
    }
  };

  const removeDoc = (d: Doc) => setDocs((all) => all.filter((o) => o !== d));
  const files = start ? stillToAttach(stillAsked, docs, items, leftOut) : [];
  const wrong = start ? items.flatMap((i) => incomplete(i, docs, locks).map((problem) => t("Item {mark}: {label}", { mark: i.mark, label: problem }))) : [];
  const resent = start?.action === "case.resubmitted";
  const again = <AttachAgain files={files} onLeaveOut={(sha) => setLeftOut((all) => [...all, sha])} />;
  // What the form holds now, and what the server refused of it. A change takes the refusal away.
  const formKey = JSON.stringify(draftBody(details, draftItems, docs));
  const latest = useRef(formKey);
  latest.current = formKey;
  // Counts Back and an opened item: the answer to an earlier Next then moves the page no more.
  const moves = useRef(0);
  const [refused, setRefused] = useState({ key: "", field: "", text: "" });
  const [asking, setAsking] = useState(false);
  const refusal = refused.key === formKey ? refused : undefined;
  /** The page's own rules may miss something, so the server judges the form by the rules of the signature before it goes on. */
  const goOn = async (to: 2 | 3) => {
    const { items: listed, ...rest } = draftBody(details, items, docs);
    const from = moves.current;
    setAsking(true);
    try {
      await checkForm({ ...rest, ...(to === 3 && { items: listed }), again: resent });
      if (latest.current === formKey && moves.current === from) setStep(to);
    } catch (e) {
      setRefused({ key: formKey, field: asApiError(e).code === "case_exists" ? "case_ref" : "", text: failureText(e) });
    } finally {
      setAsking(false);
    }
  };
  const { left, onBlur } = useLeft();
  const detailsWrong = detailsFieldProblems(details);
  const errors = { ...(checked ? detailsWrong : atLeft(detailsWrong, { ...details }, left)), ...(refusal?.field && { [refusal.field]: refusal.text }) };
  const refusedElsewhere = refusal && !refusal.field ? [refusal.text] : [];
  const filesWrong = fileProblems(docs);
  const next = () => {
    setChecked(true);
    if (detailsProblems(details).length === 0 && filesWrong.length === 0) {
      setProblems([]);
      return goOn(2);
    }
  };
  const edit = async (item: ItemForm) => {
    if (signed) return;
    moves.current++;
    setStep(2);
    // The same item stays open, with what is typed in it.
    if (editing && editing.mark === item.mark && editing.type === item.type) return;
    let kept = docs;
    if (editing) {
      const after = leaveItem({ item: editing, lock, filed: opened.filed }, items, docs, window.confirm.bind(window));
      if (!after) return;
      // The draft may hold what is dropped, so it is saved without it first.
      setSaveError(null);
      try {
        if (draftId) await saveDraft(draftId, draftBody(details, items, after));
      } catch (e) {
        setSaveError({ title: t("Item {mark} is still open", { mark: editing.mark }), text: failureText(e) });
        return;
      }
      kept = after;
      setDocs(kept);
    }
    setOpened(({ n }) => ({ n: n + 1, filed: filesOfItem(kept, item.mark) }));
    setEditing(item);
    setLock(NO_LOCK);
    setProblems([]);
  };

  return (
    // One form over three steps: it is signed or saved as a whole, so it counts as one for leaving (C12).
    <div data-unit className="whole">
      <PageHead title={step === 1 ? t("Case details") : step === 2 ? t("Evidence items") : t("Review and sign")}>
        {savedAt && !signed && <span>{t("Draft saved {time}", { time: savedAt })}</span>}
        <SaveDraft signed={signed} act={save} resetKey={formKey} />
        {step === 1 ? (
          <button type="button" className="btn primary" disabled={asking} onClick={next}>{t("Next: evidence items")}</button>
        ) : !signed && (
          <button type="button" className="btn" onClick={() => { moves.current++; setStep(step === 3 ? 2 : 1); setProblems([]); }}>{t("Back")}</button>
        )}
        {step === 2 && (
          <button type="button" className="btn primary" disabled={asking || items.length === 0 || editing !== null || filesWrong.length > 0} onClick={() => goOn(3)}>{t("Next: review and sign")}</button>
        )}
      </PageHead>
      {resent && (start.returned.length > 0) && (
        <Banner icon="warning" title={t("The laboratory returned this case")}>
          {start.returned.map((r) => (r.mark ? t("Item {mark}: {label}", { mark: r.mark, label: r.reason }) : r.reason)).join(" ")}
        </Banner>
      )}
      <Stepper step={step} />
      {step < 3 && <p className="sub">{t("Fields marked * are mandatory.")}</p>}
      <div key={step} className={way}>
      {step === 1 && (
        <>
          <Problems list={[...((checked || refusal?.field) && Object.keys(errors).length > 0 ? [t("Correct the fields marked below.")] : []), ...filesWrong, ...refusedElsewhere]} />
          <div className="stack">
            {again}
            <CaseDetails form={details} set={(p) => setDetails((d) => ({ ...d, ...p }))} officer={me.name ?? me.user_id} docs={docs} addDoc={addDoc} removeDoc={removeDoc} errors={errors} fixedRef={resent} onBlur={onBlur} />
          </div>
        </>
      )}
      {step === 2 && (
        <div className="stack">
          <Card title={t("Add an item")} note={t("Choose the type")}>
            <Kinds chosen={editing?.type} onChoose={(type) => edit(newItem(type, nextMark(items.map((i) => i.mark))))} />
          </Card>
          {again}
          <Problems list={[...filesWrong, ...(editing ? [] : wrong), ...refusedElsewhere]} />
          <ItemsTable items={items} docs={docs} onEdit={edit} onRemove={signed ? undefined : remove} />
          {saveError && <Banner icon="warning" title={saveError.title}>{saveError.text}</Banner>}
          {editing && (
            <ItemEditor
              key={opened.n}
              item={editing}
              lock={lock}
              partA={docs.filter((d) => d.kind === "source_part_a" && d.mark === editing.mark)}
              uploaded={docs.filter((d) => d.kind === "other" && d.mark === editing.mark)}
              addUpload={(f) => setDocs((all) => withUpload(all, { ...f, kind: "other", mark: editing.mark }))}
              set={(p) => setEditing((i) => i && { ...i, ...p })}
              setLock={setLock}
              addPartA={(f) => addDoc({ ...f, kind: "source_part_a", mark: editing.mark })}
              removeDoc={removeDoc}
              onSave={saveItem}
              problems={problems}
              lockError={locks.includes(editing.mark) && !editing.lock_held && !lock.value ? t("Type the device lock PIN or pattern again.") : undefined}
            />
          )}
        </div>
      )}
      {step === 3 && (
        <Review details={details} items={items} docs={docs} officer={me.name ?? me.user_id} onEdit={edit} action={start?.action}
          blocked={files.length > 0 || wrong.length > 0} onSigned={() => setSigned(true)} draft={{ id: draftId, locks: lockIds }} />
      )}
      </div>
    </div>
  );
}

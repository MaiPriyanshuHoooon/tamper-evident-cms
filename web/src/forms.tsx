// Shared parts of the action screens (F5.3): messages at the fields, the
// condition of an item, and the Sign button of a form that is not complete yet.
import { caseStatus, Status } from "./status";
import { t } from "./text";
import type { ComponentProps, MouseEvent, ReactNode } from "react";
import type { DueDate, Priority } from "./api";
import { fileSize, PickFile, RemoveFile } from "./files";
import { formatDate } from "./format";
import { Field, FieldError } from "./intake";
import type { Answer, ConditionForm, ItemType } from "./intakeData";
import { href, type PageId } from "./nav";
import { SignButton, type Signable } from "./sign";
import { Banner, Card, Choice, Hash, PageHead, Table, type Column } from "./ui";

/** A message for each field that is not right, by a name of the field. */
export type Errors = Record<string, string>;

export const PRIORITY: Record<Priority, string> = { critical: "Critical", urgent: "Urgent", routine: "Routine" };
export const print = (sha256: string) => ({ alg: "SHA-256", sha256 });
/** Leaves out empty texts: the server refuses an empty optional value. */
export const given = (o: Record<string, string>) =>
  Object.fromEntries(Object.entries(o).map(([k, v]) => [k, v.trim()]).filter(([, v]) => v !== ""));

export const YES_NO: [Answer, string][] = [["yes", "Yes"], ["no", "No"]];

export function Area({ label, value, set, error, rows = 2, optional }: { optional?: boolean; label: string; value: string; set: (v: string) => void; error?: string; rows?: number }) {
  return (
    <label className={optional ? "field wide" : "field wide must"}>
      {label}
      <textarea rows={rows} required={!optional} value={value} onChange={(ev) => set(ev.target.value)} aria-invalid={error ? true : undefined} />
      <FieldError message={error} />
    </label>
  );
}

export function Pickone<V extends string>({ legend, name, options, value, set, error }: {
  legend: string;
  name: string;
  options: [V, string][];
  value: V | "";
  set: (v: V) => void;
  error?: string;
}) {
  return (
    <div className="field">
      <Choice required legend={legend} name={name} options={options} value={value} onChange={set} />
      <FieldError message={error} />
    </div>
  );
}

/** Takes the officer to the first field that has a message. */
function showFirst(ev: MouseEvent<HTMLButtonElement>) {
  const scope = ev.currentTarget.closest("[data-form]") ?? document;
  requestAnimationFrame(() => {
    const message = scope.querySelector(".field-error");
    const field = message?.closest(".field, .pick-field");
    field?.querySelector<HTMLElement>("input, textarea, select, button")?.focus();
    message?.scrollIntoView({ block: "center" });
  });
}

/** While something is missing, the button shows the messages. When nothing is, it signs. */
export function SignForm({ errors, actions, onShow, onDone }: { errors: Errors; actions: () => Signable[]; onShow: () => void; onDone?: (message: string) => void }) {
  if (Object.keys(errors).length === 0) return <SignButton actions={actions()} onDone={onDone} />;
  return (
    <span className="action">
      <button type="button" className="btn primary" onClick={(ev) => { onShow(); showFirst(ev); }}>{t("Sign")}</button>
      <span className="sub">{t("Complete the form to sign.")}</span>
    </span>
  );
}

export function FilePick({ label, files, onPicked, onRemove, error, read }: {
  label: string;
  files: { name: string; size: number; sha256: string }[];
  onPicked: (f: { name: string; size: number; sha256: string }) => void;
  onRemove: (sha256: string) => void;
  error?: string;
  read?: ComponentProps<typeof PickFile>["read"];
}) {
  return (
    <div className="pick-field wide must">
      <ul>
        {files.map((f) => (
          <li className="sub" key={f.sha256}>
            {f.name}{f.size > 0 && ` · ${fileSize(f.size)}`} · SHA-256 <Hash value={f.sha256} /> <RemoveFile name={f.name} onRemove={() => onRemove(f.sha256)} />
          </li>
        ))}
      </ul>
      <PickFile label={label} read={read} onPicked={onPicked} />
      <FieldError message={error} />
    </div>
  );
}

export function conditionErrors(c: ConditionForm, at: string, errors: Errors) {
  if (!c.power) errors[`${at}.power`] = t("Say whether the item was on or off.");
  if (!c.isolation) errors[`${at}.isolation`] = t("Say how the item was isolated.");
  if (c.battery && !/^(100|[1-9]?[0-9])$/.test(c.battery)) errors[`${at}.battery`] = t("Battery level is a whole number from 0 to 100.");
  if (c.photographs.length === 0) errors[`${at}.photographs`] = t("Attach at least one photograph.");
}

export function ConditionFields({ value, set, errors, at, type, mark }: {
  value: ConditionForm;
  set: (c: ConditionForm) => void;
  errors: Errors;
  at: string;
  type: ItemType;
  mark: string;
}) {
  const change = (patch: Partial<ConditionForm>) => set({ ...value, ...patch });
  const error = (key: string) => errors[`${at}.${key}`];
  return (
    <div className="form">
      <Pickone legend={t("Power")} name={`${at}-power`} value={value.power} set={(power) => change({ power })} error={error("power")}
        options={[["on", "On"], ["off", "Off"], ["not_applicable", "Not applicable"]]} />
      <Pickone legend={t("Flight mode or shielded bag")} name={`${at}-isolation`} value={value.isolation} set={(isolation) => change({ isolation })} error={error("isolation")}
        options={[["flight_mode", "Flight mode"], ["shielded_bag", "Shielded bag"], ["none", "None"], ["not_applicable", "Not applicable"]]} />
      <Field label={t("Battery level (%)")} value={value.battery} set={(battery) => change({ battery })} inputMode="numeric" error={error("battery")} />
      <Field label={t("Visible damage")} value={value.damage} set={(damage) => change({ damage })} />
      {type === "mobile" && (
        <>
          <Choice legend={t("SIM card present")} name={`${at}-sim`} value={value.sim_present} onChange={(sim_present) => change({ sim_present })} options={YES_NO} />
          <Choice legend={t("Memory card present")} name={`${at}-card`} value={value.card_present} onChange={(card_present) => change({ card_present })} options={YES_NO} />
        </>
      )}
      <FilePick label={t("Attach photograph of item {mark}", { mark })} files={value.photographs} error={error("photographs")}
        onPicked={(f) => change({ photographs: [...value.photographs.filter((p) => p.sha256 !== f.sha256), f] })}
        onRemove={(sha256) => change({ photographs: value.photographs.filter((p) => p.sha256 !== sha256) })} />
    </div>
  );
}

/** The legal due date of a case in a queue, with the word "Overdue" when it has passed (FR-CASE-05). */
export const dueCell = (c: DueDate) => <>{c.due_date ? formatDate(c.due_date) : "—"}{c.overdue && <span className="sub">{t("Overdue")}</span>}</>;
export const dueColumn = <T extends DueDate>(): Column<T> => ({ head: t("Legal due date"), cell: dueCell });

/** The title of a case in a list; a case on hold says so beside it. */
export const heldTitle = (r: { title: string; on_hold?: boolean }) => <><strong>{r.title}</strong>{r.on_hold && <>{" "}<Status {...caseStatus("", true)} /></>}</>;

/** A menu page that lists the cases waiting for this officer, each with a link to its own page. */
export function CaseList<T extends { case_ref: string; title: string; on_hold?: boolean } & DueDate>({ title, page, empty, open, rows, about = "Title", columns = [], children }: {
  title: string;
  page: PageId;
  empty: string;
  /** The words of the link to the case. */
  open: (row: T) => string;
  rows: T[];
  /** The heading of the second column, which shows each row's title. */
  about?: string;
  columns?: Column<T>[];
  children?: ReactNode;
}) {
  return (
    <>
      <PageHead title={title} />
      <Card title={title}>
        <Table
          fixed
          label={title}
          empty={empty}
          rows={rows}
          rowKey={(r) => r.case_ref}
          alert={(r) => !!r.on_hold}
          columns={[
            { head: t("Case"), cell: (r) => <span className="mono">{r.case_ref}</span> },
            { head: t(about), cell: heldTitle },
            ...columns,
            dueColumn<T>(),
            { head: t("Open"), cell: (r) => <a href={href(page, r.case_ref)}>{open(r)}<span className="sr-only"> {r.case_ref}</span></a> },
          ]}
        />
      </Card>
      {children}
    </>
  );
}

/** Says that the case has no step of this page now. */
export function NothingHere({ title, children }: { title: string; children: ReactNode }) {
  return (
    <>
      <PageHead title={title} />
      <Banner icon="info" title={t("There is nothing to do here")}>{children}</Banner>
    </>
  );
}

export const HeldBanner = () => (
  <Banner icon="pause" title={t("This case is on hold")}>{t("No action can be taken until the hold is lifted.")}</Banner>
);

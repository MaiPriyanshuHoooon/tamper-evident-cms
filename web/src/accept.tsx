// Step 3 (F5.3): the Lab Manager accepts a submitted case, with the condition of
// every item on arrival and the priority, or rejects it with a reason. No mockup
// exists: a plain page from the cards of New case.
import { m, t, words } from "./i18n";
import { useState } from "react";
import type { LabManagerDashboard, Priority } from "./api";
import { Area, CaseList, ConditionFields, conditionErrors, given, HeldBanner, NothingHere, Pickone, PRIORITY, SignForm, YES_NO, type Errors } from "./forms";
import { formatDateTime } from "./format";
import { detailRows, Field } from "./intake";
import { conditionData, identification, NO_CONDITION, type Answer, type ConditionForm } from "./intakeData";
import { href } from "./nav";
import { detailsForm, itemForm, useRecord, type CaseRecord, type SignedCondition, type SignedItem } from "./record";
import { SignButton } from "./sign";
import { Card, Hash, Loaded, Note, PageHead, useLoad } from "./ui";

export interface AcceptForm {
  seals: Answer;
  documents: Answer;
  described: Answer;
  notes: string;
  handedBy: string;
  handedRank: string;
  handedId: string;
  receivedBy: string;
  receivedRank: string;
  receivedId: string;
  priority: Priority | "";
  reason: string;
  /** The condition on arrival, by item mark. */
  items: Record<string, ConditionForm>;
}

export const emptyAccept = (officer: string): AcceptForm => ({
  seals: "", documents: "", described: "", notes: "", handedBy: "", handedRank: "", handedId: "",
  receivedBy: officer, receivedRank: "", receivedId: "", priority: "", reason: "", items: {},
});

const signedItems = (r: CaseRecord): SignedItem[] => r.registration.data.items ?? [];
const arrived = (form: AcceptForm, mark: string) => form.items[mark] ?? NO_CONDITION;

export function acceptErrors(r: CaseRecord, form: AcceptForm): Errors {
  const errors: Errors = {};
  if (!form.seals) errors.seals = t("Say whether the seals were intact.");
  if (!form.documents) errors.documents = t("Say whether the documents were all present.");
  if (!form.described) errors.described = t("Say whether the items were as described.");
  if (!form.handedBy.trim()) errors.handedBy = t("Enter who handed the items over.");
  if (!form.receivedBy.trim()) errors.receivedBy = t("Enter who received the items.");
  if (!form.priority) errors.priority = t("Choose the priority.");
  for (const i of signedItems(r)) conditionErrors(arrived(form, i.mark), i.mark, errors);
  return errors;
}

export function acceptData(r: CaseRecord, form: AcceptForm) {
  return {
    checks: {
      seals_intact: form.seals === "yes", documents_present: form.documents === "yes", condition_as_described: form.described === "yes",
      ...given({ notes: form.notes }),
    },
    handed_over_by: given({ name: form.handedBy, rank: form.handedRank, id: form.handedId }),
    received_by: given({ name: form.receivedBy, rank: form.receivedRank, id: form.receivedId }),
    priority: form.priority,
    items: signedItems(r).map((i) => ({ mark: i.mark, condition_arrived: conditionData(arrived(form, i.mark)) })),
  };
}

export const rejectData = (reason: string) => (reason.trim() ? { reason: reason.trim() } : null);

/** The registration as the IO signed it, with its documents. */
export function Registered({ data }: { data: CaseRecord }) {
  const details = detailsForm(data.case_ref, data.registration.data.case);
  return (
    <Card title={t("Registration, as signed by the Investigating Officer")}>
      <dl className="pairs">
        {detailRows(details).map(([name, value]) => (
          <div className="pair" key={name}>
            <dt>{name}</dt>
            <dd>{value}</dd>
          </div>
        ))}
      </dl>
      <h3>{t("Documents")}</h3>
      <ul>
        {(data.registration.data.documents ?? []).map((d) => (
          <li className="sub" key={`${d.mark ?? ""} ${d.sha256}`}>
            {d.name}{d.mark ? ` · ${t("item {mark}", { mark: d.mark })}` : ""} · SHA-256 <Hash value={d.sha256} />
          </li>
        ))}
      </ul>
    </Card>
  );
}

const STATES: Record<string, string> = { on: m("on"), off: m("off"), not_applicable: m("not applicable"), flight_mode: m("flight mode"), shielded_bag: m("shielded bag"), none: m("none") };
const stateWords = (value: string) => (Object.hasOwn(STATES, value) ? t(STATES[value]!) : value);

/** The state of an item in one line. */
export const conditionWords = (c: SignedCondition) =>
  [t("power {state}", { state: stateWords(c.power) }), t("isolation {state}", { state: stateWords(c.isolation) }), c.battery === undefined ? "" : t("battery {n}%", { n: c.battery }),
    c.damage ? t("damage: {text}", { text: c.damage }) : "", t("{n} photograph(s)", { n: c.photographs.length })].filter(Boolean).join(", ");

function AsSeized({ data, item }: { data: CaseRecord; item: SignedItem }) {
  const i = itemForm(item);
  const c = item.condition_seized;
  const partA = data.registration.data.documents?.some((d) => d.kind === "source_part_a" && d.mark === item.mark);
  return (
    <dl className="pairs">
      <div className="pair"><dt>{t("Seal number")}</dt><dd className="mono">{item.seal_no}</dd></div>
      <div className="pair"><dt>{t("Identification")}</dt><dd className="mono">{identification(i)}</dd></div>
      <div className="pair"><dt>{t("Seized")}</dt><dd>{[formatDateTime(item.seized_at), item.seized_place, item.seized_by].join(", ")}</dd></div>
      <div className="pair">
        <dt>{t("At seizure")}</dt>
        <dd>{conditionWords(c)}</dd>
      </div>
      {item.type === "digital_files" && (
        <div className="pair"><dt>{t("Source")}</dt><dd>{t(partA ? "Part A certificate from the source: attached" : "Part A certificate from the source: not attached")}</dd></div>
      )}
    </dl>
  );
}

export function AcceptView({ data, form, set, shown, onShow }: {
  data: CaseRecord;
  form: AcceptForm;
  set: (f: AcceptForm) => void;
  shown: boolean;
  onShow: () => void;
}) {
  const errors = acceptErrors(data, form);
  const see: Errors = shown ? errors : {};
  const change = (patch: Partial<AcceptForm>) => set({ ...form, ...patch });
  const field = (key: "handedBy" | "handedRank" | "handedId" | "receivedBy" | "receivedRank" | "receivedId") => ({
    value: form[key], set: (v: string) => change({ [key]: v }), error: see[key],
  });
  const reject = rejectData(form.reason);
  return (
    <>
      <PageHead trail={t("Incoming cases › {ref}", { ref: data.case_ref })} title={t("Acceptance · Case {ref}", { ref: data.case_ref })}>
        <span>{data.title}</span>
      </PageHead>
      <div className="columns">
        <div className="stack">
          <Registered data={data} />
        </div>
        <div className="stack" data-form data-unit>
          <Card title={t("Check of the delivery")}>
            <div className="form">
              <Pickone legend={t("Are the seals intact?")} name="seals" value={form.seals} set={(seals) => change({ seals })} options={words(YES_NO)} error={see.seals} />
              <Pickone legend={t("Are all documents present?")} name="documents" value={form.documents} set={(documents) => change({ documents })} options={words(YES_NO)} error={see.documents} />
              <Pickone legend={t("Are the items as described?")} name="described" value={form.described} set={(described) => change({ described })} options={words(YES_NO)} error={see.described} />
              <Area label={t("Notes of the check (optional)")} value={form.notes} set={(notes) => change({ notes })} />
              <Field label={t("Handed over by")} {...field("handedBy")} />
              <Field label={t("Rank of the person who handed over (optional)")} {...field("handedRank")} />
              <Field label={t("ID number of the person who handed over (optional)")} {...field("handedId")} />
              <Field label={t("Received by")} {...field("receivedBy")} />
              <Field label={t("Rank of the person who received (optional)")} {...field("receivedRank")} />
              <Field label={t("ID number of the person who received (optional)")} {...field("receivedId")} />
            </div>
          </Card>
          {signedItems(data).map((i) => (
            <Card key={i.mark} title={t("Item {mark} · condition on arrival", { mark: i.mark })}>
              <AsSeized data={data} item={i} />
              <ConditionFields at={i.mark} mark={i.mark} type={i.type} errors={see} value={arrived(form, i.mark)}
                set={(c) => change({ items: { ...form.items, [i.mark]: c } })} />
            </Card>
          ))}
          <Card title={t("Priority and acceptance")}>
            <Note icon="flag">
              {t("Requested by the Investigating Officer:")} <strong>{t(PRIORITY[data.priority_requested])}</strong>. {t("Reason: {reason}", { reason: data.priority_reason })}
            </Note>
            <Pickone legend={t("Priority you approve")} name="priority" value={form.priority} set={(priority) => change({ priority })}
              options={words([["critical", m("Critical")], ["urgent", m("Urgent")], ["routine", m("Routine")]])} error={see.priority} />
            <Note icon="usb">{t("You sign the check, the names, the priority and the condition of every item above, as one record.")}</Note>
            <div className="card-foot">
              <SignForm errors={errors} onShow={onShow} actions={() => [{ action: "case.accepted", case_ref: data.case_ref, data: acceptData(data, form) }]} />
              <span className="sub">{t("Accept the case")}</span>
            </div>
          </Card>
          <Card title={t("Reject instead")}>
            <div className="form one">
              <Area label={t("Reason for rejection")} value={form.reason} set={(reason) => change({ reason })} />
              <div className="card-foot">
                <SignButton disabled={!reject} actions={reject ? [{ action: "case.rejected", case_ref: data.case_ref, data: reject }] : []} />
                <span className="sub">{t("The case goes back to the Investigating Officer with this reason. A reason is needed to sign.")}</span>
              </div>
            </div>
          </Card>
        </div>
      </div>
    </>
  );
}

function Accept({ data, officer }: { data: CaseRecord; officer: string }) {
  const [form, set] = useState(() => emptyAccept(officer));
  const [shown, setShown] = useState(false);
  if (data.on_hold) return <><PageHead trail={t("Incoming cases › {ref}", { ref: data.case_ref })} title={t("Case {ref}", { ref: data.case_ref })} /><HeldBanner /></>;
  if (data.status !== "submitted") {
    return (
      <NothingHere title={t("Case {ref}", { ref: data.case_ref })}>
        {t("This case is not waiting for acceptance.")} <a href={href("case-items", data.case_ref)}>{t("Open its items")}</a>.
      </NothingHere>
    );
  }
  return <AcceptView data={data} form={form} set={set} shown={shown} onShow={() => setShown(true)} />;
}

function One({ caseRef, officer }: { caseRef: string; officer: string }) {
  const [load, retry] = useRecord(caseRef);
  return <Loaded load={load} retry={retry}>{(d) => <Accept data={d} officer={officer} />}</Loaded>;
}

function Waiting({ path }: { path: string }) {
  const [load, retry] = useLoad<LabManagerDashboard>(path);
  return (
    <Loaded load={load} retry={retry}>
      {(d) => (
        <CaseList title={t("Incoming cases")} page="incoming" empty={t("No case is waiting for acceptance.")} open={() => t("Accept or reject")}
          rows={d.cases.filter((c) => c.status === "submitted")}
          columns={[{ head: t("Priority requested"), cell: (c) => t(PRIORITY[c.requested]) }]} />
      )}
    </Loaded>
  );
}

export const IncomingScreen = ({ caseRef, officer, path }: { caseRef: string; officer: string; path: string }) =>
  caseRef ? <One key={caseRef} caseRef={caseRef} officer={officer} /> : <Waiting path={path} />;

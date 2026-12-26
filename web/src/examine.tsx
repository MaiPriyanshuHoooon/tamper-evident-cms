// The Analyst's work on the items of a case (steps 6, 7 and 11, F5.3): the two
// imaging fingerprints, the report of each item and re-sealing. No mockup
// exists: one card for each item, by the state it is in.
import { t, tx } from "./i18n";
import { useEffect, useRef, useState } from "react";
import type { AnalystDashboard, DueDate } from "./api";
import { readFingerprint } from "./files";
import { Area, CaseList, ConditionFields, conditionErrors, FilePick, HeldBanner, print, SignForm, type Errors } from "./forms";
import { Field } from "./intake";
import { conditionData, NO_CONDITION, type Attached, type ConditionForm } from "./intakeData";
import { href } from "./nav";
import { useRecord, type CaseItem, type CaseRecord } from "./record";
import { SignButton, type Signable } from "./sign";
import { itemStatus, Status } from "./status";
import { Banner, Card, Hash, Loaded, Note, PageHead, useLoad } from "./ui";

export interface Images {
  image?: Attached;
  verified?: Attached;
}
export interface ReportForm {
  report?: Attached;
  log?: Attached;
  tool: string;
  version: string;
  /** What changed, for an amended report of a reopened item. */
  changes?: string;
}
const NO_REPORT: ReportForm = { tool: "", version: "" };

export interface ResealForm {
  seal: string;
  impression?: Attached;
  condition: ConditionForm;
}
const NO_RESEAL: ResealForm = { seal: "", condition: NO_CONDITION };

/** What is typed and picked, by item mark. */
export interface Work {
  images: Record<string, Images>;
  reports: Record<string, ReportForm>;
  reseals: Record<string, ResealForm>;
}
export const emptyWork = (): Work => ({ images: {}, reports: {}, reseals: {} });

/** `sealNow` is the number of the seal the item has: the new one must differ. The server checks every earlier number. */
export function resealErrors(mark: string, sealNow: string, f: ResealForm = NO_RESEAL): Errors {
  const errors: Errors = {};
  const seal = f.seal.trim();
  if (!seal) errors[`${mark}.seal`] = t("Enter the new seal number.");
  else if (!/^[A-Za-z0-9/._-]+$/.test(seal)) errors[`${mark}.seal`] = t("A seal number has only letters, digits and - / . _ and no spaces.");
  else if (seal.toLowerCase() === sealNow.toLowerCase()) errors[`${mark}.seal`] = t("Put on a seal with a new number.");
  if (!f.impression) errors[`${mark}.impression`] = t("Attach the impression of the new seal.");
  conditionErrors(f.condition, mark, errors);
  return errors;
}

export const resealData = (mark: string, f: ResealForm) => ({
  items: [mark],
  reseals: [{ mark, new_seal_no: f.seal.trim(), seal_impression: print(f.impression!.sha256), condition_resealed: conditionData(f.condition) }],
});

/** The imaging, or the record of a mismatch when the two fingerprints differ (FR-WF-05). */
export function imagingAction(caseRef: string, mark: string, images: Images): Signable | null {
  const { image, verified } = images;
  if (!image || !verified) return null;
  const values = { imaged: print(image.sha256), verified: print(verified.sha256) };
  return image.sha256 === verified.sha256
    ? { action: "item.imaged", case_ref: caseRef, data: { items: [mark], ...values } }
    : { action: "item.mismatch", case_ref: caseRef, data: { items: [mark], mismatches: [{ mark, kind: "image", ...values }] } };
}

export function reportErrors(mark: string, f: ReportForm = NO_REPORT, reopened = false): Errors {
  const errors: Errors = {};
  if (!f.report) errors[`${mark}.report`] = t("Attach the report.");
  if (!f.log) errors[`${mark}.log`] = t("Attach the tool's own log.");
  else if (f.log.sha256 === f.report?.sha256) errors[`${mark}.log`] = t("The report and the log must be two different files.");
  if (!f.tool.trim()) errors[`${mark}.tool`] = t("Enter the tool used.");
  if (!f.version.trim()) errors[`${mark}.version`] = t("Enter the version of the tool.");
  if (reopened && !f.changes?.trim()) errors[`${mark}.changes`] = t("Say what changed in this version.");
  return errors;
}

export function reportData(mark: string, f: ReportForm) {
  const changes = f.changes?.trim();
  return {
    items: [mark],
    reports: [{
      mark, report: print(f.report!.sha256), log: print(f.log!.sha256), tool: f.tool.trim(), tool_version: f.version.trim(),
      ...(changes ? { changes } : {}),
    }],
  };
}

interface Step {
  data: CaseRecord;
  item: CaseItem;
  form: Work;
  set: (f: Work) => void;
  shown: boolean;
  onShow: () => void;
  /** A signature on this item was saved. */
  onDone: (message: string) => void;
}

function Imaging({ data, item, form, set, onDone }: Step) {
  const images = form.images[item.mark] ?? {};
  const action = imagingAction(data.case_ref, item.mark, images);
  const pick = (key: keyof Images) => (f: Attached) => set({ ...form, images: { ...form.images, [item.mark]: { ...images, [key]: f } } });
  const differ = action?.action === "item.mismatch";
  const drop = (key: keyof Images) => () => set({ ...form, images: { ...form.images, [item.mark]: { ...images, [key]: undefined } } });
  return (
    <div className="form one">
      <FilePick label={t("Read the image of item {mark}", { mark: item.mark })} read={readFingerprint} files={images.image ? [images.image] : []} onPicked={pick("image")} onRemove={drop("image")} />
      <FilePick label={t("Read the image of item {mark} again, after verification", { mark: item.mark })} read={readFingerprint} files={images.verified ? [images.verified] : []} onPicked={pick("verified")} onRemove={drop("verified")} />
      <Note>{t("The signing program fingerprints each file on this computer. The images are not sent to the server.")}</Note>
      {action && (
        <dl className="pairs">
          <div className="pair"><dt>{t("Fingerprint at imaging")}</dt><dd className="mono">{images.image!.sha256}</dd></div>
          <div className="pair"><dt>{t("Fingerprint at verification")}</dt><dd className="mono">{images.verified!.sha256}</dd></div>
        </dl>
      )}
      {differ && <Status kind="mismatch" label={t("The two fingerprints differ. Record the mismatch and tell the Lab Manager.")} />}
      <div className="card-foot">
        <SignButton disabled={!action} actions={action ? [action] : []} onDone={onDone} />
        <span className="sub">{differ ? t("You sign the two values as a mismatch.") : t("Read both files, then sign the two fingerprints.")}</span>
      </div>
    </div>
  );
}

function Report({ data, item, form, set, shown, onShow, onDone }: Step) {
  const report = form.reports[item.mark] ?? NO_REPORT;
  const change = (patch: Partial<ReportForm>) => set({ ...form, reports: { ...form.reports, [item.mark]: { ...report, ...patch } } });
  const errors = reportErrors(item.mark, report, item.reopened);
  const see = (key: string) => (shown ? errors[`${item.mark}.${key}`] : undefined);
  return (
    <div className="form one" data-form>
      <FilePick label={t("Attach the report of item {mark}", { mark: item.mark })} files={report.report ? [report.report] : []} error={see("report")} onPicked={(f) => change({ report: f })} onRemove={() => change({ report: undefined })} />
      <FilePick label={t("Attach the tool's log for item {mark}", { mark: item.mark })} files={report.log ? [report.log] : []} error={see("log")} onPicked={(f) => change({ log: f })} onRemove={() => change({ log: undefined })} />
      <Field label={t("Tool used")} value={report.tool} set={(tool) => change({ tool })} error={see("tool")} />
      <Field label={t("Version of the tool")} value={report.version} set={(version) => change({ version })} error={see("version")} />
      {item.reopened && (
        <Area label={t("What changed in this version")} value={report.changes ?? ""} set={(changes) => change({ changes })} error={see("changes")} />
      )}
      <div className="card-foot">
        <SignForm errors={errors} onShow={onShow} onDone={onDone} actions={() => [{ action: "report.signed", case_ref: data.case_ref, data: reportData(item.mark, report) }]} />
        <span className="sub">{t(item.reopened ? "You sign the fingerprints of both files, the tool and its version, and what changed." : "You sign the fingerprints of both files, the tool and its version.")}</span>
      </div>
    </div>
  );
}

function Reseal({ data, item, form, set, shown, onShow, onDone }: Step) {
  const reseal = form.reseals[item.mark] ?? NO_RESEAL;
  const change = (patch: Partial<ResealForm>) => set({ ...form, reseals: { ...form.reseals, [item.mark]: { ...reseal, ...patch } } });
  const errors = resealErrors(item.mark, item.seal_no, reseal);
  const see: Errors = shown ? errors : {};
  return (
    <div className="form one" data-form>
      <Field label={t("New seal number")} value={reseal.seal} set={(seal) => change({ seal })} className="mono" error={see[`${item.mark}.seal`]} />
      <FilePick label={t("Attach the impression of the new seal of item {mark}", { mark: item.mark })} files={reseal.impression ? [reseal.impression] : []}
        error={see[`${item.mark}.impression`]} onPicked={(impression) => change({ impression })} onRemove={() => change({ impression: undefined })} />
      <h3>{t("Condition at re-sealing")}</h3>
      <ConditionFields at={item.mark} mark={item.mark} type={item.type} value={reseal.condition} set={(condition) => change({ condition })} errors={see} />
      <div className="card-foot">
        <SignForm errors={errors} onShow={onShow} onDone={onDone} actions={() => [{ action: "items.resealed", case_ref: data.case_ref, data: resealData(item.mark, reseal) }]} />
        <span className="sub">{t("You sign the new seal number, its impression and the condition.")}</span>
      </div>
    </div>
  );
}

/** The answer to a signature, which the button that signed no longer shows once the next step is on the page. */
export interface Said {
  message: string;
  /** The state of the item when it was signed. */
  from: string;
}

/** Takes the officer to the words, so that they are seen and read out. */
function Answer({ message }: { message: string }) {
  const at = useRef<HTMLParagraphElement>(null);
  useEffect(() => at.current?.focus(), [message]);
  return <p ref={at} tabIndex={-1} className="action-message" role="status">{message}</p>;
}

function ItemWork({ said, ...step }: Step & { said?: Said }) {
  const { data, item } = step;
  const back = data.returned.find((r) => r.mark === item.mark);
  const toReseal = data.status === "released" && (item.status === "reported" || item.status === "not_examined") && !data.on_hold;
  return (
    <Card title={t("Item {mark} · {description}", { mark: item.mark, description: item.description })} note={t("Seal {no}", { no: item.seal_no })}>
      <p><Status {...itemStatus(item.status, data.on_hold)} /></p>
      {/* Until the case is read again the button shows the answer itself. */}
      {said && said.from !== item.status && <Answer message={said.message} />}
      {item.status === "assigned" && <p>{tx("{receive} before any other step.", { receive: <a href={href("receive", data.case_ref)}>{t("Receive this item")}</a> })}</p>}
      {item.status === "mismatch" && <Note icon="warning">{t("A mismatch is recorded. No further step can be taken until the Lab Manager decides.")}</Note>}
      {item.status === "seal_broken" && <Note icon="warning">{t("The seal is recorded as broken. No further step can be taken until the Lab Manager decides.")}</Note>}
      {item.status === "received" && !data.on_hold && <Imaging {...step} />}
      {item.status === "verified" && !data.on_hold && (
        <>
          {back && <p className="note"><strong>{t("Returned:")}{" "} </strong><span>{back.reason}</span></p>}
          <Report {...step} />
        </>
      )}
      {toReseal && (item.type === "digital_files" ? <p className="sub">{t("An uploaded file has no seal to renew. The Lab Manager records it as kept.")}</p> : <Reseal {...step} />)}
      {item.report && (
        <p className="sub">
          {tx("Report by {name}: {hash}, tool {tool} {version}", { name: item.report.by, hash: <Hash value={item.report.sha256} />, tool: item.report.tool, version: item.report.tool_version })}
        </p>
      )}
    </Card>
  );
}

export function WorkView({ data, form, set, shown, onShow, said = {}, onDone = () => {} }: {
  data: CaseRecord;
  form: Work;
  set: (f: Work) => void;
  /** Which item marks show their messages. */
  shown: Record<string, boolean>;
  onShow: (mark: string) => void;
  /** The answers to what was signed here, by item mark. */
  said?: Record<string, Said>;
  onDone?: (mark: string, said: Said) => void;
}) {
  const items = data.items.filter((i) => i.mine);
  return (
    <>
      <PageHead trail={t("Examinations › {ref}", { ref: data.case_ref })} title={t("Examination · Case {ref}", { ref: data.case_ref })}>
        <span>{data.title}</span>
      </PageHead>
      {data.on_hold && <HeldBanner />}
      <div className="stack">
        {items.length === 0 && <Card title={t("Your items")}><p className="empty">{t("No item of this case is assigned to you.")}</p></Card>}
        {items.map((item) => (
          <ItemWork key={item.mark} data={data} item={item} form={form} set={set} shown={shown[item.mark] === true} onShow={() => onShow(item.mark)}
            said={said[item.mark]} onDone={(message) => onDone(item.mark, { message, from: item.status })} />
        ))}
      </div>
    </>
  );
}

function Case({ caseRef }: { caseRef: string }) {
  const [load, retry, reread] = useRecord(caseRef);
  const [form, set] = useState(emptyWork);
  const [shown, setShown] = useState<Record<string, boolean>>({});
  const [said, setSaid] = useState<Record<string, Said>>({});
  const [old, setOld] = useState("");
  // A signature changes the state of the item, and so which step is next.
  const signed = (mark: string, answer: Said) => {
    setSaid((all) => ({ ...all, [mark]: answer }));
    reread().then(() => setOld(""), () => setOld(answer.message));
  };
  return (
    <Loaded load={load} retry={retry}>
      {(d) => (
        <>
          {old && <Banner icon="warning" title={t("This page could not be read again. What it shows may be out of date.")}>{old}</Banner>}
          <WorkView data={d} form={form} set={set} shown={shown} onShow={(mark) => setShown((s) => ({ ...s, [mark]: true }))} said={said} onDone={signed} />
        </>
      )}
    </Loaded>
  );
}

function Mine({ reports }: { reports?: boolean }) {
  const [load, retry] = useLoad<AnalystDashboard>("/api/dashboard");
  return (
    <Loaded load={load} retry={retry}>
      {(d) => {
        const rows = new Map<string, { case_ref: string; title: string } & DueDate>();
        for (const i of d.items) {
          if (reports && i.status !== "verified" && i.status !== "reported") continue;
          const marks = rows.get(i.case_ref)?.title;
          rows.set(i.case_ref, { case_ref: i.case_ref, due_date: i.due_date, overdue: i.overdue, title: marks ? `${marks}; ${i.mark}: ${i.description}` : `${i.mark}: ${i.description}` });
        }
        return (
          <CaseList title={reports ? t("Reports") : t("Examinations")} page={reports ? "reports" : "examinations"}
            empty={reports ? t("No item is waiting for a report.") : t("No items are assigned to you.")} open={() => t("Open")} rows={[...rows.values()]} about={t("Your items")} />
        );
      }}
    </Loaded>
  );
}

export const ExaminationsScreen = ({ caseRef, reports }: { caseRef: string; reports?: boolean }) =>
  caseRef ? <Case key={caseRef} caseRef={caseRef} /> : <Mine reports={reports} />;

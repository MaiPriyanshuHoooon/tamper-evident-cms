// The Lab Manager's decisions on single items of a case (F5.3): an item with a
// mismatch is recorded as not examined, and after release an item may be kept.
import { t, tx } from "./i18n";
import { useState } from "react";
import type { LabManagerDashboard } from "./api";
import { Erased, OrderErasure } from "./erasure";
import { correctable, Correction, correctionFields, CorrectionsCard } from "./correct";
import { Area, CaseList, HeldBanner } from "./forms";
import { formatDate, formatDateTime } from "./format";
import { href } from "./nav";
import { useRecord, type CaseItem, type CaseRecord } from "./record";
import { IoChange } from "./several";
import { SignButton } from "./sign";
import { itemStatus, Status } from "./status";
import { Banner, Card, Loaded, Note, PageHead, useLoad } from "./ui";

/** The data of case.retention_set, or null while the day or the reason is missing (FR-RET-02). */
export function retentionData(keepUntil: string, reason: string) {
  return keepUntil && reason.trim() ? { keep_until: keepUntil, reason: reason.trim() } : null;
}

/** States with no retention period to set: before acceptance, and after erasure. */
const NO_PERIOD = ["submitted", "rejected", "erased"];

function Retention({ data }: { data: CaseRecord }) {
  const [day, setDay] = useState("");
  const [reason, setReason] = useState("");
  const body = retentionData(day, reason);
  return (
    <Card title={t("Retention period")}>
      {data.retention ? (
        <p>
          {t("The files are kept until {date} (IST).", { date: formatDate(data.retention.keep_until) })}
          <span className="sub">{t("Reason: {reason}", { reason: data.retention.reason })}</span>
        </p>
      ) : (
        <p>{t("No retention period is set.")}</p>
      )}
      {!data.on_hold && !NO_PERIOD.includes(data.status) && (
        <div className="form one">
          <label className="field">
            {data.retention ? t("Keep the files longer, until") : t("Keep the files until")}
            <input type="date" value={day} onChange={(ev) => setDay(ev.target.value)} />
          </label>
          <Area label={t("Reason for the retention period")} value={reason} set={setReason} />
          <div className="card-foot">
            <SignButton disabled={!body} actions={body ? [{ action: "case.retention_set", case_ref: data.case_ref, data: body }] : []} />
            <span className="sub">{t("A period can be made longer, never shorter.")}</span>
          </div>
        </div>
      )}
    </Card>
  );
}

export { erasureData } from "./erasure";

export interface ItemsForm {
  /** The reason typed for each item, by mark. */
  reasons: Record<string, string>;
  /** Which items are chosen for an amended report, and why. */
  reopen: Record<string, boolean>;
  why: string;
}
export const emptyItems = (): ItemsForm => ({ reasons: {}, reopen: {}, why: "" });

/** The data of case.reopened, or null while an item or the reason is missing (FR-WF-16). */
export function reopenData(marks: Record<string, boolean>, reason: string) {
  const items = Object.keys(marks).filter((m) => marks[m]);
  return items.length > 0 && reason.trim() ? { items, reason: reason.trim() } : null;
}

/** Items whose released report may be amended. */
const AMENDABLE = ["reported", "resealed", "returned", "kept"];

function Reopen({ data, form, set }: { data: CaseRecord; form: ItemsForm; set: (f: ItemsForm) => void }) {
  const body = reopenData(form.reopen, form.why);
  return (
    <Card title={t("Reopen for an amended report")} note={t("The released reports stay as they are")}>
      <div className="form one">
        <fieldset className="pick-field">
          <legend>{t("Items to examine again")}</legend>
          {data.items.filter((i) => i.report && AMENDABLE.includes(i.status)).map((i) => (
            <label className="confirm" key={i.mark}>
              <input type="checkbox" checked={form.reopen[i.mark] === true}
                onChange={(ev) => set({ ...form, reopen: { ...form.reopen, [i.mark]: ev.target.checked } })} />
              {t("Item {mark}, {description}", { mark: i.mark, description: i.description })}
            </label>
          ))}
        </fieldset>
        <Area label={t("Reason for reopening the case")} value={form.why} set={(why) => set({ ...form, why })} />
        <div className="card-foot">
          <SignButton disabled={!body} actions={body ? [{ action: "case.reopened", case_ref: data.case_ref, data: body }] : []} />
          <span className="sub">{t("Each chosen item is examined, reported, reviewed and released again.")}</span>
        </div>
      </div>
    </Card>
  );
}

function Versions({ item }: { item: CaseItem }) {
  if (!item.versions) return null;
  return (
    <ul>
      {item.versions.map((v) => (
        <li className="row" key={v.version}>
          <span className="grow">
            {t("Version {n}, released {time}", { n: v.version, time: formatDateTime(v.released_at) })}
            <span className="sub"><span className="mono full-hash">{v.sha256}</span></span>
            {v.changes && <span className="sub">{t("What changed: {changes}", { changes: v.changes })}</span>}
          </span>
        </li>
      ))}
    </ul>
  );
}

const reasonData = (mark: string, reason: string) => (reason.trim() ? { items: [mark], reasons: [{ mark, reason: reason.trim() }] } : null);
export const notExaminedData = reasonData;
export const keptData = reasonData;
/** The data of item.seal_accepted; an uploaded file is said to be one (FR-WF-05). */
export function sealAcceptedData(item: { mark: string; type: string }, reason: string) {
  const data = reasonData(item.mark, reason);
  return data && { ...data, ...(item.type === "digital_files" ? { upload: true } : {}) };
}

/** An item may be recorded as not examined only before release, after a mismatch (FR-WF-17). */
const BEFORE_RELEASE = ["accepted", "assigned", "in_examination"];

function Decision({ data, item, form, set }: { data: CaseRecord; item: CaseItem; form: ItemsForm; set: (f: ItemsForm) => void }) {
  const reason = form.reasons[item.mark] ?? "";
  const notExamined = !data.on_hold && item.status === "mismatch" && BEFORE_RELEASE.includes(data.status);
  const body = notExaminedData(item.mark, reason);
  const waiting = !data.on_hold && item.status === "seal_broken" && BEFORE_RELEASE.includes(data.status);
  const goOn = sealAcceptedData(item, reason);
  const keep = !data.on_hold && ["released", "resealed"].includes(data.status) && ["reported", "not_examined", "resealed"].includes(item.status);
  const kept = keptData(item.mark, reason);
  return (
    <Card title={t("Item {mark} · {description}", { mark: item.mark, description: item.description })} note={item.analyst ? t("Analyst: {name}", { name: item.analyst }) : t("No analyst yet")}>
      <p><Status {...itemStatus(item.status, data.on_hold)} /></p>
      <Versions item={item} />
      {notExamined && (
        <div className="form one">
          <Note icon="warning">
            {tx("A mismatch is recorded. The {history} shows when.", { history: <a href={href("custody", data.case_ref)}>{t("custody history")}</a> })}
          </Note>
          <Area label={t("Reason for not examining item {mark}", { mark: item.mark })} value={reason} set={(v) => set({ ...form, reasons: { ...form.reasons, [item.mark]: v } })} />
          <div className="card-foot">
            <SignButton disabled={!body} actions={body ? [{ action: "item.not_examined", case_ref: data.case_ref, data: body }] : []} />
            <span className="sub">{t("Record as not examined. A reason is needed to sign.")}</span>
          </div>
        </div>
      )}
      {waiting && (
        <div className="form one">
          <Note icon="warning">
            {tx("The seal was found broken at receipt, with the registered number. The analyst noted: {note}. The photographs are named in the {history}.", { note: item.seal_note, history: <a href={href("custody", data.case_ref)}>{t("custody history")}</a> })}
          </Note>
          <Area label={t("Reason for your decision on item {mark}", { mark: item.mark })} value={reason} set={(v) => set({ ...form, reasons: { ...form.reasons, [item.mark]: v } })} />
          <div className="card-foot">
            <SignButton disabled={!goOn} actions={goOn ? [{ action: "item.seal_accepted", case_ref: data.case_ref, data: goOn }] : []} />
            <span className="sub">{t("Let the work go on. A reason is needed to sign.")}</span>
          </div>
          <div className="card-foot">
            <SignButton disabled={!body} actions={body ? [{ action: "item.not_examined", case_ref: data.case_ref, data: body }] : []} />
            <span className="sub">{t("Send the item back, not examined, as for a wrong seal. A reason is needed to sign.")}</span>
          </div>
        </div>
      )}
      {keep && (
        <div className="form one">
          <Area label={t("Reason for keeping item {mark}", { mark: item.mark })} value={reason} set={(v) => set({ ...form, reasons: { ...form.reasons, [item.mark]: v } })} />
          <div className="card-foot">
            <SignButton disabled={!kept} actions={kept ? [{ action: "item.kept", case_ref: data.case_ref, data: kept }] : []} />
            <span className="sub">{t("Keep the item in the laboratory. A reason is needed to sign.")}</span>
          </div>
        </div>
      )}
    </Card>
  );
}

export function CaseItemsView({ data, form, set }: { data: CaseRecord; form: ItemsForm; set: (f: ItemsForm) => void }) {
  return (
    <>
      <PageHead trail={t("Dashboard › {ref}", { ref: data.case_ref })} title={t("Items · Case {ref}", { ref: data.case_ref })}>
        <span>{data.title}</span>
      </PageHead>
      {data.on_hold && <HeldBanner />}
      {data.reopened && (
        <Banner icon="clock" title={t("Reopened for an amended report")}>
          {t("Item {marks}. Reason: {reason}", { marks: data.reopened.items.join(", "), reason: data.reopened.reason })}
        </Banner>
      )}
      <div className="stack">
        <CorrectionsCard data={data} />
        {data.items.filter((i) => i.status !== "removed").map((i) => (
          <Decision key={i.mark} data={data} item={i} form={form} set={set} />
        ))}
        {(data.status === "released" || data.status === "closed") && !data.on_hold && <Reopen data={data} form={form} set={set} />}
        <Retention data={data} />
        {data.status === "closed" && !data.on_hold && data.team_leads && <OrderErasure data={data} />}
        {data.erasure && <Erased erasure={data.erasure} />}
        {(data.acceptance?.mine || data.acceptance?.may_correct) && correctable(data) && correctionFields(data, "acceptance").length > 0 && <Correction data={data} which="acceptance" />}
        {!data.on_hold && !["closed", "erased"].includes(data.status) && (data.officers ?? []).length > 0 && <IoChange data={data} />}
      </div>
    </>
  );
}

function Items({ caseRef }: { caseRef: string }) {
  const [load, retry] = useRecord(caseRef);
  const [form, set] = useState(emptyItems);
  return <Loaded load={load} retry={retry}>{(d) => <CaseItemsView data={d} form={form} set={set} />}</Loaded>;
}

function All({ path }: { path: string }) {
  const [load, retry] = useLoad<LabManagerDashboard>(path);
  return (
    <Loaded load={load} retry={retry}>
      {(d) => (
        <CaseList title={t("Items")} page="case-items" empty={t("There are no cases.")} open={() => t("Items")}
          rows={d.cases.filter((c) => c.status !== "closed" && c.status !== "erased" && c.status !== "rejected" && c.status !== "submitted")} />
      )}
    </Loaded>
  );
}

export const CaseItemsScreen = ({ caseRef, path }: { caseRef: string; path: string }) =>
  caseRef ? <Items key={caseRef} caseRef={caseRef} /> : <All path={path} />;

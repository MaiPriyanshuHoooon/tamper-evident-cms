// Screens that start an action of several signers (FR-WF-09, F5.3): the change
// of Investigating Officer (Lab Manager) and of an analyst (Team Lead). The
// officer signs first; the others find it under "Waiting for your signature".
import { t } from "./i18n";
import { useState } from "react";
import type { Analyst, TeamLeadDashboard } from "./api";
import { Area, CaseList, dueColumn, HeldBanner } from "./forms";
import { FieldError } from "./intake";
import { href } from "./nav";
import { useRecord, type CaseItem, type CaseRecord } from "./record";
import { SignButton } from "./sign";
import { itemStatus, Status } from "./status";
import { Card, Loaded, Note, PageHead, Table, useLoad } from "./ui";

export const ioChangeData = (officer: string, reason: string) =>
  officer && reason.trim() ? { new_io: officer, reason: reason.trim() } : null;

export function IoChange({ data }: { data: CaseRecord }) {
  const [officer, setOfficer] = useState("");
  const [reason, setReason] = useState("");
  const body = ioChangeData(officer, reason);
  return (
    <Card title={t("Change the Investigating Officer")} note={t("The new officer signs after you")}>
      <div className="form one">
        <label className="field">
          {t("New Investigating Officer")}
          <select value={officer} onChange={(ev) => setOfficer(ev.target.value)}>
            <option value="">{t("Choose the officer")}</option>
            {(data.officers ?? []).map((o) => <option key={o.user_id} value={o.user_id}>{o.name} ({o.user_id})</option>)}
          </select>
        </label>
        <Area label={t("Reason for the change")} value={reason} set={setReason} />
        <div className="card-foot">
          <SignButton disabled={!body} actions={body ? [{ action: "case.io_changed", case_ref: data.case_ref, data: body }] : []} />
          <span className="sub">{t("Choose the officer and give the reason to sign.")}</span>
        </div>
      </div>
    </Card>
  );
}

export interface AnalystChange {
  analyst: string;
  /** Whether the present analyst cannot sign. */
  absent: boolean;
  why: string;
}
export const emptyChange = (): AnalystChange => ({ analyst: "", absent: false, why: "" });

export function analystChangeData(mark: string, f: AnalystChange) {
  if (!f.analyst || (f.absent && !f.why.trim())) return null;
  return { items: [mark], analyst: f.analyst, ...(f.absent && { absent_reason: f.why.trim() }) };
}

/** An analyst is changed before the report of the item is signed (FR-WF-04). */
const CHANGEABLE = ["assigned", "received", "verified"];

export function AnalystChangeView({ data, analysts, forms, set }: {
  data: CaseRecord;
  analysts: Analyst[];
  forms: Record<string, AnalystChange>;
  set: (mark: string, f: AnalystChange) => void;
}) {
  return (
    <>
      <PageHead trail={t("Team › {ref}", { ref: data.case_ref })} title={t("Change of analyst · Case {ref}", { ref: data.case_ref })}>
        <span>{data.title}</span>
      </PageHead>
      {data.on_hold && <HeldBanner />}
      <div className="stack">
        {data.reopened && (
          <Note icon="info">
            {t("This case is reopened for an amended report. The device need not come back: the new analyst examines the stored image, signs the amended report in his or her own name and states what changed.")}
          </Note>
        )}
        {data.items.filter((i) => i.status !== "removed").map((i) => {
          const form = forms[i.mark] ?? emptyChange();
          const body = analystChangeData(i.mark, form);
          return (
            <Card key={i.mark} title={t("Item {mark} · {description}", { mark: i.mark, description: i.description })} note={i.analyst ? t("Analyst: {name}", { name: `${i.analyst} (${i.analyst_id})` }) : t("No analyst yet")}>
              <p><Status {...itemStatus(i.status, data.on_hold)} /></p>
              {!data.on_hold && i.analyst && CHANGEABLE.includes(i.status) && (
                <div className="form one">
                  <label className="field">
                    {t("New analyst for item {mark}", { mark: i.mark })}
                    <select value={form.analyst} onChange={(ev) => set(i.mark, { ...form, analyst: ev.target.value })}>
                      <option value="">{t("Choose the analyst")}</option>
                      {analysts.filter((a) => a.user_id !== i.analyst_id).map((a) => <option key={a.user_id} value={a.user_id}>{a.name} ({a.user_id})</option>)}
                    </select>
                  </label>
                  {i.status !== "assigned" && (
                    <label className="confirm">
                      <input type="checkbox" checked={form.absent} onChange={(ev) => set(i.mark, { ...form, absent: ev.target.checked })} />
                      {t("The present analyst cannot sign")}
                    </label>
                  )}
                  {form.absent && <Area label={t("Why the present analyst cannot sign")} value={form.why} set={(why) => set(i.mark, { ...form, why })} />}
                  {form.absent && !form.why.trim() && <FieldError message={t("Give the reason to sign.")} />}
                  <div className="card-foot">
                    <SignButton disabled={!body} actions={body ? [{ action: "item.reassigned", case_ref: data.case_ref, data: body }] : []} />
                    <span className="sub">{i.status === "assigned" ? t("The item was not received, so you alone sign.") : t("You sign first, then the analysts.")}</span>
                  </div>
                </div>
              )}
            </Card>
          );
        })}
        <Note icon="info">{t("An analyst can be changed until the report of the item is signed.")}</Note>
      </div>
    </>
  );
}

export interface ResealNaming {
  analyst: string;
  marks: Record<string, boolean>;
  reasons: Record<string, string>;
}
export const emptyNaming = (): ResealNaming => ({ analyst: "", marks: {}, reasons: {} });

export function resealAssignedData(f: ResealNaming) {
  const items = Object.keys(f.marks).filter((m) => f.marks[m]);
  if (!f.analyst || items.length === 0 || items.some((m) => !f.reasons[m]?.trim())) return null;
  return { items, analyst: f.analyst, reasons: items.map((mark) => ({ mark, reason: f.reasons[mark]!.trim() })) };
}

/** After release a device is re-sealed before it goes back (FR-WF-13). An uploaded file has no seal. */
const toBeResealed = (i: CaseItem) => i.type !== "digital_files" && (i.status === "reported" || i.status === "not_examined");

export function ResealNamingView({ data, analysts, form, set }: {
  data: CaseRecord;
  analysts: Analyst[];
  form: ResealNaming;
  set: (f: ResealNaming) => void;
}) {
  const items = data.items.filter(toBeResealed);
  const body = resealAssignedData(form);
  return (
    <>
      <PageHead trail={t("Team › {ref}", { ref: data.case_ref })} title={t("Re-sealing · Case {ref}", { ref: data.case_ref })}>
        <span>{data.title}</span>
      </PageHead>
      {data.on_hold && <HeldBanner />}
      <div className="stack">
        {data.status !== "released" || items.length === 0 ? (
          <Note icon="info">{t("No item of this case is waiting to be re-sealed.")}</Note>
        ) : !data.on_hold && (
          <Card title={t("Name an analyst for re-sealing")} note={t("Only the analyst named here may re-seal the items")}>
            <div className="form one">
              <fieldset className="pick-field">
                <legend>{t("Items to be re-sealed")}</legend>
                {items.map((i) => (
                  <div className="receipt" key={i.mark}>
                    <label className="confirm">
                      <input type="checkbox" checked={form.marks[i.mark] === true}
                        onChange={(ev) => set({ ...form, marks: { ...form.marks, [i.mark]: ev.target.checked } })} />
                      {t("Item {mark}, {description}", { mark: i.mark, description: i.description })}
                    </label>
                    {form.marks[i.mark] && (
                      <Area label={t("Reason for item {mark}", { mark: i.mark })} value={form.reasons[i.mark] ?? ""}
                        set={(reason) => set({ ...form, reasons: { ...form.reasons, [i.mark]: reason } })} />
                    )}
                  </div>
                ))}
              </fieldset>
              <label className="field">
                {t("Analyst who re-seals")}
                <select value={form.analyst} onChange={(ev) => set({ ...form, analyst: ev.target.value })}>
                  <option value="">{t("Choose the analyst")}</option>
                  {analysts.map((a) => <option key={a.user_id} value={a.user_id}>{a.name} ({a.user_id})</option>)}
                </select>
              </label>
              <div className="card-foot">
                <SignButton disabled={!body} actions={body ? [{ action: "item.reseal_assigned", case_ref: data.case_ref, data: body }] : []} />
                <span className="sub">{t("Choose the items and the analyst, and give each reason, to sign.")}</span>
              </div>
            </div>
          </Card>
        )}
      </div>
    </>
  );
}

function Change({ caseRef, path }: { caseRef: string; path: string }) {
  const [record, retryRecord] = useRecord(caseRef);
  const [dashboard, retryDashboard] = useLoad<TeamLeadDashboard>(path);
  const [forms, setForms] = useState<Record<string, AnalystChange>>({});
  const [naming, setNaming] = useState(emptyNaming);
  return (
    <Loaded load={record} retry={retryRecord}>
      {(r) => (
        <Loaded load={dashboard} retry={retryDashboard}>
          {(d) =>
            r.status === "released" ? (
              <ResealNamingView data={r} analysts={d.analysts} form={naming} set={setNaming} />
            ) : (
              <AnalystChangeView data={r} analysts={d.analysts} forms={forms} set={(mark, f) => setForms((all) => ({ ...all, [mark]: f }))} />
            )}
        </Loaded>
      )}
    </Loaded>
  );
}

export function TeamView({ data }: { data: TeamLeadDashboard }) {
  return (
    <CaseList title={t("Team")} page="team" empty={t("No case has an item whose analyst can be changed.")} open={() => t("Change analyst")} rows={data.reassign ?? []}>
      {(data.reseal?.length ?? 0) > 0 && (
        <Card title={t("Released cases to be re-sealed")}>
          <Table
            label={t("Released cases to be re-sealed")}
            empty=""
            rows={data.reseal ?? []}
            rowKey={(r) => r.case_ref}
            columns={[
              { head: t("Case"), cell: (r) => <span className="mono">{r.case_ref}</span> },
              { head: t("Title"), cell: (r) => <strong>{r.title}</strong> },
              dueColumn<NonNullable<TeamLeadDashboard["reseal"]>[number]>(),
              { head: t("Open"), cell: (r) => <a href={href("team", r.case_ref)}>{t("Name an analyst for re-sealing")}<span className="sr-only">{" "}{t("of case {ref}", { ref: r.case_ref })}</span></a> },
            ]}
          />
        </Card>
      )}
    </CaseList>
  );
}

function Team({ path }: { path: string }) {
  const [load, retry] = useLoad<TeamLeadDashboard>(path);
  return <Loaded load={load} retry={retry}>{(d) => <TeamView data={d} />}</Loaded>;
}

export const TeamScreen = ({ caseRef, path }: { caseRef: string; path: string }) =>
  caseRef ? <Change key={caseRef} caseRef={caseRef} path={path} /> : <Team path={path} />;

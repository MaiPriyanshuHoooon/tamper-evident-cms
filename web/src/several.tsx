// Screens that start an action of several signers (FR-WF-09, F5.3): the change
// of Investigating Officer (Lab Manager) and of an analyst (Team Lead). The
// officer signs first; the others find it under "Waiting for your signature".
import { useState } from "react";
import type { Analyst, TeamLeadDashboard } from "./api";
import { Area, CaseList, HeldBanner } from "./forms";
import { FieldError } from "./intake";
import { useRecord, type CaseRecord } from "./record";
import { SignButton } from "./sign";
import { itemStatus, Status } from "./status";
import { Card, Loaded, Note, PageHead, useLoad } from "./ui";

export const ioChangeData = (officer: string, reason: string) =>
  officer && reason.trim() ? { new_io: officer, reason: reason.trim() } : null;

export function IoChange({ data }: { data: CaseRecord }) {
  const [officer, setOfficer] = useState("");
  const [reason, setReason] = useState("");
  const body = ioChangeData(officer, reason);
  return (
    <Card title="Change the Investigating Officer" note="The new officer signs after you">
      <div className="form one">
        <label className="field">
          New Investigating Officer
          <select value={officer} onChange={(ev) => setOfficer(ev.target.value)}>
            <option value="">Choose the officer</option>
            {(data.officers ?? []).map((o) => <option key={o.user_id} value={o.user_id}>{o.name} ({o.user_id})</option>)}
          </select>
        </label>
        <Area label="Reason for the change" value={reason} set={setReason} />
        <div className="card-foot">
          <SignButton disabled={!body} actions={body ? [{ action: "case.io_changed", case_ref: data.case_ref, data: body }] : []} />
          <span className="sub">Choose the officer and give the reason to sign.</span>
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
      <PageHead trail={`Team › ${data.case_ref}`} title={`Change of analyst · Case ${data.case_ref}`}>
        <span>{data.title}</span>
      </PageHead>
      {data.on_hold && <HeldBanner />}
      <div className="stack">
        {data.items.filter((i) => i.status !== "removed").map((i) => {
          const form = forms[i.mark] ?? emptyChange();
          const body = analystChangeData(i.mark, form);
          return (
            <Card key={i.mark} title={`Item ${i.mark} · ${i.description}`} note={i.analyst ? `Analyst: ${i.analyst}` : "No analyst yet"}>
              <p><Status {...itemStatus(i.status, data.on_hold)} /></p>
              {!data.on_hold && i.analyst && CHANGEABLE.includes(i.status) && (
                <div className="form one">
                  <label className="field">
                    New analyst for item {i.mark}
                    <select value={form.analyst} onChange={(ev) => set(i.mark, { ...form, analyst: ev.target.value })}>
                      <option value="">Choose the analyst</option>
                      {analysts.filter((a) => a.name !== i.analyst).map((a) => <option key={a.user_id} value={a.user_id}>{a.name} ({a.user_id})</option>)}
                    </select>
                  </label>
                  {i.status !== "assigned" && (
                    <label className="confirm">
                      <input type="checkbox" checked={form.absent} onChange={(ev) => set(i.mark, { ...form, absent: ev.target.checked })} />
                      The present analyst cannot sign
                    </label>
                  )}
                  {form.absent && <Area label="Why the present analyst cannot sign" value={form.why} set={(why) => set(i.mark, { ...form, why })} />}
                  {form.absent && !form.why.trim() && <FieldError message="Give the reason to sign." />}
                  <div className="card-foot">
                    <SignButton disabled={!body} actions={body ? [{ action: "item.reassigned", case_ref: data.case_ref, data: body }] : []} />
                    <span className="sub">{i.status === "assigned" ? "The item was not received, so you alone sign." : "You sign first, then the analysts."}</span>
                  </div>
                </div>
              )}
            </Card>
          );
        })}
        <Note icon="info">An analyst can be changed until the report of the item is signed.</Note>
      </div>
    </>
  );
}

function Change({ caseRef }: { caseRef: string }) {
  const [record, retryRecord] = useRecord(caseRef);
  const [dashboard, retryDashboard] = useLoad<TeamLeadDashboard>("/api/dashboard");
  const [forms, setForms] = useState<Record<string, AnalystChange>>({});
  return (
    <Loaded load={record} retry={retryRecord}>
      {(r) => (
        <Loaded load={dashboard} retry={retryDashboard}>
          {(d) => <AnalystChangeView data={r} analysts={d.analysts} forms={forms} set={(mark, f) => setForms((all) => ({ ...all, [mark]: f }))} />}
        </Loaded>
      )}
    </Loaded>
  );
}

function Team() {
  const [load, retry] = useLoad<TeamLeadDashboard>("/api/dashboard");
  return (
    <Loaded load={load} retry={retry}>
      {(d) => <CaseList title="Team" page="team" empty="No case has an item whose analyst can be changed." open={() => "Change analyst"} rows={d.reassign ?? []} />}
    </Loaded>
  );
}

export const TeamScreen = ({ caseRef }: { caseRef: string }) => (caseRef ? <Change key={caseRef} caseRef={caseRef} /> : <Team />);

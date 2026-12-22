// The Lab Manager's decisions on single items of a case (F5.3): an item with a
// mismatch is recorded as not examined, and after release an item may be kept.
import { useState } from "react";
import type { LabManagerDashboard } from "./api";
import { correctable, Correction, correctionFields } from "./correct";
import { Area, CaseList, HeldBanner } from "./forms";
import { href } from "./nav";
import { useRecord, type CaseItem, type CaseRecord } from "./record";
import { IoChange } from "./several";
import { SignButton } from "./sign";
import { itemStatus, Status } from "./status";
import { Card, Loaded, Note, PageHead, useLoad } from "./ui";

export interface ItemsForm {
  /** The reason typed for each item, by mark. */
  reasons: Record<string, string>;
}
export const emptyItems = (): ItemsForm => ({ reasons: {} });

const reasonData = (mark: string, reason: string) => (reason.trim() ? { items: [mark], reasons: [{ mark, reason: reason.trim() }] } : null);
export const notExaminedData = reasonData;
export const keptData = reasonData;

/** An item may be recorded as not examined only before release, after a mismatch (FR-WF-17). */
const BEFORE_RELEASE = ["accepted", "assigned", "in_examination"];

function Decision({ data, item, form, set }: { data: CaseRecord; item: CaseItem; form: ItemsForm; set: (f: ItemsForm) => void }) {
  const reason = form.reasons[item.mark] ?? "";
  const notExamined = !data.on_hold && item.status === "mismatch" && BEFORE_RELEASE.includes(data.status);
  const body = notExaminedData(item.mark, reason);
  const keep = !data.on_hold && ["released", "resealed"].includes(data.status) && ["reported", "not_examined", "resealed"].includes(item.status);
  const kept = keptData(item.mark, reason);
  return (
    <Card title={`Item ${item.mark} · ${item.description}`} note={item.analyst ? `Analyst: ${item.analyst}` : "No analyst yet"}>
      <p><Status {...itemStatus(item.status, data.on_hold)} /></p>
      {notExamined && (
        <div className="form one">
          <Note icon="warning">
            A mismatch is recorded. The <a href={href("custody", data.case_ref)}>custody history</a> shows when.
          </Note>
          <Area label={`Reason for not examining item ${item.mark}`} value={reason} set={(v) => set({ ...form, reasons: { ...form.reasons, [item.mark]: v } })} />
          <div className="card-foot">
            <SignButton disabled={!body} actions={body ? [{ action: "item.not_examined", case_ref: data.case_ref, data: body }] : []} />
            <span className="sub">Record as not examined. A reason is needed to sign.</span>
          </div>
        </div>
      )}
      {keep && (
        <div className="form one">
          <Area label={`Reason for keeping item ${item.mark}`} value={reason} set={(v) => set({ ...form, reasons: { ...form.reasons, [item.mark]: v } })} />
          <div className="card-foot">
            <SignButton disabled={!kept} actions={kept ? [{ action: "item.kept", case_ref: data.case_ref, data: kept }] : []} />
            <span className="sub">Keep the item in the laboratory. A reason is needed to sign.</span>
          </div>
        </div>
      )}
    </Card>
  );
}

export function CaseItemsView({ data, form, set }: { data: CaseRecord; form: ItemsForm; set: (f: ItemsForm) => void }) {
  return (
    <>
      <PageHead trail={`Dashboard › ${data.case_ref}`} title={`Items · Case ${data.case_ref}`}>
        <span>{data.title}</span>
      </PageHead>
      {data.on_hold && <HeldBanner />}
      <div className="stack">
        {data.items.filter((i) => i.status !== "removed").map((i) => (
          <Decision key={i.mark} data={data} item={i} form={form} set={set} />
        ))}
        {data.acceptance?.mine && correctable(data) && correctionFields(data, "acceptance").length > 0 && <Correction data={data} which="acceptance" />}
        {!data.on_hold && data.status !== "closed" && (data.officers ?? []).length > 0 && <IoChange data={data} />}
      </div>
    </>
  );
}

function Items({ caseRef }: { caseRef: string }) {
  const [load, retry] = useRecord(caseRef);
  const [form, set] = useState(emptyItems);
  return <Loaded load={load} retry={retry}>{(d) => <CaseItemsView data={d} form={form} set={set} />}</Loaded>;
}

function All() {
  const [load, retry] = useLoad<LabManagerDashboard>("/api/dashboard");
  return (
    <Loaded load={load} retry={retry}>
      {(d) => (
        <CaseList title="Items" page="case-items" empty="There are no cases." open={() => "Items"}
          rows={d.cases.filter((c) => c.status !== "closed" && c.status !== "rejected" && c.status !== "submitted")} />
      )}
    </Loaded>
  );
}

export const CaseItemsScreen = ({ caseRef }: { caseRef: string }) => (caseRef ? <Items key={caseRef} caseRef={caseRef} /> : <All />);

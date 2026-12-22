// Signing screens: receiving items (step 6, sp-sign) and the IO's receipt for
// returned items (step 12, item-return). The signing program's window shows
// what is signed.
import { useState } from "react";
import type { Receiving, Returning } from "./api";
import { formatDateTime } from "./format";
import { Icon } from "./icons";
import { MismatchSign, Uploads } from "./receiveExtra";
import { SignButton } from "./sign";
import { Status } from "./status";
import { Card, Choice, Loaded, Note, PageHead, Table, useLoad } from "./ui";

export interface Seen {
  seal: string;
  intact: "" | "yes" | "no";
}
export type SeenByMark = Record<string, Seen>;
const NOT_SEEN: Seen = { seal: "", intact: "" };

/** A seal that is broken or differs is a mismatch, which is not recorded from these screens. */
export const seenDiffers = (registered: string, s: Seen) => s.intact === "no" || (s.seal !== "" && s.seal !== registered);

/** The data of items.received for the devices, or null until every one matches. */
export function receiveData(r: Receiving, seen: SeenByMark) {
  const items = r.items.filter((i) => !i.upload);
  const complete = items.every((i) => {
    const s = seen[i.mark] ?? NOT_SEEN;
    return s.seal !== "" && s.intact === "yes" && !seenDiffers(i.seal_no, s);
  });
  if (!complete || items.length === 0) return null;
  return {
    items: items.map((i) => i.mark),
    handed_over_by: { name: r.handed_over_by },
    receipts: items.map((i) => ({ mark: i.mark, seal: { intact: true, seen: seen[i.mark]?.seal ?? "", registered: i.seal_no } })),
  };
}

export function ReceiveView({ data, seen, onSeen }: { data: Receiving; seen: SeenByMark; onSeen: (mark: string, s: Seen) => void }) {
  const items = data.items.filter((i) => !i.upload);
  const body = receiveData(data, seen);
  const of = (mark: string) => seen[mark] ?? NOT_SEEN;
  return (
    <>
      <PageHead trail={`Examinations › ${data.case_ref}`} title={`Receive items · Case ${data.case_ref}`}>
        <span>{data.title} · priority {data.priority}</span>
      </PageHead>
      {(items.length > 0 || data.items.length === 0) && <Card title="Items handed to you" note={`Handed over by ${data.handed_over_by}`}>
        <Table
          label="Items handed to you"
          empty="No item is waiting to be received."
          rows={items}
          rowKey={(i) => i.mark}
          problem={(i) => seenDiffers(i.seal_no, of(i.mark))}
          columns={[
            { head: "Mark", cell: (i) => <span className="mono">{i.mark}</span> },
            { head: "Item", cell: (i) => <strong>{i.description}</strong> },
            { head: "Registered seal", cell: (i) => <span className="mono">{i.seal_no}</span> },
            {
              head: "Seal number on the item",
              cell: (i) => <input className="mono" aria-label={`Seal number on item ${i.mark}`} value={of(i.mark).seal} onChange={(ev) => onSeen(i.mark, { ...of(i.mark), seal: ev.target.value.trim() })} />,
            },
            {
              head: "Seal",
              cell: (i) => (
                <Choice hideLegend legend={`Seal of item ${i.mark}`} name={`seal-${i.mark}`} value={of(i.mark).intact}
                  onChange={(intact) => onSeen(i.mark, { ...of(i.mark), intact })} options={[["yes", "Intact"], ["no", "Not intact"]]} />
              ),
            },
            { head: "Check", cell: (i) => (seenDiffers(i.seal_no, of(i.mark)) ? <Status kind="mismatch" label="Does not match" /> : "") },
          ]}
        />
        {items.some((i) => seenDiffers(i.seal_no, of(i.mark))) && <Note icon="warning">Do not receive this item. Tell the Lab Manager.</Note>}
        <MismatchSign data={data} seen={seen} />
        <div className="card-foot">
          <SignButton disabled={!body} actions={body ? [{ action: "items.received", case_ref: data.case_ref, data: body }] : []} />
          <span className="sub">Your signing program shows what you sign.</span>
        </div>
      </Card>}
      <Uploads data={data} seen={seen} onSeen={onSeen} />
    </>
  );
}

export interface Receipt {
  by: string;
  seen: SeenByMark;
  condition: Record<string, "" | "as_described" | "different">;
  confirmed: boolean;
}
export const EMPTY_RECEIPT: Receipt = { by: "", seen: {}, condition: {}, confirmed: false };

/** The data of items.returned, or null until everything is checked and confirmed. */
export function returnData(r: Returning, f: Receipt) {
  const complete = r.items.every((i) => {
    const s = f.seen[i.mark] ?? NOT_SEEN;
    return s.seal !== "" && s.intact === "yes" && !seenDiffers(i.seal_no, s) && f.condition[i.mark] === "as_described";
  });
  if (!complete || r.items.length === 0 || !f.by.trim() || !f.confirmed) return null;
  return {
    items: r.items.map((i) => i.mark),
    handed_over_by: { name: f.by.trim() },
    returns: r.items.map((i) => ({ mark: i.mark, seal_no: f.seen[i.mark]?.seal ?? "" })),
  };
}

export function ReturnView({ data, form, set }: { data: Returning; form: Receipt; set: (f: Receipt) => void }) {
  const body = returnData(data, form);
  const of = (mark: string) => form.seen[mark] ?? NOT_SEEN;
  const see = (mark: string, s: Seen) => set({ ...form, seen: { ...form.seen, [mark]: s } });
  const wrong = data.items.some((i) => seenDiffers(i.seal_no, of(i.mark)) || form.condition[i.mark] === "different");
  return (
    <>
      <PageHead trail={`Items to collect › ${data.case_ref}`} title={`Return of items · Case ${data.case_ref}`}>
        <span>{data.title} · report released {formatDateTime(data.released_at)}</span>
      </PageHead>
      <ol className="stepper">
        <li className="done"><b aria-hidden="true"><Icon name="check" size={13} /></b>Step 11: re-sealed by the laboratory</li>
        <li className="on" aria-current="step"><b aria-hidden="true">12</b>Step 12: sign for the items</li>
      </ol>
      <div className="columns">
        <div className="stack">
          {data.items.length === 0 && <Card title="Items to be returned"><p className="empty">No item is waiting to be collected.</p></Card>}
          {data.items.map((i) => (
            <Card key={i.mark} title={`Step 11 · Item ${i.mark} as re-sealed`} note={`Re-sealed by ${i.resealed_by}`}>
              <dl className="pairs">
                <dt>Item</dt><dd>{i.description}</dd>
                <dt>New seal number</dt><dd className="mono">{i.seal_no}</dd>
                <dt>Condition</dt><dd>{i.condition}</dd>
                <dt>Examination</dt><dd>{i.examination}</dd>
                <dt>Photographs</dt><dd>{i.photographs} on record</dd>
              </dl>
            </Card>
          ))}
        </div>
        <Card title="Step 12 · Your receipt">
          <div className="form one">
            <label className="field">
              Handed over by
              <input value={form.by} onChange={(ev) => set({ ...form, by: ev.target.value })} />
            </label>
            {data.items.map((i) => (
              <div className="receipt" key={i.mark}>
                <label className="field">
                  Seal number on item {i.mark}
                  <input className="mono" value={of(i.mark).seal} onChange={(ev) => see(i.mark, { ...of(i.mark), seal: ev.target.value.trim() })} />
                </label>
                <Choice legend={`Seal of item ${i.mark}`} name={`seal-${i.mark}`} value={of(i.mark).intact} onChange={(intact) => see(i.mark, { ...of(i.mark), intact })} options={[["yes", "Intact"], ["no", "Not intact"]]} />
                <Choice legend={`Condition of item ${i.mark}`} name={`condition-${i.mark}`} value={form.condition[i.mark] ?? ""}
                  onChange={(c) => set({ ...form, condition: { ...form.condition, [i.mark]: c } })} options={[["as_described", "As described"], ["different", "Different"]]} />
              </div>
            ))}
            <label className="confirm">
              <input type="checkbox" checked={form.confirmed} onChange={(ev) => set({ ...form, confirmed: ev.target.checked })} />
              I have received {data.items.length === 1 ? "the item" : "the items"} with the laboratory seal intact.
            </label>
            {wrong && <Status kind="mismatch" label="Does not match. Do not sign. Tell the Lab Manager." />}
            <SignButton wide disabled={!body} actions={body ? [{ action: "items.returned", case_ref: data.case_ref, data: body }] : []} />
          </div>
        </Card>
      </div>
    </>
  );
}

function Receive({ caseRef }: { caseRef: string }) {
  const [load, retry] = useLoad<Receiving>(`/api/cases/receive?case=${encodeURIComponent(caseRef)}`);
  const [seen, setSeen] = useState<SeenByMark>({});
  return <Loaded load={load} retry={retry}>{(d) => <ReceiveView data={d} seen={seen} onSeen={(m, s) => setSeen((all) => ({ ...all, [m]: s }))} />}</Loaded>;
}

function Return({ caseRef }: { caseRef: string }) {
  const [load, retry] = useLoad<Returning>(`/api/cases/return?case=${encodeURIComponent(caseRef)}`);
  const [form, setForm] = useState(EMPTY_RECEIPT);
  return <Loaded load={load} retry={retry}>{(d) => <ReturnView data={d} form={form} set={setForm} />}</Loaded>;
}

export const ReceiveScreen = ({ caseRef }: { caseRef: string }) => <Receive key={caseRef} caseRef={caseRef} />;
export const ReturnScreen = ({ caseRef }: { caseRef: string }) => <Return key={caseRef} caseRef={caseRef} />;

// The printed receipt of a hand-over (F4.22): items accepted by the Lab Manager, or returned to the officer. It is
// made from the data of the custody history, so whoever may open the case may print it.
import { useState } from "react";
import { conditionWords } from "./accept";
import type { Handover, Timeline } from "./api";
import { formatDateTime } from "./format";
import { href, ROLE_NAMES } from "./nav";
import { QrCode } from "./qr";
import { FindCase } from "./timeline";
import { Banner, Loaded, PageHead, useLoad } from "./ui";

const TITLES = { in: "Receipt for items handed in", out: "Receipt for items returned" };
const PRINTS = { file: "Uploaded file", image: "Device image" };

/** What the QR code holds: enough to compare the paper with the record, and nothing else. */
export const qrText = (caseRef: string, h: Handover) => `Case ${caseRef}\nLedger block ${h.ledger_block}\nBlock code SHA-256 ${h.code}`;

const person = (p: Handover["received_by"]) => [p.name, p.rank, p.id && `ID ${p.id}`].filter(Boolean).join(", ");

function Sheet({ data, h }: { data: Timeline; h: Handover }) {
  return (
    <section className="card report handover">
      <h2>{TITLES[h.kind]}</h2>
      <dl className="facts">
        <dt>Case</dt><dd>{data.case_ref} · {data.title}</dd>
        <dt>Time</dt><dd>{formatDateTime(h.time)} IST</dd>
        <dt>Handed over by</dt><dd>{person(h.handed_over_by)}</dd>
        <dt>Received by</dt><dd>{person(h.received_by)}</dd>
        <dt>Recorded and signed with DSC by</dt>
        <dd>{h.signed_by}, {ROLE_NAMES[h.role] ?? h.role}{h.acting_for ? `, acting for ${h.acting_for}` : ""}</dd>
        <dt>Ledger block</dt><dd>{h.ledger_block}</dd>
        <dt>Block code (SHA-256)</dt><dd className="mono">{h.code}</dd>
        <dt>Auditor's receipt</dt><dd>{h.receipt ? "Received" : "Awaiting"}</dd>
        {h.corrected_in && <><dt>Correction</dt><dd>Corrected afterwards in ledger block {h.corrected_in.join(", ")}. The values below are the corrected ones.</dd></>}
      </dl>
      <div className="table-scroll">
        <table>
          <caption className="sr-only">Items of this receipt</caption>
          <thead>
            <tr>
              {["Item", "Description", "Seal number", h.kind === "in" ? "Condition on arrival" : "Condition at re-sealing", "Fingerprint (SHA-256)"].map((c) => (
                <th scope="col" key={c}>{c}</th>
              ))}
            </tr>
          </thead>
          <tbody>
            {h.items.map((i) => (
              <tr key={i.mark}>
                <td>{i.mark}</td>
                <td>{i.description}</td>
                <td className="mono">{i.seal_no}</td>
                <td>{conditionWords(i.condition)}</td>
                <td>
                  {i.fingerprints.length === 0 && "None recorded"}
                  {i.fingerprints.map((f) => <span className="sub" key={f.kind + f.sha256}>{PRINTS[f.kind]} <span className="mono">{f.sha256}</span></span>)}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      <div className="receipt-check">
        <QrCode text={qrText(data.case_ref, h)} label="QR code with the case number, the ledger block and its code" />
        <p>
          The code shows which record of the ledger this paper was printed from, but it does not prove the words on the paper, which is not
          signed: compare them with this receipt in the system, because the ledger is the record.
        </p>
      </div>
    </section>
  );
}

/** One receipt at a time, so that it prints alone: the one of `block`, or the newest. */
export function ReceiptView({ data, block }: { data: Timeline; block?: number }) {
  const [chosen, setChosen] = useState(block);
  const list = data.handovers ?? [];
  const shown = list.find((h) => h.ledger_block === chosen) ?? list[list.length - 1];
  return (
    <>
      <div className="no-print">
        <PageHead trail={`Records › Custody history › ${data.case_ref}`} title="Printed receipts">
          <a className="btn" href={href("custody", data.case_ref)}>Custody history</a>
          {shown && <button type="button" className="btn primary" onClick={() => window.print()}>Print this receipt</button>}
        </PageHead>
        {list.length > 1 && (
          <div className="actions" role="group" aria-label="Receipts of this case">
            {list.map((h) => (
              <button type="button" className="btn" key={h.ledger_block} aria-pressed={h === shown} onClick={() => setChosen(h.ledger_block)}>
                {h.kind === "in" ? "Handed in" : "Returned"}, block {h.ledger_block}
              </button>
            ))}
          </div>
        )}
      </div>
      {data.on_hold && <Banner icon="pause" title={`Case ${data.case_ref} is on hold`}>No action can be taken on it until the hold is released.</Banner>}
      {shown ? <Sheet data={data} h={shown} /> : <p className="empty">No item has been accepted or returned yet.</p>}
    </>
  );
}

function CaseReceipts({ caseRef }: { caseRef: string }) {
  const [load, retry] = useLoad<Timeline>(`/api/cases/timeline?case=${encodeURIComponent(caseRef)}`);
  return <Loaded load={load} retry={retry}>{(d) => <ReceiptView data={d} />}</Loaded>;
}

export function ReceiptScreen({ caseRef }: { caseRef: string }) {
  return caseRef ? <CaseReceipts caseRef={caseRef} /> : <FindCase page="receipt" title="Printed receipts" />;
}

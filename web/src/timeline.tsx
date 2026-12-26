// Custody timeline (ui-spec §4.1: case-timeline). Everything shown comes from
// the server's check of the case on opening; the page never infers "matches".
import type { FormEvent } from "react";
import type { CheckResult, Timeline } from "./api";
import { formatDateTime } from "./format";
import { Icon } from "./icons";
import { LEGAL_NAMES, SENT_BACK } from "./labels";
import { MAX_ROWS } from "./motion";
import { href, ROLE_NAMES, type PageId } from "./nav";
import { Status, type StatusValue } from "./status";
import { Banner, Card, Hash, Loaded, Note, PageHead, Table, useLoad } from "./ui";

const CHECKS: [keyof Omit<Timeline["checks"], "hourly_check_at">, string, string][] = [
  ["chain", "Chain", "All links match"],
  ["tables", "Case tables", "Match the ledger"],
  ["auditor_copy", "Auditor's copy", "Matches"],
  ["receipts", "Receipts", "All received"],
];

// Only the word "match" from the server is shown as a match.
export function checkStatus(result: CheckResult, good: string): StatusValue {
  if (result === "match") return { kind: "done", label: good };
  if (result === "pending") return { kind: "waiting", label: "Not checked yet" };
  return { kind: "mismatch", label: "Mismatch" };
}

export const allMatch = (t: Timeline) => !t.on_hold && t.case_blocks.missing === 0 && CHECKS.every(([k]) => t.checks[k] === "match");

/** A check that has not run is not a failed one, and is not said to be one. */
const differs = (t: Timeline) => t.case_blocks.missing > 0 || CHECKS.some(([k]) => t.checks[k] !== "match" && t.checks[k] !== "pending");

export function TimelineView({ data }: { data: Timeline }) {
  const { count, missing } = data.case_blocks;
  return (
    <>
      <PageHead trail={`Records › Custody history › ${data.case_ref}`} title={`Case ${data.case_ref} · ${data.title}`}>
        {allMatch(data) && <Status kind="done" label="Checked against the ledger on opening" />}
        {!!data.handovers?.length && <a className="btn" href={href("receipt", data.case_ref)}>Printed receipts</a>}
      </PageHead>
      {data.on_hold && (
        <Banner icon="pause" title={`Case ${data.case_ref} is on hold`}>No action can be taken on it until the hold is released.</Banner>
      )}
      {!allMatch(data) && !data.on_hold &&
        (differs(data) ? (
          <Banner icon="warning" title="This case did not pass every check">Do not rely on this page. Tell the Auditor.</Banner>
        ) : (
          <Banner icon="clock" title="Some checks have not run yet">Nothing that was checked differs. See the list of checks below.</Banner>
        ))}
      <div className="columns custody">
        <Card title="Custody timeline" note="Every custody step and decision is signed with DSC and added to the ledger">
          {data.steps.length > MAX_ROWS && <p className="total">{data.steps.length} steps are recorded for this case.</p>}
          <Table
            label="Custody timeline"
            empty="No step is recorded yet."
            rows={data.steps}
            rowKey={(s) => String(s.case_seq)}
            // The data carries no result for one step's signature; a missing receipt is what it can tell.
            problem={(s) => !s.receipt}
            columns={[
              { head: "Case block", cell: (s) => <strong className="seq">{s.case_seq} of {count}</strong> },
              { head: "Date and time", cell: (s) => <span className="mono">{formatDateTime(s.time)}</span> },
              { head: "Step", cell: (s) => s.step },
              {
                head: "Action and officer",
                cell: (s) => (
                  <>
                    <strong>{s.action}</strong>
                    {s.fingerprint && <span className="sub">Fingerprint <Hash value={s.fingerprint} /></span>}
                    {s.correction && (
                      <>
                        <span className="sub">Corrects block #{s.correction.corrects}. Reason: {s.correction.reason}</span>
                        {s.correction.sent_back && <span className="sub"><b>{SENT_BACK}</b></span>}
                        {s.correction.changes.map((c) => (
                          <span className="sub" key={`${c.mark ?? ""} ${c.field}`}>
                            {c.mark ? `Item ${c.mark}, ` : ""}{LEGAL_NAMES[c.field] ?? c.field.replaceAll("_", " ")}: was <q>{c.old || "empty"}</q>, now <q>{c.new || "empty"}</q>
                          </span>
                        ))}
                      </>
                    )}
                    {s.reason && <span className="sub">Reason: {s.reason}</span>}
                    {s.changes?.map((c) => <span className="sub" key={c.mark}>Changed in item {c.mark}: {c.changes}</span>)}
                    <span className="sub">
                      {s.officer}
                      {s.signature === "session" ? " (session)" : ""} · {ROLE_NAMES[s.role] ?? s.role}
                      {s.acting_for ? ` · acting for ${s.acting_for}` : ""}
                      {s.signature === "dsc" ? " · DSC signed" : ""}
                    </span>
                  </>
                ),
              },
              { head: "Ledger block", cell: (s) => <span className="mono">#{s.ledger_block}</span> },
              { head: "Auditor's receipt", cell: (s) => (s.receipt ? <Status kind="done" label="Received" /> : <Status kind="waiting" label="Awaiting" />) },
            ]}
          />
        </Card>
        <Card title="Ledger check">
          <dl className="pairs">
            <dt>Case blocks</dt>
            <dd>
              {missing === 0 ? `${count}, none missing` : <Status kind="mismatch" label={`${count}, ${missing} missing`} />}
            </dd>
            {CHECKS.map(([key, name, good]) => (
              <div className="pair" key={key}>
                <dt>{name}</dt>
                <dd><Status {...checkStatus(data.checks[key], good)} /></dd>
              </div>
            ))}
          </dl>
          <Note>The case is checked against the ledger every time it is opened.</Note>
        </Card>
      </div>
      <div className="columns">
        <Card title="Remaining steps" note="12 steps in all">
          <Table
            label="Remaining steps"
            empty="No step remains."
            rows={data.remaining}
            rowKey={(r) => `${r.step} ${r.action}`}
            columns={[
              { head: "Step", cell: (r) => r.step },
              { head: "Action", cell: (r) => r.action },
              { head: "Status", cell: (r) => (r.state === "progress" ? <Status kind="progress" label="In progress" /> : <Status kind="waiting" label="Awaiting" />) },
            ]}
          />
        </Card>
        <Card title="Files and fingerprints" note="SHA-256">
          {data.files.length === 0 && <p className="empty">No file is recorded yet.</p>}
          <ul>
            {data.files.map((f) => (
              <li className="row" key={f.sha256}>
                <span className="tile-icon"><Icon name="file" /></span>
                <span className="grow">
                  {f.name}
                  <span className="sub">SHA-256 <Hash value={f.sha256} /></span>
                </span>
              </li>
            ))}
          </ul>
          <Note>Large images stay on the laboratory's own storage. Their fingerprints are in the ledger.</Note>
        </Card>
      </div>
    </>
  );
}

/** Asks for a case reference and opens the page given for it: the custody history unless another is named. */
export function FindCase({ page = "custody", trail = "Records", title = "Custody history" }: { page?: PageId; trail?: string; title?: string }) {
  const open = (ev: FormEvent<HTMLFormElement>) => {
    ev.preventDefault();
    const ref = String(new FormData(ev.currentTarget).get("case")).trim();
    if (ref) window.location.hash = href(page, ref);
  };
  return (
    <>
      <PageHead trail={trail} title={title} />
      <Card title="Open a case">
        <form className="find" onSubmit={open}>
          <label>
            Case reference
            <input name="case" required placeholder="Number/year" />
          </label>
          <button className="btn primary">Open</button>
        </form>
      </Card>
    </>
  );
}

function CaseTimeline({ caseRef }: { caseRef: string }) {
  const [load, retry] = useLoad<Timeline>(`/api/cases/timeline?case=${encodeURIComponent(caseRef)}`);
  return <Loaded load={load} retry={retry}>{(d) => <TimelineView data={d} />}</Loaded>;
}

export function CustodyScreen({ caseRef }: { caseRef: string }) {
  return caseRef ? <CaseTimeline caseRef={caseRef} /> : <FindCase />;
}

// Custody timeline (ui-spec §4.1: case-timeline). Everything shown comes from
// the server's check of the case on opening; the page never infers "matches".
import { m, t, tx } from "./i18n";
import type { FormEvent } from "react";
import type { CheckResult, Timeline } from "./api";
import { formatDateTime } from "./format";
import { Icon } from "./icons";
import { LEGAL_NAMES, SENT_BACK } from "./labels";
import { serverSentence } from "./serverWords";
import { MAX_ROWS } from "./motion";
import { href, ROLE_NAMES, type PageId } from "./nav";
import { AWAITING_AUDITOR, RECORDED_AWAITING_AUDITOR, Status, type StatusValue } from "./status";
import { Banner, Card, Hash, Loaded, Note, PageHead, Table, useLoad } from "./ui";

const CHECKS: [keyof Omit<Timeline["checks"], "hourly_check_at">, string, string][] = [
  ["chain", m("Chain"), m("All links match")],
  ["tables", m("Case tables"), m("Match the ledger")],
  ["auditor_copy", m("Auditor's copy"), m("Matches")],
  ["receipts", m("Receipts"), m("All received")],
];

// Only the word "match" from the server is shown as a match.
export function checkStatus(result: CheckResult, good: string): StatusValue {
  if (result === "match") return { kind: "done", label: t(good) };
  if (result === "pending") return { kind: "waiting", label: t("Not checked yet") };
  return { kind: "mismatch", label: t("Mismatch") };
}

export const allMatch = (t: Timeline) => !t.on_hold && t.case_blocks.missing === 0 && CHECKS.every(([k]) => t.checks[k] === "match");

/** A check that has not run is not a failed one, and is not said to be one. */
const differs = (t: Timeline) => t.case_blocks.missing > 0 || CHECKS.some(([k]) => t.checks[k] !== "match" && t.checks[k] !== "pending");

export function TimelineView({ data }: { data: Timeline }) {
  const { count, missing } = data.case_blocks;
  return (
    <>
      <PageHead trail={t("Records › Custody history › {ref}", { ref: data.case_ref })} title={t("Case {ref} · {title}", { ref: data.case_ref, title: data.title })}>
        {allMatch(data) && <Status kind="done" label={t("Checked against the ledger on opening")} />}
        {!!data.handovers?.length && <a className="btn" href={href("receipt", data.case_ref)}>{t("Printed receipts")}</a>}
      </PageHead>
      {data.on_hold && (
        <Banner icon="pause" title={t("Case {ref} is on hold", { ref: data.case_ref })}>{t("No action can be taken on it until the hold is released.")}</Banner>
      )}
      {!allMatch(data) && !data.on_hold &&
        (differs(data) ? (
          <Banner icon="warning" title={t("This case did not pass every check")}>{t("Do not rely on this page. Tell the Auditor.")}</Banner>
        ) : (
          <Banner icon="clock" title={t("Some checks have not run yet")}>{t("Nothing that was checked differs. See the list of checks below.")}</Banner>
        ))}
      <div className="columns custody">
        <Card title={t("Custody timeline")} note={t("Every custody step and decision is signed with DSC and added to the ledger")}>
          {data.steps.length > MAX_ROWS && <p className="total">{t("{n} steps are recorded for this case.", { n: data.steps.length })}</p>}
          <Table
            label={t("Custody timeline")}
            empty={t("No step is recorded yet.")}
            rows={data.steps}
            rowKey={(s) => String(s.case_seq)}
            // The data carries no result for one step's signature; a missing receipt is what it can tell.
            problem={(s) => !s.receipt}
            columns={[
              { head: t("Case block"), cell: (s) => <strong className="seq">{t("{n} of {total}", { n: s.case_seq, total: count })}</strong> },
              { head: t("Date and time"), cell: (s) => <span className="mono">{formatDateTime(s.time)}</span> },
              { head: t("Step"), cell: (s) => s.step },
              {
                head: t("Action and officer"),
                cell: (s) => (
                  <>
                    <strong>{s.action}</strong>
                    {s.fingerprint && <span className="sub">{tx("Fingerprint {hash}", { hash: <Hash value={s.fingerprint} /> })}</span>}
                    {s.correction && (
                      <>
                        <span className="sub">{t("Corrects block #{n}. Reason: {reason}", { n: s.correction.corrects, reason: s.correction.reason })}</span>
                        {s.correction.sent_back && <span className="sub"><b>{t(SENT_BACK)}</b></span>}
                        {s.correction.changes.map((c) => (
                          <span className="sub" key={`${c.mark ?? ""} ${c.field}`}>
                            {c.mark ? `${t("Item {mark},", { mark: c.mark })} ` : ""}
                            {tx("{field}: was {old}, now {new}", { field: LEGAL_NAMES[c.field] ? t(LEGAL_NAMES[c.field]!) : c.field.replaceAll("_", " "), old: <q>{c.old || t("empty")}</q>, new: <q>{c.new || t("empty")}</q> })}
                          </span>
                        ))}
                      </>
                    )}
                    {s.reason && <span className="sub">{t("Reason: {reason}", { reason: s.reason })}</span>}
                    {s.changes?.map((c) => <span className="sub" key={c.mark}>{t("Changed in item {mark}: {changes}", { mark: c.mark, changes: c.changes })}</span>)}
                    <span className="sub">
                      {s.officer}
                      {s.signature === "session" ? t(" (session)") : ""} · {ROLE_NAMES[s.role] ? t(ROLE_NAMES[s.role]) : s.role}
                      {s.acting_for ? ` · ${t("acting for {name}", { name: s.acting_for })}` : ""}
                      {s.signature === "dsc" ? t(" · DSC signed") : ""}
                    </span>
                  </>
                ),
              },
              { head: t("Ledger block"), cell: (s) => <span className="mono">#{s.ledger_block}</span> },
              { head: t("Auditor's receipt"), cell: (s) => (s.receipt ? <Status kind="done" label={t("Received")} /> : <Status kind="waiting" label={t(s.signature === "dsc" ? AWAITING_AUDITOR : RECORDED_AWAITING_AUDITOR)} />) },
            ]}
          />
        </Card>
        <Card title={t("Ledger check")}>
          <dl className="pairs">
            <dt>{t("Case blocks")}</dt>
            <dd>
              {missing === 0 ? t("{n}, none missing", { n: count }) : <Status kind="mismatch" label={t("{n}, {missing} missing", { n: count, missing })} />}
            </dd>
            {CHECKS.map(([key, name, good]) => (
              <div className="pair" key={key}>
                <dt>{t(name)}</dt>
                <dd><Status {...checkStatus(data.checks[key], good)} /></dd>
              </div>
            ))}
          </dl>
          <Note>{t("The case is checked against the ledger every time it is opened.")}</Note>
        </Card>
      </div>
      <div className="columns">
        <Card title={t("Remaining steps")} note={t("12 steps in all")}>
          <Table
            label={t("Remaining steps")}
            empty={t("No step remains.")}
            rows={data.remaining}
            rowKey={(r) => `${r.step} ${r.action}`}
            columns={[
              { head: t("Step"), cell: (r) => r.step },
              { head: t("Action"), cell: (r) => serverSentence(r.action) },
              { head: t("Status"), cell: (r) => (r.state === "progress" ? <Status kind="progress" label={t("In progress")} /> : <Status kind="waiting" label={t("Awaiting")} />) },
            ]}
          />
        </Card>
        <Card title={t("Files and fingerprints")} note="SHA-256">
          {data.files.length === 0 && <p className="empty">{t("No file is recorded yet.")}</p>}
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
          <Note>{t("Large images stay on the laboratory's own storage. Their fingerprints are in the ledger.")}</Note>
        </Card>
      </div>
    </>
  );
}

/** Asks for a case reference and opens the page given for it: the custody history unless another is named. */
export function FindCase({ page = "custody", trail = m("Records"), title = m("Custody history") }: { page?: PageId; trail?: string; title?: string }) {
  const open = (ev: FormEvent<HTMLFormElement>) => {
    ev.preventDefault();
    const ref = String(new FormData(ev.currentTarget).get("case")).trim();
    if (ref) window.location.hash = href(page, ref);
  };
  return (
    <>
      <PageHead trail={t(trail)} title={t(title)} />
      <Card title={t("Open a case")}>
        <form className="find" onSubmit={open}>
          <label>
            {t("Case reference")}
            <input name="case" required placeholder={t("Number/year")} />
          </label>
          <button className="btn primary">{t("Open")}</button>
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

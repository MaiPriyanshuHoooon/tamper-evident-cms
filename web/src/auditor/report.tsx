// "Audit reports" (F6.20): what the Auditor server stores about a chosen period, to read and to print. The figures
// are counted by the server (server/internal/auditor/report.go); this page only words them.
// The tables are plain ones, because a printed report must hold every row.
import { en, t } from "../i18n";
import { Fragment, useState, type FormEvent, type ReactNode } from "react";
import { alertTitle, caseName } from "../alerts";
import { asApiError, request } from "../api";
import { differenceWords, monthWords } from "../clockRecords";
import { formatDate, formatDateTime } from "../format";
import { NOT_FULL, NOT_RECORDED, notFullFirst, type WindowCommand } from "../maintenance";
import type { Screen } from "../pages";
import { Card, PageHead } from "../ui";

export interface Report {
  from: string;
  to: string;
  made: string;
  by: { user_id: string; name: string };
  version: string;
  checks: {
    kind: string; run: number; matched: number; mismatched: number; first: string | null; last: string | null;
    gap_over_seconds: number; gap_count: number; gaps: { from: string; to: string }[];
  }[];
  case_checks: number;
  alerts: { kind: string; count: number }[];
  hold_count: number;
  holds: { alert: number; case_ref: string; since: string; released: string | null; ended?: string; signers: string[] }[];
  incidents: { alert: number; cause: string; restoration: string }[];
  clock: { month: string; ended: boolean; records: { source: string; difference_ms: number; by: string }[] }[];
  windows: {
    what: string; from: string; until: string; ended: string | null; matched: string | null; signers: string[];
    commands?: WindowCommand[]; more?: number;
  }[];
  files: {
    runs_finished: number; runs_cut: number; store_unread: number;
    results: { second: boolean; result: string; count: number }[];
    until: string; named: number; read: number; erased: number; unknown: boolean;
  };
  checkpoints: { count: number; last: { no: number; size: number; root: string; time: string } | null };
}

const CHECKS: Record<string, string> = { full: "Full check", quick: "Comparison with the main server" };
const span = (seconds: number) => (seconds >= 3600 ? `${seconds / 3600} hours` : `${seconds} seconds`);
const when = (t: string | null) => (t ? formatDateTime(t) : "—");

function Rows({ heads, rows, empty }: { heads: string[]; rows: ReactNode[][]; empty: string }) {
  if (rows.length === 0) return <p className="empty">{empty}</p>;
  return (
    <div className="table-scroll" tabIndex={0} role="region" aria-label={heads[0]}>
      <table>
        <thead><tr>{heads.map((h) => <th scope="col" key={h}>{h}</th>)}</tr></thead>
        <tbody>
          {rows.map((cells, i) => <tr key={i}>{cells.map((c, j) => <td key={j}>{c}</td>)}</tr>)}
        </tbody>
      </table>
    </div>
  );
}

/** The commands of a window that are of no migration of this release, and how many the server left out. */
function Others({ commands = [], more }: { commands?: WindowCommand[]; more?: number }) {
  const others = notFullFirst(commands.filter((c) => !c.migration));
  if (others.length === 0 && !more) return "None";
  return (
    <>
      {others.map((c, i) => (
        <div key={i}>
          {formatDateTime(c.time)}: {c.command}
          {c.not_full && <strong> {en(NOT_FULL)}</strong>}
          {c.not_recorded && ` ${en(NOT_RECORDED)}`}
          {c.unreadable && " A DO block that cannot be read."}
          {!!c.touches?.length && ` Names: ${c.touches.join(", ")}.`}
        </div>
      ))}
      {!!more && <div><strong>{`${more} more commands not shown`}</strong></div>}
    </>
  );
}

export function ReportDocument({ report: r }: { report: Report }) {
  const missing = r.clock.filter((m) => m.records.length === 0);
  const last = r.checkpoints.last;
  return (
    <div className="stack report" lang="en">
      <Card title="Audit report of the Auditor server">
        <dl className="facts">
          <dt>Period</dt><dd>{formatDate(r.from)} to {formatDate(r.to)}, India time</dd>
          <dt>Made</dt><dd>{formatDateTime(r.made)}</dd>
          <dt>Made by</dt><dd>{r.by.name} ({r.by.user_id})</dd>
          <dt>Program version</dt><dd className="mono">{r.version}</dd>
        </dl>
        <p>This report is not signed. It is counted from what the Auditor server stored when it was made.</p>
      </Card>

      <Card title="Checks">
        <Rows heads={["Check", "Run", "Matched", "Differed", "First", "Last"]} empty="No check is stored."
          rows={r.checks.map((c) => [CHECKS[c.kind] ?? c.kind, c.run, c.matched, c.mismatched, when(c.first), when(c.last)])} />
        {r.checks.map((c) => (
          <Fragment key={c.kind}>
            <p>
              {CHECKS[c.kind] ?? c.kind}. Longer than {span(c.gap_over_seconds)} without one: {c.gap_count === 0 ? "never" : c.gap_count === 1 ? "once" : `${c.gap_count} times`}
              {c.gap_count > c.gaps.length && `, the first ${c.gaps.length} listed`}.
            </p>
            {c.gaps.length > 0 && (
              <Rows heads={["Gap from", "Gap to"]} empty="" rows={c.gaps.map((g) => [when(g.from), when(g.to)])} />
            )}
          </Fragment>
        ))}
        <p>Checks of one case that were asked for: {r.case_checks}.</p>
      </Card>

      <Card title="Alerts">
        <Rows heads={["Kind of alert", "Number"]} empty="No alert was raised in this period."
          rows={r.alerts.map((a) => [alertTitle(a.kind, en), a.count])} />
      </Card>

      <Card title="Holds">
        <Rows heads={["Alert", "Holds", "Since", "Released", "Release signed by"]} empty="No hold stood in this period."
          rows={r.holds.map((h) => [h.alert, caseName(h.case_ref, en), when(h.since),
            h.released ? when(h.released) : h.ended ? `Ended by itself ${when(h.ended)}; signatures missing` : "Not released in this period",
            h.signers.join(", ") || "—"])} />
        {r.hold_count > r.holds.length && <p>{r.hold_count} holds in all, the first {r.holds.length} listed.</p>}
      </Card>

      <Card title="Incidents">
        <Rows heads={["Alert", "Cause", "Restoration"]} empty="No incident in this period."
          rows={r.incidents.map((i) => [i.alert, i.cause || "No record written", i.restoration || "—"])} />
      </Card>

      <Card title="Comparisons of the clock">
        <Rows heads={["Month", "Source", "Server was", "Recorded by"]} empty="No comparison is recorded in this period."
          rows={r.clock.flatMap((m) => m.records.map((c) => [monthWords(m.month), c.source, differenceWords(c.difference_ms, en), c.by]))} />
        {missing.map((m) => (
          <p key={m.month}>No comparison is recorded for {monthWords(m.month)}{m.ended ? "." : " yet. The month has not ended."}</p>
        ))}
      </Card>

      <Card title="Maintenance windows">
        <Rows heads={["Work", "Planned", "Ended", "Signed by", "Closed by a full check", "Commands that are not a migration of this release"]}
          empty="No maintenance window fell in this period."
          rows={r.windows.map((w) => [w.what, `${when(w.from)} to ${when(w.until)}`, when(w.ended), w.signers.join(", "), w.matched ? when(w.matched) : "No",
            <Others commands={w.commands} more={w.more} />])} />
      </Card>

      <Card title="Checks of stored files">
        <p>Runs finished: {r.files.runs_finished}. Runs cut short: {r.files.runs_cut}. Times a store could not be read: {r.files.store_unread}.</p>
        <Rows heads={["Store", "Result", "Number"]} empty="No file was checked in this period."
          rows={r.files.results.map((f) => [f.second ? "Second" : "Main", f.result, f.count])} />
        <p>
          {r.files.named === 0
            ? "No file was named by the records, so there is no coverage to state."
            : `In the 30 days up to ${formatDateTime(r.files.until)}, ${r.files.read} of ${r.files.named} files were read from the main store.`}
          {r.files.erased > 0 && ` ${r.files.erased} erased by a valid order are not counted.`}
          {r.files.unknown && " The records could not name every file, so this count is not complete."}
        </p>
      </Card>

      <Card title="Checkpoints">
        {!last ? <p className="empty">No checkpoint was signed in this period.</p> : (
          <dl className="facts">
            <dt>Signed in the period</dt><dd>{r.checkpoints.count}</dd>
            <dt>Last one</dt><dd>Number {last.no}, {formatDateTime(last.time)}, over {last.size} blocks</dd>
            <dt>Its fingerprint (SHA-256)</dt><dd className="mono">{last.root}</dd>
          </dl>
        )}
      </Card>
    </div>
  );
}

/** Today in India, as a date field writes it. */
const todayInIndia = () => new Date(Date.now() + 5.5 * 3600 * 1000).toISOString().slice(0, 10);

export function ReportForm({ onShow, busy, message }: { onShow: (from: string, to: string) => void; busy: boolean; message: string }) {
  const today = todayInIndia();
  const show = (ev: FormEvent<HTMLFormElement>) => {
    ev.preventDefault();
    const data = new FormData(ev.currentTarget);
    onShow(String(data.get("from")), String(data.get("to")));
  };
  return (
    <form className="find" onSubmit={show}>
      <label>{t("First day")}<input type="date" name="from" required defaultValue={`${today.slice(0, 8)}01`} /></label>
      <label>{t("Last day")}<input type="date" name="to" required defaultValue={today} /></label>
      <button className="btn primary" disabled={busy}>{busy ? t("Counting") : t("Show the report")}</button>
      <p className="action-message" role="status">{message}</p>
    </form>
  );
}

export const ReportPage: Screen = () => {
  const [report, setReport] = useState<Report | null>(null);
  const [busy, setBusy] = useState(false);
  const [message, setMessage] = useState("");
  const show = (from: string, to: string) => {
    setBusy(true);
    setMessage("");
    setReport(null);
    request<Report>("GET", `/api/report?from=${encodeURIComponent(from)}&to=${encodeURIComponent(to)}`)
      .then(setReport, (e) => setMessage(asApiError(e).message))
      .finally(() => setBusy(false));
  };
  return (
    <>
      <div className="no-print">
        <PageHead trail={t("Oversight › Audit reports")} title={t("Audit reports")}>
          <span>{t("What the Auditor server stored about a period of at most one year.")}</span>
        </PageHead>
      </div>
      <div className="stack">
        <div className="no-print">
          <Card title={t("Period")}>
            <ReportForm onShow={show} busy={busy} message={message} />
          </Card>
        </div>
        {report && (
          <>
            <div className="no-print"><button type="button" className="btn" onClick={() => window.print()}>{t("Print this report")}</button></div>
            <ReportDocument report={report} />
          </>
        )}
      </div>
    </>
  );
};

// The pages of the Auditor server (FR-AUD-09, FR-DASH-03, FR-ALR-04), after
// docs/04-ui/mockups checks, ledger, alert, incident and audit-log. Each *View
// only draws what the server answered (server/internal/auditor/screens.go).
import { useState, type FormEvent } from "react";
import { alertTitle, caseName, DifferenceTable, type Difference } from "../alerts";
import { asApiError, request, RESET_WORDS, type ResetWhat, type Role } from "../api";
import { ClockRecordsPage, ComparisonReminder } from "../clockRecords";
import { formatDateTime } from "../format";
import { HelpPage } from "../help";
import { Icon } from "../icons";
import { markSaved } from "../leave";
import { ActionButton, type Outcome } from "../motion";
import { MaintenancePage } from "../maintenance";
import { href, ROLE_NAMES } from "../nav";
import type { Screen } from "../pages";
import { ensureSitting, failureText, outcomeUnknown, useLeaveSignal } from "../sign";
import { sign } from "../signer";
import { Banner, Card, Hash, Loaded, Note, PageHead, Table, useLoad } from "../ui";
import { useRefreshed } from "../waiting";
import { ReportPage } from "./report";
import { VerifyPage } from "./verify";

export interface Result {
  time: string;
  result: "match" | "mismatch";
}

interface State {
  last_check: { time: string; type: "quick" | "full"; result: "match" | "mismatch" } | null;
  last_full?: Result | null;
  last_quick?: Result | null;
  last_file_check?: string | null;
  next_full_check: string | null;
  connected: boolean;
  last_comparison: string | null;
  blocks: number;
  latest_root: string;
  blocks_without_receipt: number;
  open_incidents: number;
  clock: { time: string; difference_ms: number } | null;
  /** The month whose comparison with Indian Standard Time is asked for, from the 1st to the 7th. */
  clock_missing?: string;
}

export interface Check {
  time: string;
  type: "quick" | "full";
  blocks: number;
  root_calculated: string;
  root_copy: string;
  result: "match" | "mismatch";
  alert_no?: number;
}

export interface Block {
  n: number;
  time: string;
  case_ref: string;
  action: string;
  signed_by: string;
  prev_code: string;
  code: string;
  received: boolean;
}

export interface Alert {
  no: number;
  time: string;
  kind: string;
  case_ref: string;
  differences: Difference[];
  lines?: { time: string; account: string; address: string; program: string; command: string }[];
  reason?: string;
}

export interface Notice {
  id: number;
  time: string;
  account: string;
  address: string;
  program: string;
  command: string;
}

export interface IncidentLine {
  alert: number;
  case_ref: string;
  since: string;
  released: boolean;
  /** When the hold ended by itself; the two signatures are still missing. */
  ended?: string;
}

export interface Incident extends IncidentLine {
  differences: Difference[];
  record: { account: string; session: string; cause: string; restoration: string } | null;
  signatures: { action: string; user_id: string; role: string }[];
}

export interface Entry {
  source: "main" | "auditor";
  no: number;
  time: string;
  user_id: string;
  role: string;
  ip: string;
  action: string;
  target: string;
  result: string;
}

const roleName = (code: string) => ROLE_NAMES[code as Role] ?? code;
const when = (t: string | null) => (t ? formatDateTime(t) : "–");

/** A card with one figure or word. It appears at once: it can tell of a mismatch or a hold. */
function Figures({ items }: { items: [label: string, value: React.ReactNode][] }) {
  return (
    <dl className="kpis">
      {items.map(([label, value]) => (
        <div className="card still" key={label}>
          <dt>{label}</dt>
          <dd className={typeof value === "number" ? undefined : "word"}>{value}</dd>
        </div>
      ))}
    </dl>
  );
}

const Mismatch = ({ children }: { children: React.ReactNode }) => (
  <span className="status problem"><Icon name="warning" size={16} />{children}</span>
);
const Match = () => <span className="status"><Icon name="check" size={16} />Match</span>;

/** The time of one check and what it found. The full check and the comparison are shown apart: a comparison that
 * matched says nothing about what only the full check looks at. */
const RunOf = ({ run }: { run?: Result | null }) =>
  !run ? <>No check yet</> : <>{when(run.time)} {run.result === "match" ? <Match /> : <Mismatch>Mismatch</Mismatch>}</>;

const lastChecks = (state: State): [string, React.ReactNode][] => [
  ["Last full check", <RunOf run={state.last_full} />],
  ["Last comparison", <RunOf run={state.last_quick} />],
  ["Last finished check of stored files", state.last_file_check ? when(state.last_file_check) : "No check yet"],
];

// ---- Integrity checks

export function ChecksView({ state, checks, onRun }: { state: State; checks: Check[]; onRun?: () => Promise<Outcome> }) {
  return (
    <>
      <PageHead trail="Oversight › Integrity checks" title="Integrity checks">
        <span>Records compared every 30 seconds · full check every hour · this page is read again every 30 seconds</span>
        <ActionButton icon="progress" act={onRun ?? runCheck}>Run check now</ActionButton>
      </PageHead>
      <ComparisonReminder month={state.clock_missing ?? ""} />
      {!state.connected && (
        <Banner icon="warning" title="The main server is not answering">
          No record can be compared with it. Last comparison: {when(state.last_comparison)}. The pages show the
          Auditor's own copy.
        </Banner>
      )}
      <Figures items={[
        ...lastChecks(state),
        ["Next full check", when(state.next_full_check)],
        ["Clock of the main server", !state.clock ? "Not yet reported"
          : `Differs by ${Math.abs(state.clock.difference_ms) / 1000} s (${when(state.clock.time)})`],
        ["Open incidents", state.open_incidents],
      ]} />
      <Card title="Checks, the newest first" note="Run on the Auditor server: chain, signatures, case tables and Merkle root">
        <Table
          label="Integrity checks"
          rows={checks}
          rowKey={(c) => `${c.time} ${c.type}`}
          alert={(c) => c.result !== "match"}
          empty="No check has been run yet."
          columns={[
            { head: "Time", cell: (c) => <span className="mono">{formatDateTime(c.time)}</span> },
            { head: "Type", cell: (c) => (c.type === "full" ? "Full check" : "Comparison") },
            { head: "Blocks", cell: (c) => c.blocks },
            { head: "Root calculated", cell: (c) => <Hash value={c.root_calculated} /> },
            { head: "Auditor's copy", cell: (c) => <Hash value={c.root_copy} /> },
            {
              head: "Result",
              cell: (c) =>
                c.result === "match" ? <Match /> : (
                  <Mismatch>
                    Mismatch{c.alert_no ? <> · <a href={href("alerts", String(c.alert_no))}>Alert {c.alert_no}</a></> : null}
                  </Mismatch>
                ),
            },
          ]}
        />
      </Card>
    </>
  );
}

async function runCheck(): Promise<Outcome> {
  try {
    await request("POST", "/api/checks/run");
    return { ok: true, message: "A full check has been asked for. Its result appears here when it has finished." };
  } catch (e) {
    return { ok: false, message: asApiError(e).message };
  }
}

// ---- Hash-chained ledger

/** The words for the action of a block, as the signing program names them (SDS 10.3). */
const ACTIONS: Record<string, string> = {
  "case.registered": "Case registered", "case.resubmitted": "Case submitted again", "case.rejected": "Case rejected",
  "case.accepted": "Case accepted", "items.assigned": "Items assigned", "item.reassigned": "Change of analyst",
  "items.received": "Items received", "item.imaged": "Item imaged", "item.mismatch": "Fingerprint mismatch",
  "item.not_examined": "Item not examined", "item.seal_accepted": "Work allowed despite a broken seal", "report.signed": "Report signed", "review.approved": "Review approved",
  "review.returned": "Review returned", "report.released": "Report released", "final.returned": "Returned at final review",
  "item.reseal_assigned": "Re-sealing assigned", "items.resealed": "Items re-sealed", "item.kept": "Item kept",
  "items.returned": "Items returned", "case.io_changed": "Change of Investigating Officer",
  "secret.revealed": "Lock PIN revealed", "record.corrected": "Correction of a record",
  "user.proposed": "Proposal of a user change", "user.confirmed": "Confirmation of a user change",
  "hold.placed": "Hold placed", "incident.restored": "Original restored", "hold.released": "Hold released", "hold.ended": "Hold ended by itself, signatures missing",
  "maintenance.opened": "Maintenance window opened", "maintenance.closed": "Maintenance window closed",
  "clock.compared": "Clock compared with Indian Standard Time",
};
const actionWords = (action: string) => ACTIONS[action] ?? action.replaceAll(".", " ").replaceAll("_", " ");

export function LedgerView({ state, blocks, onOlder }: { state: State; blocks: Block[]; onOlder?: () => void }) {
  return (
    <>
      <PageHead trail="Oversight › Hash-chained ledger" title="Hash-chained ledger">
        <span className="held"><Icon name="lock" size={15} />Add-only · a changed or removed block is detected</span>
      </PageHead>
      <Figures items={[
        ["Blocks in ledger", state.blocks],
        ["Latest root", state.latest_root ? <Hash value={state.latest_root} /> : "–"],
        ...lastChecks(state),
        ["Auditor receipts", state.blocks_without_receipt === 0 ? "All received"
          : <Mismatch>{state.blocks_without_receipt} without a receipt</Mismatch>],
      ]} />
      <Card title="Blocks, the newest first" note="Each block holds the code of the block before it">
        <Table
          label="Ledger blocks"
          rows={blocks}
          rowKey={(b) => String(b.n)}
          problem={(b) => !b.received}
          empty="Nothing is in the ledger copy yet."
          columns={[
            { head: "Block", cell: (b) => <span className="mono">#{b.n}</span> },
            { head: "Time", cell: (b) => <span className="mono">{formatDateTime(b.time)}</span> },
            { head: "Case", cell: (b) => <span className="mono">{b.case_ref || "–"}</span> },
            {
              head: "Action",
              cell: (b) => (
                <>
                  {actionWords(b.action)}
                  {!b.received && <span className="sub">No receipt was given</span>}
                </>
              ),
            },
            { head: "Signed by", cell: (b) => (b.signed_by === "auditor-server" ? "Auditor server" : b.signed_by || "No DSC (session)") },
            { head: "Previous code", cell: (b) => <Hash value={b.prev_code} /> },
            { head: "Block code", cell: (b) => <Hash value={b.code} /> },
          ]}
        />
        {onOlder && blocks.length > 0 && blocks[blocks.length - 1]!.n > 1 && (
          <div className="table-more"><span /><button type="button" className="btn" onClick={onOlder}>Show older blocks</button></div>
        )}
      </Card>
    </>
  );
}

// ---- Alerts

export function AlertsView({ alerts, incidents = [], onOlder }: {
  alerts: Alert[];
  incidents?: IncidentLine[];
  onOlder?: () => void;
}) {
  const open = incidents.filter((i) => !i.released);
  return (
    <>
      <PageHead trail="Oversight › Alerts" title="Alerts" />
      {open.length > 0 && (
        <Card title="Open incidents" note="Both officers sign each incident">
          {open.map((i) => (
            <div className="row" key={i.alert}>
              <Icon name="warning" />
              <span className="grow">
                <strong>{caseName(i.case_ref)}</strong>{" "}
                {i.ended ? "work goes on, signatures missing, since" : "on hold since"} {formatDateTime(i.ended ?? i.since)}
              </span>
              <a className="btn" href={href("incident", String(i.alert))}>Incident of alert {i.alert}</a>
            </div>
          ))}
        </Card>
      )}
      <Card title="Alerts, the newest first">
        <Table
          label="Alerts"
          rows={alerts}
          rowKey={(a) => String(a.no)}
          alert={() => true}
          empty="No alerts."
          columns={[
            { head: "Alert", cell: (a) => <a href={href("alerts", String(a.no))}>Alert {a.no}</a> },
            { head: "Time", cell: (a) => <span className="mono">{formatDateTime(a.time)}</span> },
            { head: "What happened", cell: (a) => <Mismatch>{alertTitle(a.kind)}</Mismatch> },
            { head: "Case", cell: (a) => <span className="mono">{a.case_ref || "–"}</span> },
          ]}
        />
        {onOlder && <div className="table-more"><span /><button type="button" className="btn" onClick={onOlder}>Show older alerts</button></div>}
      </Card>
    </>
  );
}

/** A confirmed change of a user, from the Auditor's own copy (FR-ADM-04). */
export interface UserChange {
  block: number;
  at: string;
  user_id: string;
  name: string;
  role: Role;
  active: boolean;
  proposed_by: string;
  confirmed_by: string;
  /** Set when the certificate was replaced: the new one. */
  new_cert_sha256?: string;
  /** Set for a reset of sign-in. */
  reset?: ResetWhat;
  reason?: string;
}

function UserChanges({ changes }: { changes: UserChange[] }) {
  return (
    <Card title="Changes to users" note="Every confirmed change of a user, role or certificate, and every reset of a sign-in, the newest first.">
      <Table
        label="Changes to users"
        rows={changes}
        rowKey={(c) => String(c.block)}
        empty="No changes."
        columns={[
          { head: "Time", cell: (c) => <span className="mono">{formatDateTime(c.at)}</span> },
          { head: "Block", cell: (c) => <span className="mono">#{c.block}</span> },
          { head: "User", cell: (c) => <>{c.name}<span className="sub">{c.user_id}</span></> },
          { head: "Role", cell: (c) => ROLE_NAMES[c.role] },
          { head: "Account", cell: (c) => (c.active ? "Active" : "Deactivated") },
          { head: "Certificate", cell: (c) => c.new_cert_sha256 && <>Certificate replaced<span className="sub mono">SHA-256 {c.new_cert_sha256}</span></> },
          { head: "Reset of sign-in", cell: (c) => c.reset && <>Reset of {RESET_WORDS[c.reset]}<span className="sub">{c.reason}</span></> },
          { head: "Proposed by", cell: (c) => c.proposed_by },
          { head: "Confirmed by", cell: (c) => c.confirmed_by },
        ]}
      />
    </Card>
  );
}

/** The notices of FR-ALR-02: the database work of an administrator that was expected, listed and not alerted. */
export function NoticesView({ notices, changes, onOlder }: { notices: Notice[]; changes?: UserChange[]; onOlder?: () => void }) {
  return (
    <>
      {changes && <UserChanges changes={changes} />}
      <Card title="Database notices" note="Expected database work of an administrator, the newest first. No alert was raised.">
        <Table
          label="Database notices"
          rows={notices}
          rowKey={(n) => String(n.id)}
          empty="No notices."
          columns={[
            { head: "Time", cell: (n) => <span className="mono">{formatDateTime(n.time)}</span> },
            { head: "Account", cell: (n) => n.account },
            { head: "From", cell: (n) => <>{n.address || "on the server itself"}<span className="sub">{n.program}</span></> },
            { head: "Command", cell: (n) => <code className="command">{n.command}</code> },
          ]}
        />
        {onOlder && <div className="table-more"><span /><button type="button" className="btn" onClick={onOlder}>Show older notices</button></div>}
      </Card>
    </>
  );
}

/** `incident` is false for an alert that placed no hold. */
export function AlertView({ alert, incident = true }: { alert: Alert; incident?: boolean }) {
  return (
    <>
      <PageHead trail={`Oversight › Alerts › Alert ${alert.no}`} title={alertTitle(alert.kind)}>
        {incident && <a className="btn primary" href={href("incident", String(alert.no))}>Open incident record</a>}
      </PageHead>
      <Banner icon="warning" title={`Alert ${alert.no} of ${formatDateTime(alert.time)}`}>
        {alert.case_ref ? `Case ${alert.case_ref}. ` : ""}
        {alert.reason ? alert.reason[0]!.toUpperCase() + alert.reason.slice(1) : "The Auditor server raised this alert."}
      </Banner>
      <div className="stack">
        <Card title="Record that differs" note="The Auditor's copy against the main server">
          <DifferenceTable differences={alert.differences} />
        </Card>
        {alert.lines && alert.lines.length > 0 && (
          <Card title="Linked activity" note="From the database command log">
            {alert.lines.map((l, i) => (
              <div className="row" key={i}>
                <Icon name="database" />
                <span className="grow">
                  <code className="command">{l.command}</code>
                  <span className="sub">
                    {formatDateTime(l.time)} · account {l.account} · {l.address || "on the server itself"} · {l.program}
                  </span>
                </span>
              </div>
            ))}
          </Card>
        )}
      </div>
    </>
  );
}

// ---- Incident and release (FR-ALR-04)

/** The server prepares the content, the token signs it, and it goes back unchanged. */
export async function signIncident(alert: number, action: "hold.released", signal: AbortSignal): Promise<Outcome> {
  let sent = false;
  try {
    await ensureSitting(signal);
    const path = `/api/incidents/${alert}`;
    const { content } = await request<{ content: string }>("POST", `${path}/prepare`, { action });
    const { chain, signatures } = await sign([content], signal);
    sent = true;
    await request("POST", `${path}/sign`, { content, chain, signature: signatures[0] ?? "" });
    return { ok: true, message: "Signed. The Lab Manager signs next, on the main server." };
  } catch (e) {
    const saved = outcomeUnknown(e, sent) ? "It is not known whether this was saved. Open the page again." : "Nothing was signed.";
    return { ok: false, message: `${saved} ${failureText(e)}` };
  }
}

// The third entry says which fields must be written. A changed file or a restored server has no database account
// and no session: they stay empty, and the signed record says nothing in their place.
const FIELDS = [
  ["account", "Account used (leave empty when there was none)", false, false],
  ["session", "Session (leave empty when there was none)", false, false],
  ["cause", "Cause", true, true],
  ["restoration", "Restoration: how the original was put back", true, true],
] as const;

function RecordForm({ incident, onSaved }: { incident: Incident; onSaved?: () => void }) {
  const [message, setMessage] = useState("");
  const save = (ev: FormEvent<HTMLFormElement>) => {
    ev.preventDefault();
    const f = new FormData(ev.currentTarget);
    const form = ev.currentTarget;
    const record = Object.fromEntries(FIELDS.map(([name]) => [name, String(f.get(name)).trim()]));
    request("PUT", `/api/incidents/${incident.alert}/record`, record).then(
      () => {
        setMessage("The record is saved.");
        markSaved(form);
        onSaved?.();
      },
      (e) => setMessage(asApiError(e).message),
    );
  };
  return (
    <form className="form one" onSubmit={save}>
      {FIELDS.map(([name, label, long, needed]) => (
        <label className="field" key={name}>
          {label}
          {long ? <textarea name={name} rows={3} required defaultValue={incident.record?.[name]} />
            : <input name={name} required={needed} defaultValue={incident.record?.[name]} />}
        </label>
      ))}
      <button className="btn primary">Save the record</button>
      <p className="action-message" role="status">{message}</p>
    </form>
  );
}

export function IncidentView({ incident, onChanged }: { incident: Incident; onChanged?: () => void }) {
  const [read, setRead] = useState(false);
  const leave = useLeaveSignal();
  const signatureOf = (role: string) => incident.signatures.find((s) => s.action === "hold.released" && s.role === role);
  const scope = incident.case_ref ? `case ${incident.case_ref}` : "the whole ledger";
  const { record } = incident;
  return (
    <>
      <PageHead
        trail={`Oversight › Alerts › Incident of alert ${incident.alert}`}
        title={incident.released ? "Incident · Hold released" : incident.ended ? "Incident · Signatures missing" : "Incident · Release hold"}
      >
        <span className={incident.released ? "status" : "status problem"}>
          <Icon name={incident.released ? "check" : "warning"} size={16} />
          {incident.released ? `The hold of ${scope} was released`
            : incident.ended ? "Work goes on, signatures missing" : `${caseName(incident.case_ref)} is on hold`}
        </span>
        {onChanged && <button type="button" className="btn" onClick={onChanged}>Refresh</button>}
      </PageHead>
      <div className="columns">
        <div className="stack">
          <Card
            title="What happened"
            note={`On hold since ${formatDateTime(incident.since)}${incident.ended ? `. It ended by itself on ${formatDateTime(incident.ended)}` : ""}`}
          >
            <DifferenceTable differences={incident.differences} />
          </Card>
          <Card title="After both have signed">
            <Note icon="check">{incident.ended ? "The incident is closed." : `Work on ${scope} can continue.`}</Note>
            <Note icon="link">The record and both signatures are added to the ledger as a new block.</Note>
          </Card>
        </div>
        <div className="stack">
          <Card title="Incident record" note="Written by the Auditor">
            {record && (
              <dl className="pairs">
                <dt>Account</dt><dd>{record.account || "None"}</dd>
                <dt>Session</dt><dd>{record.session || "None"}</dd>
                <dt>Cause</dt><dd>{record.cause}</dd>
                <dt>Restored</dt><dd>{record.restoration}</dd>
              </dl>
            )}
            {!incident.released && (record ? (
              <details className="more pad">
                <summary>Change the record</summary>
                <RecordForm incident={incident} onSaved={onChanged} />
              </details>
            ) : (
              <RecordForm incident={incident} onSaved={onChanged} />
            ))}
          </Card>
          <Card title="Signatures" note={`Both are needed for ${scope}`}>
            {[["auditor", "Auditor"], ["lab_manager", "Lab Manager"]].map(([role, name]) => {
              const s = signatureOf(role!);
              return (
                <div className="row" key={role}>
                  <span className="tile-icon"><Icon name={s ? "userCheck" : "id"} /></span>
                  <span className="grow">{s ? `${s.user_id} · ${name}` : name}</span>
                  <span className="status">
                    <Icon name={s || incident.released ? "check" : "clock"} size={16} />
                    {s || incident.released ? "Signed" : "Awaiting"}
                  </span>
                </div>
              );
            })}
            {!incident.released && record && !signatureOf("auditor") && (
              <div className="card-foot receipt">
                <label className="confirm">
                  <input type="checkbox" checked={read} onChange={(e) => setRead(e.target.checked)} />
                  I have read this record. I agree that the original is restored and that work may continue.
                </label>
                <ActionButton
                  className="primary wide"
                  icon="usb"
                  signs
                  once
                  disabled={!read}
                  // Nothing is read again here: the answer stays on the screen until the Auditor selects "Refresh".
                  act={() => signIncident(incident.alert, "hold.released", leave())}
                >
                  {incident.ended ? "Sign with DSC" : "Sign with DSC and release the hold"}
                </ActionButton>
              </div>
            )}
          </Card>
        </div>
      </div>
    </>
  );
}

// ---- Audit log

export interface Filters {
  from: string;
  to: string;
  role: string;
  result: string;
}
const NO_FILTERS: Filters = { from: "", to: "", role: "", result: "" };

function Result({ result }: { result: string }) {
  return result === "ok" ? (
    <span className="status"><Icon name="check" size={16} />Completed</span>
  ) : (
    <span className="status problem"><Icon name="ban" size={16} />{result.startsWith("refused") ? "Refused" : result}</span>
  );
}

export function AuditLogView({ entries, filters = NO_FILTERS, onFilter, onOlder }: {
  entries: Entry[];
  filters?: Filters;
  onFilter?: (f: Filters) => void;
  onOlder?: () => void;
}) {
  const [chosen, setChosen] = useState<number>();
  const shown = entries.find((e) => e.no === chosen) ?? entries[0];
  const set = (name: keyof Filters, value: string) => onFilter?.({ ...filters, [name]: value });
  const user = (e: Entry) => e.user_id || "Not signed in";
  return (
    <>
      <PageHead trail="Oversight › Audit log" title="Audit log">
        <span className="held"><Icon name="lock" size={15} />Read only · entries cannot be edited or deleted</span>
      </PageHead>
      <div className="find filters">
        <label>Date from<input type="date" value={filters.from} onChange={(e) => set("from", e.target.value)} /></label>
        <label>Date to<input type="date" value={filters.to} onChange={(e) => set("to", e.target.value)} /></label>
        <label>
          Role
          <select value={filters.role} onChange={(e) => set("role", e.target.value)}>
            <option value="">All roles</option>
            {Object.entries(ROLE_NAMES).map(([code, name]) => <option key={code} value={code}>{name}</option>)}
          </select>
        </label>
        <label>
          Result
          <select value={filters.result} onChange={(e) => set("result", e.target.value)}>
            <option value="">All results</option>
            <option value="ok">Completed</option>
            <option value="refused">Refused</option>
          </select>
        </label>
      </div>
      <div className="columns log">
        <Card title="Entries, the newest first">
          <Table
            label="Audit log"
            rows={entries}
            rowKey={(e) => String(e.no)}
            alert={(e) => e.result !== "ok"}
            empty="No entries."
            columns={[
              {
                head: "Date and time",
                cell: (e) => (
                  <button type="button" className="link mono" aria-pressed={e === shown} onClick={() => setChosen(e.no)}>
                    {formatDateTime(e.time)}
                  </button>
                ),
              },
              { head: "User", cell: (e) => <>{user(e)}<span className="sub">{roleName(e.role)}</span></> },
              { head: "IP address", cell: (e) => <span className="mono">{e.ip || "–"}</span> },
              { head: "Action", cell: (e) => <span className="command">{e.action}{e.target && ` · ${e.target}`}</span> },
              { head: "Result", cell: (e) => <Result result={e.result} /> },
            ]}
          />
          {onOlder && entries.length > 0 && (
            <div className="table-more"><span /><button type="button" className="btn" onClick={onOlder}>Show older entries</button></div>
          )}
        </Card>
        {shown && (
          <Card title="Event details" note={`Entry ${shown.no}`}>
            <dl className="pairs">
              <dt>Date and time</dt><dd className="mono">{formatDateTime(shown.time)}</dd>
              <dt>User</dt><dd>{user(shown)}{shown.role && ` · ${roleName(shown.role)}`}</dd>
              <dt>IP address</dt><dd className="mono">{shown.ip || "–"}</dd>
              <dt>Action</dt><dd className="command">{shown.action}</dd>
              <dt>About</dt><dd>{shown.target || "–"}</dd>
              <dt>Result</dt><dd><Result result={shown.result} /></dd>
              {shown.result.startsWith("refused:") && <><dt>Reason</dt><dd>{shown.result.slice(8).replaceAll("_", " ")}</dd></>}
              <dt>Recorded on</dt><dd>{shown.source === "auditor" ? "Auditor server" : "Main server"}</dd>
            </dl>
            <Note icon="lock">A copy is stored on the Auditor server. Admin accounts have no access.</Note>
          </Card>
        )}
      </div>
    </>
  );
}

// ---- The pages with their data

/** The pages of the checks, the ledger and the alerts change by themselves and are read again. */
const EVERY_MS = 30_000;
const Old = ({ failed }: { failed: boolean }) =>
  failed ? <p className="sub" role="status">This page could not be read again. What it shows may be out of date.</p> : null;

const ChecksPage: Screen = () => {
  const state = useRefreshed<State>("/api/state", EVERY_MS);
  const checks = useRefreshed<{ checks: Check[] }>("/api/checks", EVERY_MS);
  return (
    <>
      <Old failed={state.failed || checks.failed} />
      <Loaded load={state.load} retry={state.again}>
        {(s) => (
          <Loaded load={checks.load} retry={checks.again}>{(d) => <ChecksView state={s} checks={d.checks} />}</Loaded>
        )}
      </Loaded>
    </>
  );
};

const LedgerPage: Screen = () => {
  const [before, setBefore] = useState<number>();
  const state = useRefreshed<State>("/api/state", EVERY_MS);
  const blocks = useRefreshed<{ blocks: Block[] }>(`/api/ledger${before ? `?before=${before}` : ""}`, EVERY_MS);
  return (
    <>
      <Old failed={state.failed || blocks.failed} />
      <Loaded load={state.load} retry={state.again}>
        {(s) => (
          <Loaded load={blocks.load} retry={blocks.again}>
            {(d) => <LedgerView state={s} blocks={d.blocks} onOlder={() => setBefore(d.blocks[d.blocks.length - 1]?.n)} />}
          </Loaded>
        )}
      </Loaded>
    </>
  );
};

const Notices = () => {
  const [before, setBefore] = useState<number>();
  const notices = useRefreshed<{ notices: Notice[]; older: boolean; user_changes?: UserChange[] }>(
    `/api/notices${before ? `?before=${before}` : ""}`, EVERY_MS);
  return (
    <>
      <Old failed={notices.failed} />
      <Loaded load={notices.load} retry={notices.again}>
        {(d) => <NoticesView notices={d.notices} changes={d.user_changes} onOlder={d.older ? () => setBefore(d.notices.at(-1)?.id) : undefined} />}
      </Loaded>
    </>
  );
};

const AlertList: Screen = () => {
  const [before, setBefore] = useState<number>();
  const alerts = useRefreshed<{ alerts: Alert[]; older: boolean }>(
    `/api/alerts${before ? `?before=${before}` : ""}`, EVERY_MS);
  const incidents = useRefreshed<{ incidents: IncidentLine[] }>("/api/incidents", EVERY_MS);
  return (
    <>
      <Old failed={alerts.failed || incidents.failed} />
      <Loaded load={alerts.load} retry={alerts.again}>
        {(a) => (
          <Loaded load={incidents.load} retry={incidents.again}>
            {(i) => (
              <AlertsView alerts={a.alerts} incidents={i.incidents}
                onOlder={a.older ? () => setBefore(a.alerts.at(-1)?.no) : undefined} />
            )}
          </Loaded>
        )}
      </Loaded>
      <Notices />
    </>
  );
};

const OneAlert = ({ no }: { no: string }) => {
  const [alert, retry] = useLoad<Alert>(`/api/alerts/${encodeURIComponent(no)}`);
  const [incidents, retryIncidents] = useLoad<{ incidents: IncidentLine[] }>("/api/incidents");
  return (
    <Loaded load={alert} retry={retry}>
      {(a) => (
        <Loaded load={incidents} retry={retryIncidents}>
          {(i) => <AlertView alert={a} incident={i.incidents.some((x) => x.alert === a.no)} />}
        </Loaded>
      )}
    </Loaded>
  );
};

const AlertsPage: Screen = (props) => (props.loc.ref ? <OneAlert no={props.loc.ref} /> : <AlertList {...props} />);

const IncidentPage: Screen = ({ loc }) => {
  const [incident, retry] = useLoad<Incident>(`/api/incidents/${encodeURIComponent(loc.ref)}`);
  // The key: what was ticked or signed for one case of an incident does not stand for the next.
  return <Loaded load={incident} retry={retry}>{(i) => <IncidentView key={i.case_ref} incident={i} onChanged={retry} />}</Loaded>;
};

const AuditLogPage: Screen = () => {
  const [filters, setFilters] = useState(NO_FILTERS);
  const [before, setBefore] = useState<number>();
  const query = new URLSearchParams(Object.entries(filters).filter(([, v]) => v !== ""));
  if (before) query.set("before", String(before));
  const [entries, retry] = useLoad<{ entries: Entry[] }>(`/api/audit?${query}`);
  return (
    <Loaded load={entries} retry={retry}>
      {(d) => (
        <AuditLogView
          entries={d.entries}
          filters={filters}
          onFilter={(f) => {
            setBefore(undefined);
            setFilters(f);
          }}
          onOlder={() => setBefore(d.entries[d.entries.length - 1]?.no)}
        />
      )}
    </Loaded>
  );
};

// Acting officers are appointments of the main system's officers (FR-AUTH-06); this server has no list of them.
const ActingPage: Screen = () => (
  <>
    <PageHead trail="Home" title="Acting officers" />
    <Card title="Acting officers">
      <Note>Appointments of acting officers are listed and confirmed on the main system.</Note>
    </Card>
  </>
);

export const AUDITOR_SCREENS = {
  help: HelpPage,
  acting: ActingPage,
  checks: ChecksPage,
  ledger: LedgerPage,
  alerts: AlertsPage,
  verify: VerifyPage, "audit-reports": ReportPage,
  maintenance: MaintenancePage,
  "time-comparison": ClockRecordsPage,
  incident: IncidentPage,
  "audit-log": AuditLogPage,
};

// The Super Admin's pages about the system (ui-spec §4.13). No case content (FR-ADM-03).
import type { ReactNode } from "react";
import type { BackupsPage, DiskSpace, HealthPage, LastRun, RolesPage } from "./api";
import { formatDateTime } from "./format";
import { Icon } from "./icons";
import { ROLE_NAMES } from "./nav";
import { Status } from "./status";
import { Banner, Card, Loaded, Note, PageHead, Table, useLoad } from "./ui";

export function RolesView({ data }: { data: RolesPage }) {
  const list = (allowed: boolean, words: string[]) =>
    words.map((text) => (
      <li className={allowed ? "row" : "row denied"} key={text}>
        <Icon name={allowed ? "check" : "ban"} size={17} />
        <span className="grow"><span className="sr-only">{allowed ? "Allowed: " : "Not allowed: "}</span>{text}</span>
      </li>
    ));
  return (
    <>
      <PageHead trail="Administration › Roles" title="Roles" />
      <Note>
        Each user has one role. This page cannot change anything. An Investigating Officer and an Analyst open only their
        own cases. An acting officer may do more for the dates of the appointment.
      </Note>
      <Card title="Needs two persons" note="Nothing is saved with one signature">
        <Table
          label="Actions that need two persons"
          empty="Nothing is listed."
          rows={data.two_persons}
          rowKey={(t) => t.what}
          columns={[
            { head: "Action", cell: (t) => <strong>{t.what}</strong> },
            { head: "Signs first", cell: (t) => ROLE_NAMES[t.first] },
            { head: "Then", cell: (t) => t.then.map((r, i) => <span className="sub-line" key={i}>{ROLE_NAMES[r]}</span>) },
          ]}
        />
      </Card>
      <div className="role-cards">
        {data.roles.map((r) => (
          <Card title={ROLE_NAMES[r.role]} key={r.role} reveal>
            <h3>May</h3>
            <ul>{list(true, r.may.map((m) => m.words))}</ul>
            <h3>May never</h3>
            <ul>{list(false, r.never)}</ul>
          </Card>
        ))}
      </div>
    </>
  );
}

export function RolesScreen() {
  const [load, retry] = useLoad<RolesPage>("/api/roles");
  return <Loaded load={load} retry={retry}>{(d) => <RolesView data={d} />}</Loaded>;
}

const DAY_MS = 24 * 60 * 60 * 1000;

function size(bytes: number): string {
  let [n, unit] = [bytes, 0];
  while (n >= 1000 && unit < 4) [n, unit] = [n / 1000, unit + 1];
  return `${Math.round(n)} ${["bytes", "kB", "MB", "GB", "TB"][unit]}`;
}

const notKnown = <span className="muted">Not known</span>;
const warning = (label: string) => <Status kind="alert" label={label} />;
const space = (d: DiskSpace | null) => (d ? `${size(d.free)} free of ${size(d.total)}` : notKnown);

const figure = (name: string, value: ReactNode) => (
  <div className="pair" key={name}>
    <dt>{name}</dt>
    <dd>{value}</dd>
  </div>
);

export function HealthView({ data }: { data: HealthPage }) {
  const now = Date.parse(data.checked_at);
  const a = data.auditor;
  // The server asks the Auditor the time every minute; 5 minutes without an answer is as long as a receipt may wait.
  const silent = a && now - Date.parse(a.last_contact) > 5 * 60_000;
  const wrong = a && Math.abs(a.difference_ms) > 60_000;
  return (
    <>
      <PageHead trail="Administration › System health" title="System health" />
      <Note>Figures of the main server at {formatDateTime(data.checked_at)} IST. Load the page again for new ones.</Note>
      <div className="stack">
        <Card title="Database and storage">
          <dl className="pairs wide">
            {figure("Database", data.database.reachable ? <Status kind="done" label="Reachable" /> : warning("Cannot be reached"))}
            {figure("Size of the database", data.database.bytes === null ? notKnown : size(data.database.bytes))}
            {figure("Disk of the database", space(data.database_disk))}
            {figure("Disk of the evidence storage", space(data.storage))}
            {figure("Version of the server", data.version ? <span className="mono">{data.version}</span> : notKnown)}
          </dl>
        </Card>
        <Card title="Auditor server">
          <dl className="pairs wide">
            {figure("Last answer",
              !a ? warning("It has not answered since this server started")
              : silent ? warning(`${formatDateTime(a.last_contact)} IST, not since`)
              : `${formatDateTime(a.last_contact)} IST`)}
            {figure("Clock difference at that time",
              !a ? notKnown : wrong ? warning(`${a.difference_ms / 1000} seconds`) : `${a.difference_ms / 1000} seconds`)}
            {figure("Records waiting for a receipt", data.waiting_receipts === null ? notKnown : `${data.waiting_receipts} ${data.waiting_receipts === 1 ? "record" : "records"}`)}
          </dl>
        </Card>
        <Card title="Lists of cancelled certificates" note="The newest of each certifying authority">
          {data.lists === null ? <p className="empty">{notKnown}</p>
          : data.lists.length === 0 ? <p className="empty">{warning("No list is stored")}</p>
          : (
            <dl className="pairs wide">
              {data.lists.map((l) => {
                const days = Math.max(0, Math.floor((now - Date.parse(l.issued)) / DAY_MS));
                const age = `${days} ${days === 1 ? "day" : "days"} old, issued ${formatDateTime(l.issued)} IST`;
                // As the warning at the top of other pages: more than 7 days, or past the date of the next list.
                const old = now - Date.parse(l.issued) > 7 * DAY_MS || now > Date.parse(l.next_due);
                return figure(l.authority, old ? warning(age) : age);
              })}
            </dl>
          )}
        </Card>
      </div>
    </>
  );
}

export function HealthScreen() {
  const [load, retry] = useLoad<HealthPage>("/api/health");
  return <Loaded load={load} retry={retry}>{(d) => <HealthView data={d} />}</Loaded>;
}

const RUN_WORDS: Record<LastRun["state"], string> = {
  ok: "Succeeded",
  failed: "Failed",
  old: "No run in the last 26 hours",
  missing: "No record of a run",
  unreadable: "The record cannot be read",
};

export function BackupsView({ data }: { data: BackupsPage }) {
  const jobs = [
    { name: "Database backup", run: data.backup },
    { name: "Nightly copy of the evidence files", run: data.filecopy },
  ];
  return (
    <>
      <PageHead trail="Administration › Backups" title="Backups" />
      {jobs.some((j) => j.run.state !== "ok") && (
        <Banner icon="warning" title="A nightly run is missing or did not succeed">
          Tell the person who looks after the main server today.
        </Banner>
      )}
      <Note>The main server, at {formatDateTime(data.checked_at)} IST.</Note>
      <div className="stack">
        {jobs.map(({ name, run }) => (
          <Card title={name} key={name}>
            <dl className="pairs wide">
              {figure("Last ended", run.ended ? `${formatDateTime(run.ended)} IST` : notKnown)}
              {figure("Result", <Status kind={run.state === "ok" ? "done" : "alert"} label={RUN_WORDS[run.state]} />)}
            </dl>
          </Card>
        ))}
      </div>
      <Note>
        The backup of the Auditor server is not seen from here: its administrator looks after it. A run that succeeded
        does not show that a backup can be restored. The restore drill shows that.
      </Note>
    </>
  );
}

export function BackupsScreen() {
  const [load, retry] = useLoad<BackupsPage>("/api/backups");
  return <Loaded load={load} retry={retry}>{(d) => <BackupsView data={d} />}</Loaded>;
}

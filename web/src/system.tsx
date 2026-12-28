// The Super Admin's pages about the system (ui-spec §4.13). No case content (FR-ADM-03).
import { t } from "./text";
import { useState, type ReactNode } from "react";
import type { BackupsPage, DiskSpace, HealthPage, LastRun, RolesPage } from "./api";
import { formatDateTime } from "./format";
import { Icon } from "./icons";
import { ROLE_NAMES } from "./nav";
import { Status } from "./status";
import { Banner, Card, Loaded, Note, PageHead, Table, useLoad } from "./ui";

export function RolesView({ data }: { data: RolesPage }) {
  const [chosen, setChosen] = useState<string>(data.roles[0]?.role ?? "");
  const list = (allowed: boolean, words: string[]) =>
    words.map((text) => (
      <li className={allowed ? "row" : "row denied"} key={text}>
        <Icon name={allowed ? "check" : "ban"} size={17} />
        <span className="grow"><span className="sr-only">{allowed ? t("Allowed: ") : t("Not allowed: ")}</span>{text}</span>
      </li>
    ));
  return (
    <>
      <PageHead title={t("Roles")} />
      <Note>
        {t("Each user has one role. This page cannot change anything. An Investigating Officer and an Analyst open only their own cases. An acting officer may do more for the dates of the appointment.")}
      </Note>
      <Card title={t("Needs two persons")} note={t("Nothing is saved with one signature")}>
        <Table
          label={t("Actions that need two persons")}
          empty={t("Nothing is listed.")}
          rows={data.two_persons}
          rowKey={(t) => t.what}
          columns={[
            { head: t("Action"), cell: (rule) => <strong>{rule.what}</strong> },
            { head: t("Signs first"), cell: (rule) => t(ROLE_NAMES[rule.first]) },
            { head: t("Then"), cell: (rule) => rule.then.map((r, i) => <span className="sub-line" key={i}>{t(ROLE_NAMES[r])}</span>) },
          ]}
        />
      </Card>
      <div className="gap" />
      <Card title={t("What a role may do")} action={
        <label className="inline">
          {t("Role")}
          <select value={chosen} onChange={(ev) => setChosen(ev.target.value)}>
            {data.roles.map((r) => <option key={r.role} value={r.role}>{t(ROLE_NAMES[r.role])}</option>)}
          </select>
        </label>
      }>
        {data.roles.map((r) => (
          <div className="two-halves" key={r.role} hidden={r.role !== chosen}>
            <div><h3>{t("May")}</h3><ul>{list(true, r.may.map((may) => may.words))}</ul></div>
            <div><h3>{t("May never")}</h3><ul>{list(false, r.never)}</ul></div>
          </div>
        ))}
      </Card>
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

const notKnown = <span className="muted">{t("Not known")}</span>;
const warning = (label: string) => <Status kind="alert" label={label} />;
const space = (d: DiskSpace | null) => (d ? t("{free} free of {total}", { free: size(d.free), total: size(d.total) }) : notKnown);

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
      <PageHead title={t("System health")} />
      <Note>{t("Figures of the main server at {time} IST. Load the page again for new ones.", { time: formatDateTime(data.checked_at) })}</Note>
      <div className="even">
        <Card title={t("Database and storage")}>
          <dl className="pairs wide">
            {figure(t("Database"), data.database.reachable ? <Status kind="done" label={t("Reachable")} /> : warning(t("Cannot be reached")))}
            {figure(t("Size of the database"), data.database.bytes === null ? notKnown : size(data.database.bytes))}
            {figure(t("Disk of the database"), space(data.database_disk))}
            {figure(t("Disk of the evidence storage"), space(data.storage))}
            {figure(t("Version of the server"), data.version ? <span className="mono">{data.version}</span> : notKnown)}
          </dl>
        </Card>
        <Card title={t("Auditor server")}>
          <dl className="pairs wide">
            {figure(t("Last answer"),
              !a ? warning(t("It has not answered since this server started"))
              : silent ? warning(t("{time} IST, not since", { time: formatDateTime(a.last_contact) }))
              : `${formatDateTime(a.last_contact)} IST`)}
            {figure(t("Clock difference at that time"),
              !a ? notKnown : wrong ? warning(t("{n} seconds", { n: a.difference_ms / 1000 })) : t("{n} seconds", { n: a.difference_ms / 1000 }))}
            {figure(t("Records waiting for a receipt"), data.waiting_receipts === null ? notKnown : t(data.waiting_receipts === 1 ? "{n} record" : "{n} records", { n: data.waiting_receipts }))}
          </dl>
        </Card>
        <Card title={t("Lists of cancelled certificates")} note={t("The newest of each certifying authority")}>
          {data.lists === null ? <p className="empty">{notKnown}</p>
          : data.lists.length === 0 ? <p className="empty">{warning(t("No list is stored"))}</p>
          : (
            <dl className="pairs wide">
              {data.lists.map((l) => {
                const days = Math.max(0, Math.floor((now - Date.parse(l.issued)) / DAY_MS));
                const age = t(days === 1 ? "{n} day old, issued {time} IST" : "{n} days old, issued {time} IST", { n: days, time: formatDateTime(l.issued) });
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
      <PageHead title={t("Backups")} />
      {jobs.some((j) => j.run.state !== "ok") && (
        <Banner icon="warning" title={t("A nightly run is missing or did not succeed")}>
          {t("Tell the person who looks after the main server today.")}
        </Banner>
      )}
      <Note>{t("The main server, at {time} IST.", { time: formatDateTime(data.checked_at) })}</Note>
      <div className="even">
        {jobs.map(({ name, run }) => (
          <Card title={t(name)} key={name}>
            <dl className="pairs wide">
              {figure(t("Last ended"), run.ended ? `${formatDateTime(run.ended)} IST` : notKnown)}
              {figure(t("Result"), <Status kind={run.state === "ok" ? "done" : "alert"} label={t(RUN_WORDS[run.state])} />)}
            </dl>
          </Card>
        ))}
      </div>
      <Note>
        {t("The backup of the Auditor server is not seen from here: its administrator looks after it. A run that succeeded does not show that a backup can be restored. The restore drill shows that.")}
      </Note>
    </>
  );
}

export function BackupsScreen() {
  const [load, retry] = useLoad<BackupsPage>("/api/backups");
  return <Loaded load={load} retry={retry}>{(d) => <BackupsView data={d} />}</Loaded>;
}

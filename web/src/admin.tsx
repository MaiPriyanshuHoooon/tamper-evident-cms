// Super Admin screens (ui-spec §4.1: superadmin, sa-log). No case content.
import { m, t } from "./i18n";
import type { ReactNode } from "react";
import type { UsersPage } from "./api";
import { Icon } from "./icons";
import { ROLE_NAMES } from "./nav";
import { RemindersPanel } from "./reminders";
import { Status } from "./status";
import { Banner, Card, Loaded, Note, PageHead, Table, useLoad } from "./ui";

/** What the server says a waiting change would do (api/lists.go): fixed words, joined by commas. */
export const CHANGES = [m("New user"), m("New name"), m("Activate the account"), m("Deactivate the account"), m("New certificate"),
  m("Reset of password"), m("Reset of authenticator"), m("Reset of password and authenticator")];
export const changeWords = (change: string) =>
  change.split(", ").map((w) => (w.startsWith("New role: ") ? t("New role: {role}", { role: t(w.slice("New role: ".length)) }) : t(w))).join(", ");

const CERTIFICATE = { registered: m("Registered"), change_proposed: m("Change proposed"), none: m("Not registered") };

const PERMISSIONS: [boolean, string][] = [
  [true, m("Manage users and roles, with a second person")],
  [true, m("Monitor servers and backups")],
  [false, m("View cases")],
  [false, m("Add, edit or delete records")],
  [false, m("Approve or sign for an officer")],
  [false, m("View own activity log")],
];

export function UsersView({ data, reminders }: { data: UsersPage; reminders?: ReactNode }) {
  const waiting = data.waiting ?? [];
  const of = (id: string) => waiting.filter((w) => w.user_id === id);
  return (
    <>
      <PageHead trail={t("Administration › Users")} title={t("Users")} />
      {reminders}
      <div className="columns">
        <Card title={t("Users")} note={t("Every change needs two people")}>
          <Table
            label={t("Users")}
            empty={t("There are no users.")}
            rows={data.users}
            rowKey={(u) => u.user_id}
            columns={[
              { head: t("Name"), cell: (u) => <strong>{u.name}</strong> },
              { head: t("Role"), cell: (u) => (ROLE_NAMES[u.role] ? t(ROLE_NAMES[u.role]) : u.role) },
              { head: t("DSC certificate"), cell: (u) => <span className="muted">{CERTIFICATE[of(u.user_id).some((w) => w.new_certificate) ? "change_proposed" : u.certificate === "none" ? "none" : "registered"]}</span> },
              {
                head: t("Status"),
                cell: (u) =>
                  of(u.user_id).length ? <Status kind="waiting" label={t("Awaiting confirmation")} />
                  : u.active ? <Status kind="done" label={t("Active")} />
                  : <Status kind="waiting" label={t("Not active")} />,
              },
            ]}
          />
        </Card>
        <div className="stack">
          <Card title={t("Proposed changes")} note={waiting.length ? t("{n} awaiting confirmation", { n: waiting.length }) : undefined}>
            {!waiting.length && <p className="empty">{t("No change is awaiting confirmation.")}</p>}
            {waiting.map((p, i) => (
              <div key={i}>
                <dl className="pairs">
                  <dt>{t("Officer")}</dt><dd>{p.name} · {ROLE_NAMES[p.role] ? t(ROLE_NAMES[p.role]) : p.role}</dd>
                  <dt>{t("Change")}</dt><dd>{changeWords(p.change)}</dd>
                </dl>
                <div className="row">
                  <span className="grow">{p.proposed_by}<span className="sub">{t("Proposes the change")}</span></span>
                  <Status kind="done" label={t("Signed with DSC")} />
                </div>
                <div className="row">
                  <span className="grow">{t(p.confirmer)}<span className="sub">{t("Confirms the change")}</span></span>
                  <Status kind="waiting" label={t("Awaiting")} />
                </div>
              </div>
            ))}
            {waiting.length > 0 && <Note>{t("Awaiting confirmation. The present record stays in use until then.")}</Note>}
          </Card>
          <Card title={t("Super Admin permissions")} reveal>
            <ul>
              {PERMISSIONS.map(([allowed, text]) => (
                <li className={allowed ? "row" : "row denied"} key={text}>
                  <Icon name={allowed ? "check" : "ban"} size={17} />
                  <span className="grow"><span className="sr-only">{allowed ? t("Allowed: ") : t("Not allowed: ")}</span>{t(text)}</span>
                </li>
              ))}
            </ul>
            <Note icon="eye">{t("Every admin action is recorded on the Auditor server.")}</Note>
          </Card>
        </div>
      </div>
    </>
  );
}

export function UsersScreen() {
  const [load, retry] = useLoad<UsersPage>("/api/users");
  return <Loaded load={load} retry={retry}>{(d) => <UsersView data={d} reminders={<RemindersPanel />} />}</Loaded>;
}

export function ActivityScreen() {
  return (
    <>
      <PageHead trail={t("Account › My activity")} title={t("My activity")} />
      <Banner icon="ban" title={t("Not available to admin accounts")}>
        {t("Admin activity is stored on the Auditor server. It cannot be opened, edited or deleted from here.")}
      </Banner>
      <div className="columns">
        <section className="card held-log">
          <Icon name="lock" size={48} />
          <h2>{t("Your activity log is held by the Auditor")}</h2>
          <p className="sub">{t("Ask the Auditor for a signed copy if you need one.")}</p>
        </section>
        <Card title={t("Recorded for every admin action")}>
          <ul>
            {[m("Date, time and IP address"), m("Page or record requested"), m("Action requested and result"), m("Server and database sessions")].map((what) => (
              <li className="row" key={what}><Icon name="check" size={17} /><span className="grow">{t(what)}</span></li>
            ))}
          </ul>
          <Note icon="eye">{t("Sent to the Auditor server at the same moment.")}</Note>
        </Card>
      </div>
    </>
  );
}

// Super Admin screens (ui-spec §4.1: superadmin, sa-log). No case content.
import type { ReactNode } from "react";
import type { UsersPage } from "./api";
import { Icon } from "./icons";
import { ROLE_NAMES } from "./nav";
import { RemindersPanel } from "./reminders";
import { Status } from "./status";
import { Banner, Card, Loaded, Note, PageHead, Table, useLoad } from "./ui";

const CERTIFICATE = { registered: "Registered", change_proposed: "Change proposed", none: "Not registered" };

const PERMISSIONS: [boolean, string][] = [
  [true, "Manage users and roles, with a second person"],
  [true, "Monitor servers and backups"],
  [false, "View cases"],
  [false, "Add, edit or delete records"],
  [false, "Approve or sign for an officer"],
  [false, "View own activity log"],
];

export function UsersView({ data, reminders }: { data: UsersPage; reminders?: ReactNode }) {
  const waiting = data.waiting ?? [];
  const of = (id: string) => waiting.filter((w) => w.user_id === id);
  return (
    <>
      <PageHead trail="Administration › Users" title="Users" />
      {reminders}
      <div className="columns">
        <Card title="Users" note="Every change needs two people">
          <Table
            label="Users"
            empty="There are no users."
            rows={data.users}
            rowKey={(u) => u.user_id}
            columns={[
              { head: "Name", cell: (u) => <strong>{u.name}</strong> },
              { head: "Role", cell: (u) => ROLE_NAMES[u.role] ?? u.role },
              { head: "DSC certificate", cell: (u) => <span className="muted">{CERTIFICATE[of(u.user_id).some((w) => w.new_certificate) ? "change_proposed" : u.certificate === "none" ? "none" : "registered"]}</span> },
              {
                head: "Status",
                cell: (u) =>
                  of(u.user_id).length ? <Status kind="waiting" label="Awaiting confirmation" />
                  : u.active ? <Status kind="done" label="Active" />
                  : <Status kind="waiting" label="Not active" />,
              },
            ]}
          />
        </Card>
        <div className="stack">
          <Card title="Proposed changes" note={waiting.length ? `${waiting.length} awaiting confirmation` : undefined}>
            {!waiting.length && <p className="empty">No change is awaiting confirmation.</p>}
            {waiting.map((p, i) => (
              <div key={i}>
                <dl className="pairs">
                  <dt>Officer</dt><dd>{p.name} · {ROLE_NAMES[p.role] ?? p.role}</dd>
                  <dt>Change</dt><dd>{p.change}</dd>
                </dl>
                <div className="row">
                  <span className="grow">{p.proposed_by}<span className="sub">Proposes the change</span></span>
                  <Status kind="done" label="Signed with DSC" />
                </div>
                <div className="row">
                  <span className="grow">{p.confirmer}<span className="sub">Confirms the change</span></span>
                  <Status kind="waiting" label="Awaiting" />
                </div>
              </div>
            ))}
            {waiting.length > 0 && <Note>Awaiting confirmation. The present record stays in use until then.</Note>}
          </Card>
          <Card title="Super Admin permissions" reveal>
            <ul>
              {PERMISSIONS.map(([allowed, text]) => (
                <li className={allowed ? "row" : "row denied"} key={text}>
                  <Icon name={allowed ? "check" : "ban"} size={17} />
                  <span className="grow"><span className="sr-only">{allowed ? "Allowed: " : "Not allowed: "}</span>{text}</span>
                </li>
              ))}
            </ul>
            <Note icon="eye">Every admin action is recorded on the Auditor server.</Note>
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
      <PageHead trail="Account › My activity" title="My activity" />
      <Banner icon="ban" title="Not available to admin accounts">
        Admin activity is stored on the Auditor server. It cannot be opened, edited or deleted from here.
      </Banner>
      <div className="columns">
        <section className="card held-log">
          <Icon name="lock" size={48} />
          <h2>Your activity log is held by the Auditor</h2>
          <p className="sub">Ask the Auditor for a signed copy if you need one.</p>
        </section>
        <Card title="Recorded for every admin action">
          <ul>
            {["Date, time and IP address", "Page or record requested", "Action requested and result", "Server and database sessions"].map((t) => (
              <li className="row" key={t}><Icon name="check" size={17} /><span className="grow">{t}</span></li>
            ))}
          </ul>
          <Note icon="eye">Sent to the Auditor server at the same moment.</Note>
        </Card>
      </div>
    </>
  );
}

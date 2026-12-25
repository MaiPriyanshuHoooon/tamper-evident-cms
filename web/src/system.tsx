// The Super Admin's pages about the system (ui-spec §4.13). No case content (FR-ADM-03).
import type { RolesPage } from "./api";
import { Icon } from "./icons";
import { ROLE_NAMES } from "./nav";
import { Card, Loaded, Note, PageHead, Table, useLoad } from "./ui";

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

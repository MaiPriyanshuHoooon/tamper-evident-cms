// Acting officers (FR-AUTH-06, F10.1). The Super Admin proposes that an officer acts for another on given days, or
// that an appointment ends early; a second officer confirms it, as a user change. The server judges the rules.
import { t } from "./text";
import { useState } from "react";
import { prepareActing, prepareActingEnd, type Appointment, type Role, type UsersPage } from "./api";
import { formatDateTime, lastDay } from "./format";
import { ActionButton } from "./motion";
import { ROLE_NAMES } from "./nav";
import { useLeaveSignal } from "./sign";
import { Card, Loaded, Note, PageHead, Table, useLoad } from "./ui";
import { signProposal } from "./userChange";

type Users = UsersPage["users"];

/** Who may act for whom: the own role of the acting officer, by the role acted in. */
const STAND_IN: Partial<Record<Role, Role>> = { lab_manager: "team_lead", team_lead: "analyst" };

const days = (a: Appointment) => t("{from} to {to}", { from: formatDateTime(a.from).slice(0, 11), to: lastDay(a.until) });

function AppointForm({ users }: { users: Users }) {
  const leave = useLeaveSignal();
  const [form, set] = useState({ user_id: "", for: "", from: "", to: "" });
  const active = users.filter((u) => u.active);
  const absent = active.filter((u) => STAND_IN[u.role]);
  const role = STAND_IN[active.find((u) => u.user_id === form.for)?.role ?? "io"];
  const acting = active.filter((u) => (role ? u.role === role : Object.values(STAND_IN).includes(u.role)));
  const options = (list: Users) =>
    list.map((u) => <option key={u.user_id} value={u.user_id}>{u.name} ({t(ROLE_NAMES[u.role])})</option>);
  const complete = acting.some((u) => u.user_id === form.user_id) && form.for && form.from && form.to;
  return (
    <Card title={t("Appoint an acting officer")} note={t("A second officer confirms it")}>
      <div className="form four">
        <label className="field must">
          {t("Officer who is away")}
          <select required value={form.for} onChange={(ev) => set({ ...form, for: ev.target.value })}>
            <option value="">{t("Choose the officer")}</option>
            {options(absent)}
          </select>
        </label>
        <label className="field must">
          {t("Acting officer")}
          <select required value={form.user_id} onChange={(ev) => set({ ...form, user_id: ev.target.value })}>
            <option value="">{t("Choose the officer")}</option>
            {options(acting)}
          </select>
        </label>
        <label className="field must">
          {t("First day")}
          <input type="date" required value={form.from} onChange={(ev) => set({ ...form, from: ev.target.value })} />
        </label>
        <label className="field must">
          {t("Last day")}
          <input type="date" required value={form.to} onChange={(ev) => set({ ...form, to: ev.target.value })} />
        </label>
      </div>
      <Note>
        {t("A Team Lead acts for the Lab Manager; an Analyst acts for a Team Lead. The first day is today or later. The days are days in India. The acting officer gets the rights when the second officer confirms, not earlier. The appointment ends by itself.")}
      </Note>
      <div className="card-foot">
        <ActionButton className="primary" icon="usb" signs once disabled={!complete} resetKey={JSON.stringify(form)}
          act={() => signProposal(() => prepareActing(form), leave())}>{t("Sign")}</ActionButton>
      </div>
    </Card>
  );
}

function EndEarly({ appointment }: { appointment: Appointment }) {
  const leave = useLeaveSignal();
  return (
    <ActionButton signs once act={() => signProposal(() => prepareActingEnd(appointment.proposal), leave())}>
      {t("End early")}<span className="sr-only">{t(": {name} for {other}", { name: appointment.name, other: appointment.for_name })}</span>
    </ActionButton>
  );
}

/** The answer of GET /api/acting. A waiting row has the proposal of the new appointment or of the early end. */
export interface Acting {
  appointments: Appointment[];
  waiting?: (Appointment & { ends?: boolean })[];
}

export function ActingView({ role, data, users }: { role: Role; data: Acting; users: Users }) {
  const admin = role === "super_admin";
  return (
    <>
      <PageHead title={t("Acting officers")} />
      <div className="stack">
        <Card title={t("Appointments in force or to come")}>
          <Table
            label={t("Appointments of acting officers")}
            empty={t("No officer is appointed to act for another.")}
            rows={data.appointments}
            rowKey={(a) => a.proposal}
            columns={[
              { head: t("Acting officer"), cell: (a: Appointment) => <strong>{a.name}</strong> },
              { head: t("For"), cell: (a) => a.for_name },
              { head: t("In the role"), cell: (a) => (ROLE_NAMES[a.role] ? t(ROLE_NAMES[a.role]) : a.role) },
              { head: t("Days"), cell: days },
              ...(admin ? [{ head: t("Early end"), cell: (a: Appointment) => <EndEarly appointment={a} /> }] : []),
            ]}
          />
          <Note>
            {admin
              ? t("An early end takes effect when a second officer confirms it.")
              : t("A proposal that waits for you is in the bell at the top of the page.")}
          </Note>
        </Card>
        {!!data.waiting?.length && (
          <Card title={t("Waiting for confirmation")} note={t("Not in force until a second officer confirms it")}>
            <Table
              label={t("Proposals that wait for confirmation")}
              empty=""
              rows={data.waiting}
              rowKey={(a) => a.proposal}
              columns={[
                { head: t("Proposal"), cell: (a) => (a.ends ? t("Early end") : t("New appointment")) },
                { head: t("Acting officer"), cell: (a) => <strong>{a.name}</strong> },
                { head: t("For"), cell: (a) => a.for_name },
                { head: t("In the role"), cell: (a) => (ROLE_NAMES[a.role] ? t(ROLE_NAMES[a.role]) : a.role) },
                { head: t("Days"), cell: days },
              ]}
            />
          </Card>
        )}
        {admin && <AppointForm users={users} />}
      </div>
    </>
  );
}

function AdminActing({ data }: { data: Acting }) {
  const [load, retry] = useLoad<UsersPage>("/api/users");
  return <Loaded load={load} retry={retry}>{(d) => <ActingView role="super_admin" data={data} users={d.users} />}</Loaded>;
}

export function ActingScreen({ role }: { role: Role }) {
  const [load, retry] = useLoad<Acting>("/api/acting");
  return (
    <Loaded load={load} retry={retry}>
      {(d) => (role === "super_admin" ? <AdminActing data={d} /> : <ActingView role={role} data={d} users={[]} />)}
    </Loaded>
  );
}

// Role dashboards (ui-spec §4.1: io-dash, labmanager, tl-dash, an-dash).
import { t } from "./text";
import { useState } from "react";
import type { Analyst, AnalystDashboard, IoDashboard, LabManagerDashboard, Priority, TeamLeadDashboard } from "./api";
import { formatDate, formatDateTime, formatToday, initials } from "./format";
import { dueColumn, heldTitle } from "./forms";
import { Icon } from "./icons";
import { ActionButton } from "./motion";
import { href, type PageId } from "./nav";
import { HeldPin, RevealPin } from "./reveal";
import { downloadReport, SignButton, useLeaveSignal, type Signable } from "./sign";
import { caseStatus, isProblem, itemStatus, Status, type StatusValue } from "./status";
import { Banner, Card, Kpis, Loaded, Note, PageHead, Table, useLoad } from "./ui";

const PRIORITY: Record<Priority, string> = { critical: "Critical", urgent: "Urgent", routine: "Routine" };
export const priority = (p?: Priority) => (p ? t(PRIORITY[p]) : "—");

/** Rows that a long table never leaves out: problem states, and a case returned to the IO, which waits for them. */
const keepCase = (c: { status: string }) => c.status === "rejected" || isProblem(caseStatus(c.status).kind);

function OpenBar({ value, max }: { value: number; max: number }) {
  return <span className="bar" aria-hidden="true"><span style={{ width: `${(value / max) * 100}%` }} /></span>;
}
const barMax = (analysts: Analyst[]) => Math.max(8, ...analysts.map((a) => a.open_items));

/** The report is collected only through the signing program, never by a link of the browser (FR-AUD-12). */
function ReportDownload({ caseRef }: { caseRef: string }) {
  const leave = useLeaveSignal();
  return (
    <ActionButton icon="usb" resetKey={caseRef} act={() => downloadReport(caseRef, leave())}>
      {t("Download")}<span className="sr-only">{" "}{t("report of case {ref}", { ref: caseRef })}</span>
    </ActionButton>
  );
}

const alertHeading = (a: { case_ref: string; unknown?: boolean; ended?: boolean }) =>
  a.unknown ? t("Integrity alerts cannot be shown")
    : a.ended ? t("Integrity alert · Work goes on, signatures missing")
    : a.case_ref ? t("Integrity alert · Case {ref} is on hold", { ref: a.case_ref })
    : t("Integrity alert · The whole ledger is on hold");

/** On the dashboards that show no alerts: while the Auditor server is silent, "not on hold" may be wrong (M5 S5). */
export const HoldsNotKnown = ({ alert }: { alert?: LabManagerDashboard["alert"] }) =>
  alert?.unknown ? <Banner icon="warning" title={alertHeading(alert)}>{alert.detail}</Banner> : null;

/* The three lists that also have a page of their own (F5.18). The dashboard and the page draw them with the same
   part, from the same answer of the server. */

function CollectCard({ items }: { items: IoDashboard["collect"] }) {
  return (
    <Card title={t("Items to collect")} note={t("Sign for receipt")} reveal>
      {items.length === 0 && <p className="empty">{t("There are no items to collect.")}</p>}
      <ul>
        {items.map((i) => (
          <li className="row" key={`${i.case_ref} ${i.mark}`}>
            <span className="tile-icon"><Icon name="package" /></span>
            <span className="grow">
              <a href={href("return", i.case_ref)}>{i.case_ref} · {t("Item {mark}, {description}", { mark: i.mark, description: i.description })}</a>
              <span className="sub">{i.note}</span>
            </span>
          </li>
        ))}
      </ul>
    </Card>
  );
}

const managerStatus = (c: { status: string; on_hold: boolean }): StatusValue =>
  c.status === "resealed" && !c.on_hold ? { kind: "waiting", label: t("Awaiting return of items") } : caseStatus(c.status, c.on_hold);

function CasesCard({ title, cases }: { title: string; cases: LabManagerDashboard["cases"] }) {
  return (
    <Card title={title} note={t("Sorted by approved priority, then legal due date")}>
      <Table
        label={title}
        empty={t("There are no cases.")}
        rows={cases}
        rowKey={(c) => c.case_ref}
        alert={(c) => c.on_hold}
        problem={keepCase}
        columns={[
          { head: t("Case"), cell: (c) => <a className="mono" href={href("custody", c.case_ref)}>{c.case_ref}</a> },
          { head: t("Title"), cell: (c) => <strong>{c.title}</strong> },
          { head: t("Requested"), cell: (c) => <span className="muted">{priority(c.requested)}</span> },
          { head: t("Approved"), cell: (c) => priority(c.approved), filter: (c) => priority(c.approved) },
          dueColumn<LabManagerDashboard["cases"][number]>(),
          { head: t("Analysts"), cell: (c) => c.analysts.join(", ") || "—", filter: (c) => c.analysts },
          {
            head: t("Status"),
            cell: (c) => <Status {...managerStatus(c)} />,
            filter: (c) => managerStatus(c).label,
          },
          { head: t("Open"), cell: (c) => <ManagerStep {...c} /> },
        ]}
      />
    </Card>
  );
}

function AnalystsCard({ analysts }: { analysts: Analyst[] }) {
  const max = barMax(analysts);
  return (
    <Card title={t("Analysts' open items")} note={t("Open items")} reveal across>
      {analysts.length === 0 && <p className="empty">{t("There are no analysts.")}</p>}
      <ul>
        {analysts.map((a) => (
          <li className="row" key={a.user_id}>
            <span className="tile-icon" aria-hidden="true">{initials(a.name)}</span>
            <span className="grow">{a.name}</span>
            <OpenBar value={a.open_items} max={max} />
            <span className="mono">{a.open_items}</span>
          </li>
        ))}
      </ul>
    </Card>
  );
}

export function CollectView({ data }: { data: IoDashboard }) {
  return (
    <>
      <PageHead title={t("Items to collect")} />
      <HoldsNotKnown alert={data.alert} />
      <CollectCard items={data.collect} />
    </>
  );
}

export function PriorityQueueView({ data }: { data: LabManagerDashboard }) {
  return (
    <>
      <PageHead title={t("Priority queue")} />
      <HoldsNotKnown alert={data.alert} />
      <CasesCard title={t("Cases")} cases={data.cases} />
    </>
  );
}

export function AnalystItemsView({ data }: { data: LabManagerDashboard }) {
  return (
    <>
      <PageHead title={t("Analysts' open items")} />
      <AnalystsCard analysts={data.analysts} />
    </>
  );
}

export function IoDashboardView({ data }: { data: IoDashboard }) {
  return (
    <>
      <PageHead title={t("Dashboard")} />
      <HoldsNotKnown alert={data.alert} />
      <Kpis items={[[t("Open cases"), data.open_cases], [t("On hold"), data.on_hold, true], [t("Returned to me"), data.returned_to_me], [t("Items to collect"), data.items_to_collect]]} />
      <div className="stack">
        <Card title={t("My cases")} note={t("Sorted by priority, then legal due date")}>
          <Table
            label={t("My cases")}
            empty={t("You have no cases.")}
            rows={data.cases}
            rowKey={(c) => c.case_ref}
            alert={(c) => c.on_hold}
            problem={keepCase}
            columns={[
              { head: t("Case"), cell: (c) => <a className="mono" href={href("custody", c.case_ref)}>{c.case_ref}</a> },
              { head: t("Title"), cell: (c) => <strong>{c.title}</strong> },
              { head: t("Priority"), cell: (c) => priority(c.priority), filter: (c) => priority(c.priority) },
              dueColumn<IoDashboard["cases"][number]>(),
              {
                head: t("Status"),
                cell: (c) => {
                  const s = caseStatus(c.status, c.on_hold);
                  return (
                    <>
                      <Status kind={s.kind} label={c.note ? `${s.label}: ${c.note}` : s.label} />
                      {c.reopened && <span className="sub">{t("Reopened for an amended report")}</span>}
                    </>
                  );
                },
                filter: (c) => caseStatus(c.status, c.on_hold).label,
              },
            ]}
          />
        </Card>
        <div className="even">
          <CollectCard items={data.collect} />
          <Card title={t("Reports ready")} note={t("Signed by the laboratory")} reveal>
            {data.reports.length === 0 && <p className="empty">{t("No reports are ready.")}</p>}
            <ul>
              {data.reports.map((r) => (
                <li className="row report-row" key={`${r.case_ref} ${r.kind}`}>
                  <span className="tile-icon"><Icon name="certificate" /></span>
                  <span className="grow">
                    {r.case_ref} · {r.kind === "report" ? t("Report") : t("Court package")}
                    <span className="sub">{t("Released {time}", { time: formatDateTime(r.released_at) })}</span>
                  </span>
                  {r.kind === "report" && !data.cases.some((c) => c.case_ref === r.case_ref && c.on_hold) && <ReportDownload caseRef={r.case_ref} />}
                </li>
              ))}
            </ul>
            {data.reports.length > 0 && <Note>{t("The signing program checks each report with the Auditor server before it saves it.")}</Note>}
          </Card>
        </div>
      </div>
    </>
  );
}

/** The page where the Lab Manager takes the next step on a case. */
function ManagerStep({ case_ref, status }: { case_ref: string; status: string }) {
  const step: [PageId, string] | null =
    status === "submitted" ? ["incoming", "Accept or reject"]
    : status === "final_review" ? ["final-review", "Final review"]
    : status === "closed" ? ["case-items", "Reopen"]
    : status === "erased" ? ["case-items", "Erasure"]
    : status === "rejected" ? null
    : ["case-items", "Items"];
  return step ? <a href={href(step[0], case_ref)}>{t(step[1])}<span className="sr-only"> {case_ref}</span></a> : null;
}

export function LabManagerDashboardView({ data, now }: { data: LabManagerDashboard; now: Date }) {
  return (
    <>
      <PageHead title={t("Dashboard")}>
        <span>{formatToday(now)}</span>
      </PageHead>
      {data.alert && (
        <Banner icon="warning" title={alertHeading(data.alert)} right={<a className="btn" href={href("alerts")}>{t("Alerts")}</a>}>
          {data.alert.detail}
        </Banner>
      )}
      <Kpis items={[[t("Awaiting acceptance"), data.awaiting_acceptance], [t("Awaiting final review"), data.awaiting_final_review], [t("On hold"), data.on_hold, true], [t("Awaiting return of items"), data.awaiting_return]]} />
      <div className="stack">
        <CasesCard title={t("Cases")} cases={data.cases} />
        <AnalystsCard analysts={data.analysts} />
      </div>
    </>
  );
}

/** Chosen analyst for each item, keyed by case and mark. */
export type Picks = Record<string, string>;
export const pickKey = (case_ref: string, mark: string) => `${case_ref} ${mark}`;

/** One signed block for each case (SDS §10.3). Cases with no choice, and cases on hold, are left out. */
export function assignActions(assign: TeamLeadDashboard["assign"], picks: Picks): Signable[] {
  return assign.filter((c) => !c.on_hold).flatMap((c) => {
    const assignments = c.items.flatMap((i) => {
      const analyst = picks[pickKey(c.case_ref, i.mark)];
      return analyst ? [{ mark: i.mark, analyst }] : [];
    });
    const data = { items: assignments.map((a) => a.mark), assignments };
    return assignments.length ? [{ action: "items.assigned", case_ref: c.case_ref, data }] : [];
  });
}

/** The Team Lead's first page: what waits and where. The work of assigning is on its own page. */
export function TeamLeadDashboardView({ data }: { data: TeamLeadDashboard }) {
  type Case = TeamLeadDashboard["assign"][number];
  type Reviewed = NonNullable<TeamLeadDashboard["review"]>[number];
  return (
    <>
      <PageHead title={t("Dashboard")} />
      <HoldsNotKnown alert={data.alert} />
      <Kpis items={[[t("Cases awaiting assignment"), data.awaiting_assignment], [t("Cases in examination"), data.in_examination], [t("Awaiting my review"), data.awaiting_review], [t("Returned for changes"), data.returned]]} />
      <div className="stack">
        <Card title={t("Cases to assign")} note={t("Sorted by priority, then legal due date")}>
          <Table
            fixed
            label={t("Cases to assign")}
            empty={t("No case is awaiting assignment.")}
            rows={data.assign}
            rowKey={(c) => c.case_ref}
            alert={(c) => !!c.on_hold}
            columns={[
              { head: t("Case"), cell: (c) => <span className="mono">{c.case_ref}</span> },
              { head: t("Title"), cell: (c) => <strong>{c.title}</strong> },
              { head: t("Priority"), cell: (c) => priority(c.priority), filter: (c) => priority(c.priority) },
              dueColumn<Case>(),
              { head: t("Items"), cell: (c) => c.items.length },
              { head: t("Open"), cell: (c) => (c.on_hold ? <Status {...caseStatus("accepted", true)} /> : <a href={href("assign")}>{t("Assign analyst")}<span className="sr-only"> {c.case_ref}</span></a>) },
            ]}
          />
        </Card>
        <Card title={t("Awaiting my review")}>
          <Table
            fixed
            label={t("Awaiting my review")}
            empty={t("No case is waiting for your review.")}
            rows={data.review ?? []}
            rowKey={(c) => c.case_ref}
            alert={(c) => !!c.on_hold}
            columns={[
              { head: t("Case"), cell: (c) => <span className="mono">{c.case_ref}</span> },
              { head: t("Title"), cell: heldTitle },
              { head: t("Priority"), cell: (c) => priority(c.priority), filter: (c) => priority(c.priority) },
              dueColumn<Reviewed>(),
              { head: t("Open"), cell: (c) => <a href={href("technical-review", c.case_ref)}>{t("Review")}<span className="sr-only"> {c.case_ref}</span></a> },
            ]}
          />
        </Card>
        <AnalystsCard analysts={data.analysts} />
      </div>
    </>
  );
}

export function AssignView({ data, picks, onPick }: { data: TeamLeadDashboard; picks: Picks; onPick: (key: string, analyst: string) => void }) {
  const max = barMax(data.analysts);
  const selected = (userId: string) =>
    data.assign.filter((c) => !c.on_hold).flatMap((c) =>
      c.items.filter((i) => picks[pickKey(c.case_ref, i.mark)] === userId).map((i) => (data.assign.length > 1 ? `${c.case_ref} ${i.mark}` : t("Item {mark}", { mark: i.mark }))),
    );
  return (
    <>
      <PageHead title={t("Assign analyst")}>
        {data.assign.length === 1 && data.assign[0] && (
          <span>{t("Case {ref} · accepted by the Lab Manager on {time}", { ref: data.assign[0].case_ref, time: formatDateTime(data.assign[0].accepted_at) })}</span>
        )}
      </PageHead>
      <HoldsNotKnown alert={data.alert} />
      <div className="stack">
          {data.assign.length === 0 && (
            <Card title={t("Cases to assign")}>
              <p className="empty">{t("No case is awaiting assignment.")}</p>
            </Card>
          )}
          {data.assign.map((c) => (
            <Card reveal={!c.on_hold} key={c.case_ref} title={t("Case {ref} · {title}", { ref: c.case_ref, title: c.title })} note={[t("Priority: {priority}", { priority: t(PRIORITY[c.priority]) }),
              c.due_date && t("Legal due date {date}", { date: formatDate(c.due_date) }), c.overdue && t("Overdue")].filter(Boolean).join(" · ")}>
              {c.on_hold && <p><Status {...caseStatus("accepted", true)} /></p>}
              <ul>
                {c.items.map((i) => {
                  const key = pickKey(c.case_ref, i.mark);
                  return (
                    <li className="row" key={i.mark}>
                      <span className="tile-icon"><Icon name={i.type === "computer" ? "laptop" : i.type === "mobile" ? "mobile" : "package"} /></span>
                      <span className="grow">
                        {t("Item {mark}", { mark: i.mark })}
                        <span className="sub">{i.description}</span>
                      </span>
                      <select aria-label={t("Analyst for item {mark} of case {ref}", { mark: i.mark, ref: c.case_ref })} disabled={c.on_hold} value={c.on_hold ? "" : (picks[key] ?? "")} onChange={(ev) => onPick(key, ev.target.value)}>
                        <option value="">{t("Choose analyst")}</option>
                        {data.analysts.map((a) => <option key={a.user_id} value={a.user_id}>{a.name} ({a.user_id})</option>)}
                      </select>
                    </li>
                  );
                })}
              </ul>
            </Card>
          ))}
          {data.assign.length > 0 && (
            <section className="card pad">
              <Note icon="eye">{t("You will do the technical review. The reviewer is never the author of a report, so you cannot be chosen as an analyst here.")}</Note>
              <SignButton wide actions={assignActions(data.assign, picks)} disabled={assignActions(data.assign, picks).length === 0} />
              <p className="sub">{t("One click signs all chosen items. Each case gets its own signed block.")}</p>
            </section>
          )}
        <Card title={t("Analysts available")} note={t("Open items")}>
          <Table
            label={t("Analysts available")}
            empty={t("There are no analysts.")}
            rows={data.analysts}
            rowKey={(a) => a.user_id}
            columns={[
              { head: t("Analyst"), cell: (a) => `${a.name} (${a.user_id})` },
              { head: t("Open items"), cell: (a) => <><span className="mono">{a.open_items}</span> <OpenBar value={a.open_items} max={max} /></> },
              { head: t("Selected for"), cell: (a) => <strong>{selected(a.user_id).join(", ")}</strong> },
            ]}
          />
        </Card>
      </div>
    </>
  );
}

export function AnalystDashboardView({ data, now }: { data: AnalystDashboard; now: Date }) {
  const next = data.next;
  return (
    <>
      <PageHead title={t("My queue")}>
        <span>{formatToday(now)}</span>
      </PageHead>
      <HoldsNotKnown alert={data.alert} />
      <Kpis items={[[t("Items with me"), data.items_with_me], [t("Critical"), data.critical], [t("On hold"), data.on_hold, true], [t("Returned by reviewer"), data.returned]]} />
      <div className="stack">
          <Card title={t("My items")} note={t("Sorted by priority, then legal due date")}>
            <Table
              label={t("My items")}
              empty={t("No items are assigned to you.")}
              rows={data.items}
              rowKey={(i) => `${i.case_ref} ${i.mark}`}
              alert={(i) => i.on_hold}
              problem={(i) => isProblem(itemStatus(i.status).kind)}
              columns={[
                { head: t("Case"), cell: (i) => <a className="mono" href={href("custody", i.case_ref)}>{i.case_ref}</a> },
                { head: t("Item"), cell: (i) => <span className="mono">{i.mark}</span> },
                { head: t("Description"), cell: (i) => <a href={href(i.status === "assigned" ? "receive" : "examinations", i.case_ref)}>{i.description}</a> },
                { head: t("Priority"), cell: (i) => priority(i.priority), filter: (i) => priority(i.priority) },
                dueColumn<AnalystDashboard["items"][number]>(),
                { head: t("Status"), cell: (i) => <Status {...itemStatus(i.status, i.on_hold)} />, filter: (i) => itemStatus(i.status, i.on_hold).label },
              ]}
            />
          </Card>
          {data.items.filter((i) => i.reveal).map((i) => (
            <Card key={`${i.case_ref} ${i.mark}`} title={t("Lock PIN · {ref}, item {mark}", { ref: i.case_ref, mark: i.mark })}>
              <RevealPin caseRef={i.case_ref} mark={i.mark} />
            </Card>
          ))}
          {next?.lock_held && !data.items.some((i) => i.reveal && i.case_ref === next.case_ref && i.mark === next.mark) && (
            <Card title={t("Lock PIN · {ref}, item {mark}", { ref: next.case_ref, mark: next.mark })}>
              <HeldPin />
            </Card>
          )}
        <Card title={next ? t("Next step · {ref}, item {mark}", { ref: next.case_ref, mark: next.mark }) : t("Next step")} across>
          {!next && <p className="empty">{t("There is no next step.")}</p>}
          <ol>
            {next?.steps.map((s) => (
              <li className={`row check-${s.state}`} key={s.label}>
                <Icon name={s.state === "done" ? "check" : s.state === "current" ? "progress" : "clock"} size={17} />
                <span className="grow">
                  {s.label}
                  <span className="sr-only">{s.state === "done" ? t(" (done)") : s.state === "current" ? t(" (in progress)") : t(" (to do)")}</span>
                  {s.at && <span className="sub">{formatDateTime(s.at)}</span>}
                  {s.hint && <span className="sub">{s.hint}</span>}
                </span>
              </li>
            ))}
          </ol>
        </Card>
      </div>
    </>
  );
}

export function IoDashboardScreen() {
  const [load, retry] = useLoad<IoDashboard>("/api/dashboard");
  return <Loaded load={load} retry={retry}>{(d) => <IoDashboardView data={d} />}</Loaded>;
}
export function LabManagerDashboardScreen() {
  const [load, retry] = useLoad<LabManagerDashboard>("/api/dashboard");
  return <Loaded load={load} retry={retry}>{(d) => <LabManagerDashboardView data={d} now={new Date()} />}</Loaded>;
}
export function TeamLeadDashboardScreen() {
  const [load, retry] = useLoad<TeamLeadDashboard>("/api/dashboard");
  return <Loaded load={load} retry={retry}>{(d) => <TeamLeadDashboardView data={d} />}</Loaded>;
}
export function AssignScreen({ path }: { path: string }) {
  const [load, retry] = useLoad<TeamLeadDashboard>(path);
  const [picks, setPicks] = useState<Picks>({});
  return <Loaded load={load} retry={retry}>{(d) => <AssignView data={d} picks={picks} onPick={(k, a) => setPicks((p) => ({ ...p, [k]: a }))} />}</Loaded>;
}
export function AnalystDashboardScreen() {
  const [load, retry] = useLoad<AnalystDashboard>("/api/dashboard");
  return <Loaded load={load} retry={retry}>{(d) => <AnalystDashboardView data={d} now={new Date()} />}</Loaded>;
}

export function CollectScreen() {
  const [load, retry] = useLoad<IoDashboard>("/api/dashboard");
  return <Loaded load={load} retry={retry}>{(d) => <CollectView data={d} />}</Loaded>;
}
export function PriorityQueueScreen({ path }: { path: string }) {
  const [load, retry] = useLoad<LabManagerDashboard>(path);
  return <Loaded load={load} retry={retry}>{(d) => <PriorityQueueView data={d} />}</Loaded>;
}
export function AnalystItemsScreen() {
  const [load, retry] = useLoad<LabManagerDashboard>("/api/dashboard");
  return <Loaded load={load} retry={retry}>{(d) => <AnalystItemsView data={d} />}</Loaded>;
}

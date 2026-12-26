// Role dashboards (ui-spec §4.1: io-dash, labmanager, tl-dash, an-dash).
import { useState, type ReactNode } from "react";
import type { Analyst, AnalystDashboard, IoDashboard, LabManagerDashboard, Priority, TeamLeadDashboard } from "./api";
import { formatDate, formatDateTime, formatToday, initials } from "./format";
import { Icon } from "./icons";
import { ActionButton } from "./motion";
import { href, type PageId } from "./nav";
import { HeldPin, RevealPin } from "./reveal";
import { downloadReport, SignButton, useLeaveSignal, type Signable } from "./sign";
import { caseStatus, isProblem, itemStatus, Status } from "./status";
import { Banner, Card, Kpis, Loaded, Note, PageHead, Table, useLoad } from "./ui";
import { WaitingPanel } from "./waiting";

const PRIORITY: Record<Priority, string> = { critical: "Critical", urgent: "Urgent", routine: "Routine" };
export const priority = (p?: Priority) => (p ? PRIORITY[p] : "—");
export const due = (d?: string) => (d ? formatDate(d) : "—");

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
      Download<span className="sr-only"> report of case {caseRef}</span>
    </ActionButton>
  );
}

const alertHeading = (a: { case_ref: string; unknown?: boolean; ended?: boolean }) =>
  a.unknown ? "Integrity alerts cannot be shown"
    : a.ended ? "Integrity alert · Work goes on, signatures missing"
    : a.case_ref ? `Integrity alert · Case ${a.case_ref} is on hold`
    : "Integrity alert · The whole ledger is on hold";

/** On the dashboards that show no alerts: while the Auditor server is silent, "not on hold" may be wrong (M5 S5). */
export const HoldsNotKnown = ({ alert }: { alert?: LabManagerDashboard["alert"] }) =>
  alert?.unknown ? <Banner icon="warning" title={alertHeading(alert)}>{alert.detail}</Banner> : null;

/* The three lists that also have a page of their own (F5.18). The dashboard and the page draw them with the same
   part, from the same answer of the server. */

function CollectCard({ items }: { items: IoDashboard["collect"] }) {
  return (
    <Card title="Items to collect" note="Sign for receipt" reveal>
      {items.length === 0 && <p className="empty">There are no items to collect.</p>}
      <ul>
        {items.map((i) => (
          <li className="row" key={`${i.case_ref} ${i.mark}`}>
            <span className="tile-icon"><Icon name="package" /></span>
            <span className="grow">
              <a href={href("return", i.case_ref)}>{i.case_ref} · Item {i.mark}, {i.description}</a>
              <span className="sub">{i.note}</span>
            </span>
          </li>
        ))}
      </ul>
    </Card>
  );
}

function CasesCard({ title, cases }: { title: string; cases: LabManagerDashboard["cases"] }) {
  return (
    <Card title={title} note="Sorted by approved priority, then legal due date">
      <Table
        label={title}
        empty="There are no cases."
        rows={cases}
        rowKey={(c) => c.case_ref}
        alert={(c) => c.on_hold}
        problem={keepCase}
        columns={[
          { head: "Case", cell: (c) => <a className="mono" href={href("custody", c.case_ref)}>{c.case_ref}</a> },
          { head: "Title", cell: (c) => <strong>{c.title}</strong> },
          { head: "Requested", cell: (c) => <span className="muted">{priority(c.requested)}</span> },
          { head: "Approved", cell: (c) => priority(c.approved) },
          { head: "Legal due date", cell: (c) => due(c.due_date) },
          { head: "Analysts", cell: (c) => c.analysts.join(", ") || "—" },
          {
            head: "Status",
            cell: (c) => <Status {...(c.status === "resealed" && !c.on_hold ? { kind: "waiting", label: "Awaiting return of items" } : caseStatus(c.status, c.on_hold))} />,
          },
          { head: "Open", cell: (c) => <ManagerStep {...c} /> },
        ]}
      />
    </Card>
  );
}

function AnalystsCard({ analysts }: { analysts: Analyst[] }) {
  const max = barMax(analysts);
  return (
    <Card title="Analysts' open items" note="Open items" reveal>
      {analysts.length === 0 && <p className="empty">There are no analysts.</p>}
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
      <PageHead trail="Home › Items to collect" title="Items to collect" />
      <HoldsNotKnown alert={data.alert} />
      <CollectCard items={data.collect} />
    </>
  );
}

export function PriorityQueueView({ data }: { data: LabManagerDashboard }) {
  return (
    <>
      <PageHead trail="Home › Priority queue" title="Priority queue" />
      <HoldsNotKnown alert={data.alert} />
      <CasesCard title="Cases" cases={data.cases} />
    </>
  );
}

export function AnalystItemsView({ data }: { data: LabManagerDashboard }) {
  return (
    <>
      <PageHead trail="Home › Analysts' open items" title="Analysts' open items" />
      <AnalystsCard analysts={data.analysts} />
    </>
  );
}

export function IoDashboardView({ data, waiting }: { data: IoDashboard; waiting?: ReactNode }) {
  return (
    <>
      <PageHead trail="Home" title="Dashboard">
        <a className="btn primary" href={href("new-case")}><Icon name="plus" size={16} />New case</a>
      </PageHead>
      <HoldsNotKnown alert={data.alert} />
      <Kpis items={[["Open cases", data.open_cases], ["On hold", data.on_hold, true], ["Returned to me", data.returned_to_me], ["Items to collect", data.items_to_collect]]} />
      {waiting}
      <div className="columns">
        <Card title="My cases" note="Sorted by priority, then legal due date">
          <Table
            label="My cases"
            empty="You have no cases."
            rows={data.cases}
            rowKey={(c) => c.case_ref}
            alert={(c) => c.on_hold}
            problem={keepCase}
            columns={[
              { head: "Case", cell: (c) => <a className="mono" href={href("custody", c.case_ref)}>{c.case_ref}</a> },
              { head: "Title", cell: (c) => <strong>{c.title}</strong> },
              { head: "Priority", cell: (c) => priority(c.priority) },
              { head: "Legal due date", cell: (c) => due(c.due_date) },
              {
                head: "Status",
                cell: (c) => {
                  const s = caseStatus(c.status, c.on_hold);
                  return (
                    <>
                      <Status kind={s.kind} label={c.note ? `${s.label}: ${c.note}` : s.label} />
                      {c.reopened && <span className="sub">Reopened for an amended report</span>}
                    </>
                  );
                },
              },
            ]}
          />
        </Card>
        <div className="stack">
          <CollectCard items={data.collect} />
          <Card title="Reports ready" note="Signed by the laboratory" reveal>
            {data.reports.length === 0 && <p className="empty">No reports are ready.</p>}
            <ul>
              {data.reports.map((r) => (
                <li className="row report-row" key={`${r.case_ref} ${r.kind}`}>
                  <span className="tile-icon"><Icon name="certificate" /></span>
                  <span className="grow">
                    {r.case_ref} · {r.kind === "report" ? "Report" : "Court package"}
                    <span className="sub">Released {formatDateTime(r.released_at)}</span>
                  </span>
                  {r.kind === "report" && !data.cases.some((c) => c.case_ref === r.case_ref && c.on_hold) && <ReportDownload caseRef={r.case_ref} />}
                </li>
              ))}
            </ul>
            {data.reports.length > 0 && <Note>The signing program checks each report with the Auditor server before it saves it.</Note>}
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
  return step ? <a href={href(step[0], case_ref)}>{step[1]}<span className="sr-only"> {case_ref}</span></a> : null;
}

export function LabManagerDashboardView({ data, now, waiting }: { data: LabManagerDashboard; now: Date; waiting?: ReactNode }) {
  return (
    <>
      <PageHead trail="Home" title="Dashboard">
        <span>{formatToday(now)}</span>
      </PageHead>
      {data.alert && (
        <Banner icon="warning" title={alertHeading(data.alert)} right={<a className="btn" href={href("alerts")}>Alerts</a>}>
          {data.alert.detail}
        </Banner>
      )}
      <Kpis items={[["Awaiting acceptance", data.awaiting_acceptance], ["Awaiting final review", data.awaiting_final_review], ["On hold", data.on_hold, true], ["Awaiting return of items", data.awaiting_return]]} />
      {waiting}
      <div className="columns narrow-side">
        <CasesCard title="Cases" cases={data.cases} />
        <AnalystsCard analysts={data.analysts} />
      </div>
    </>
  );
}

/** Chosen analyst for each item, keyed by case and mark. */
export type Picks = Record<string, string>;
export const pickKey = (case_ref: string, mark: string) => `${case_ref} ${mark}`;

/** One signed block for each case (SDS §10.3). Cases with no choice are left out. */
export function assignActions(assign: TeamLeadDashboard["assign"], picks: Picks): Signable[] {
  return assign.flatMap((c) => {
    const assignments = c.items.flatMap((i) => {
      const analyst = picks[pickKey(c.case_ref, i.mark)];
      return analyst ? [{ mark: i.mark, analyst }] : [];
    });
    const data = { items: assignments.map((a) => a.mark), assignments };
    return assignments.length ? [{ action: "items.assigned", case_ref: c.case_ref, data }] : [];
  });
}

export function TeamLeadDashboardView({ data, picks, onPick, waiting }: { data: TeamLeadDashboard; picks: Picks; onPick: (key: string, analyst: string) => void; waiting?: ReactNode }) {
  const max = barMax(data.analysts);
  const selected = (userId: string) =>
    data.assign.flatMap((c) =>
      c.items.filter((i) => picks[pickKey(c.case_ref, i.mark)] === userId).map((i) => (data.assign.length > 1 ? `${c.case_ref} ${i.mark}` : `Item ${i.mark}`)),
    );
  return (
    <>
      <PageHead trail="Home › Assign analyst" title="Assign analyst">
        {data.assign.length === 1 && data.assign[0] && (
          <span>Case {data.assign[0].case_ref} · accepted by the Lab Manager on {formatDateTime(data.assign[0].accepted_at)}</span>
        )}
      </PageHead>
      <HoldsNotKnown alert={data.alert} />
      <Kpis items={[["Cases awaiting assignment", data.awaiting_assignment], ["Cases in examination", data.in_examination], ["Awaiting my review", data.awaiting_review], ["Returned for changes", data.returned]]} />
      {waiting}
      <div className="columns">
        <Card title="Analysts available" note="Open items">
          <Table
            label="Analysts available"
            empty="There are no analysts."
            rows={data.analysts}
            rowKey={(a) => a.user_id}
            columns={[
              { head: "Analyst", cell: (a) => `${a.name} (${a.user_id})` },
              { head: "Open items", cell: (a) => <><span className="mono">{a.open_items}</span> <OpenBar value={a.open_items} max={max} /></> },
              { head: "Selected for", cell: (a) => <strong>{selected(a.user_id).join(", ")}</strong> },
            ]}
          />
        </Card>
        <div className="stack">
          {data.assign.length === 0 && (
            <Card title="Cases to assign">
              <p className="empty">No case is awaiting assignment.</p>
            </Card>
          )}
          {data.assign.map((c) => (
            <Card reveal key={c.case_ref} title={`Case ${c.case_ref} · ${c.title}`} note={`Priority: ${PRIORITY[c.priority]}`}>
              <ul>
                {c.items.map((i) => {
                  const key = pickKey(c.case_ref, i.mark);
                  return (
                    <li className="row" key={i.mark}>
                      <span className="tile-icon"><Icon name={i.type === "computer" ? "laptop" : i.type === "mobile" ? "mobile" : "package"} /></span>
                      <span className="grow">
                        Item {i.mark}
                        <span className="sub">{i.description}</span>
                      </span>
                      <select aria-label={`Analyst for item ${i.mark} of case ${c.case_ref}`} value={picks[key] ?? ""} onChange={(ev) => onPick(key, ev.target.value)}>
                        <option value="">Choose analyst</option>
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
              <Note icon="eye">You will do the technical review. The reviewer is never the author of a report, so you cannot be chosen as an analyst here.</Note>
              <SignButton wide actions={assignActions(data.assign, picks)} disabled={assignActions(data.assign, picks).length === 0} />
              <p className="sub center">One click signs all chosen items. Each case gets its own signed block.</p>
            </section>
          )}
        </div>
      </div>
    </>
  );
}

export function AnalystDashboardView({ data, now, waiting }: { data: AnalystDashboard; now: Date; waiting?: ReactNode }) {
  const next = data.next;
  return (
    <>
      <PageHead trail="Home" title="My queue">
        <span>{formatToday(now)}</span>
      </PageHead>
      <HoldsNotKnown alert={data.alert} />
      <Kpis items={[["Items with me", data.items_with_me], ["Critical", data.critical], ["On hold", data.on_hold, true], ["Returned by reviewer", data.returned]]} />
      {waiting}
      <div className="columns">
        <div className="stack">
          <Card title="My items" note="Sorted by priority, then legal due date">
            <Table
              label="My items"
              empty="No items are assigned to you."
              rows={data.items}
              rowKey={(i) => `${i.case_ref} ${i.mark}`}
              alert={(i) => i.on_hold}
              problem={(i) => isProblem(itemStatus(i.status).kind)}
              columns={[
                { head: "Case", cell: (i) => <a className="mono" href={href("custody", i.case_ref)}>{i.case_ref}</a> },
                { head: "Item", cell: (i) => <span className="mono">{i.mark}</span> },
                { head: "Description", cell: (i) => <a href={href(i.status === "assigned" ? "receive" : "examinations", i.case_ref)}>{i.description}</a> },
                { head: "Priority", cell: (i) => priority(i.priority) },
                { head: "Legal due date", cell: (i) => due(i.due_date) },
                { head: "Status", cell: (i) => <Status {...itemStatus(i.status, i.on_hold)} /> },
              ]}
            />
          </Card>
          {data.items.filter((i) => i.reveal).map((i) => (
            <Card key={`${i.case_ref} ${i.mark}`} title={`Lock PIN · ${i.case_ref}, item ${i.mark}`}>
              <RevealPin caseRef={i.case_ref} mark={i.mark} />
            </Card>
          ))}
          {next?.lock_held && !data.items.some((i) => i.reveal && i.case_ref === next.case_ref && i.mark === next.mark) && (
            <Card title={`Lock PIN · ${next.case_ref}, item ${next.mark}`}>
              <HeldPin />
            </Card>
          )}
        </div>
        <Card title={next ? `Next step · ${next.case_ref}, item ${next.mark}` : "Next step"}>
          {!next && <p className="empty">There is no next step.</p>}
          <ol>
            {next?.steps.map((s) => (
              <li className={`row check-${s.state}`} key={s.label}>
                <Icon name={s.state === "done" ? "check" : s.state === "current" ? "progress" : "clock"} size={17} />
                <span className="grow">
                  {s.label}
                  <span className="sr-only">{s.state === "done" ? " (done)" : s.state === "current" ? " (in progress)" : " (to do)"}</span>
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
  return <Loaded load={load} retry={retry}>{(d) => <IoDashboardView data={d} waiting={<WaitingPanel />} />}</Loaded>;
}
export function LabManagerDashboardScreen() {
  const [load, retry] = useLoad<LabManagerDashboard>("/api/dashboard");
  return <Loaded load={load} retry={retry}>{(d) => <LabManagerDashboardView data={d} now={new Date()} waiting={<WaitingPanel />} />}</Loaded>;
}
export function TeamLeadDashboardScreen({ path = "/api/dashboard" }: { path?: string }) {
  const [load, retry] = useLoad<TeamLeadDashboard>(path);
  const [picks, setPicks] = useState<Picks>({});
  return (
    <Loaded load={load} retry={retry}>
      {(d) => <TeamLeadDashboardView data={d} picks={picks} onPick={(k, a) => setPicks((p) => ({ ...p, [k]: a }))} waiting={<WaitingPanel />} />}
    </Loaded>
  );
}
export function AnalystDashboardScreen() {
  const [load, retry] = useLoad<AnalystDashboard>("/api/dashboard");
  return <Loaded load={load} retry={retry}>{(d) => <AnalystDashboardView data={d} now={new Date()} waiting={<WaitingPanel />} />}</Loaded>;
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

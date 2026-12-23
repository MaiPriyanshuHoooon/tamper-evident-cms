// The Lab Manager's figures of one month (FR-DASH-04): turnaround, time at each
// step and the cases sent back, by unit. The server counts from the ledger; the
// page shows. No mockup exists: a plain page from the existing cards.
import { useState } from "react";
import type { Figures } from "./api";
import { formatDateTime } from "./format";
import { href } from "./nav";
import { caseStatus } from "./status";
import { Card, Loaded, PageHead, Table, useLoad } from "./ui";

/** `2 d 3 h`, `3 h 30 min` or `40 min`: the two largest units, the rest left off. */
function duration(seconds: number): string {
  const minutes = Math.floor(seconds / 60);
  if (minutes === 0) return "under 1 min";
  if (minutes < 60) return `${minutes} min`;
  const hours = Math.floor(minutes / 60);
  if (hours < 24) return `${hours} h ${minutes % 60} min`;
  return `${Math.floor(hours / 24)} d ${hours % 24} h`;
}

export function FiguresView({ data }: { data: Figures }) {
  const { turnaround } = data;
  return (
    <>
      <PageHead trail={`Figures › ${data.month}`} title={`Figures · ${data.month}`}>
        <span>Counted from the ledger, by months of India Standard Time</span>
      </PageHead>
      <div className="stack">
        <Card title="Turnaround" note="From the submission that was accepted to the first release">
          {turnaround.cases === 0 ? (
            <p className="empty">No report was released in this month.</p>
          ) : (
            <p>
              <strong>{duration(turnaround.average_seconds)}</strong> on average, over {turnaround.cases} {turnaround.cases === 1 ? "case" : "cases"}.
            </p>
          )}
        </Card>
        <Card title="Time at each step" note="Stays that ended in this month">
          <Table
            label="Time at each step"
            empty="No step was finished in this month."
            rows={data.steps}
            rowKey={(s) => s.state}
            columns={[
              { head: "Step", cell: (s) => <strong>{caseStatus(s.state, false).label}</strong> },
              { head: "Times finished", cell: (s) => s.count },
              { head: "Average time", cell: (s) => (s.count === 0 ? "—" : duration(s.average_seconds)) },
            ]}
          />
        </Card>
        <Card title="Cases sent back" note="By the unit that registered them">
          {data.rejections.length === 0 && <p className="empty">No case was sent back in this month.</p>}
          {data.rejections.map((u) => (
            <section key={u.unit}>
              <h3>{u.unit}: {u.count}</h3>
              <ul>
                {u.cases.map((c) => (
                  <li className="row" key={`${c.case_ref} ${c.at}`}>
                    <a className="mono" href={href("custody", c.case_ref)}>{c.case_ref}</a>
                    <span className="grow">
                      {c.reason}
                      <span className="sub">{formatDateTime(c.at)}</span>
                    </span>
                  </li>
                ))}
              </ul>
            </section>
          ))}
        </Card>
      </div>
    </>
  );
}

function Month({ month }: { month: string }) {
  const [load, retry] = useLoad<Figures>(`/api/figures?month=${encodeURIComponent(month)}`);
  return <Loaded load={load} retry={retry}>{(d) => <FiguresView data={d} />}</Loaded>;
}

export function FiguresScreen() {
  const [month, setMonth] = useState("");
  return (
    <>
      <form className="find" onSubmit={(ev) => ev.preventDefault()}>
        <label>
          Month
          <input type="month" value={month} onChange={(ev) => setMonth(ev.target.value)} />
        </label>
        <span className="sub">Empty shows the present month.</span>
      </form>
      <Month key={month} month={month} />
    </>
  );
}

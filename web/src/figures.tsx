// The Lab Manager's figures of one month (FR-DASH-04): turnaround, time at each
// step and the cases sent back, by unit. The server counts from the ledger; the
// page shows. No mockup exists: a plain page from the existing cards. On paper it is the report of the month
// (F5.17): the browser prints the page.
import { t, tx } from "./text";
import { useState, type ReactNode } from "react";
import type { Figures } from "./api";
import { BarChart } from "./charts";
import { formatDateTime, istLocal } from "./format";
import { href } from "./nav";
import { caseStatus } from "./status";
import { Card, Loaded, PageHead, Table, useLoad } from "./ui";

/** `2 d 3 h`, `3 h 30 min` or `40 min`: the two largest units, the rest left off. */
function duration(seconds: number): string {
  const minutes = Math.floor(seconds / 60);
  if (minutes === 0) return t("under 1 min");
  if (minutes < 60) return t("{m} min", { m: minutes });
  const hours = Math.floor(minutes / 60);
  if (hours < 24) return t("{h} h {m} min", { h: hours, m: minutes % 60 });
  return t("{d} d {h} h", { d: Math.floor(hours / 24), h: hours % 24 });
}

/** `November 2026`. */
const monthName = (month: string) =>
  new Intl.DateTimeFormat("en-GB", { month: "long", year: "numeric", timeZone: "UTC" }).format(new Date(`${month}-01T00:00:00Z`));

export function FiguresView({ data, printed = new Date(), picker }: { data: Figures; printed?: Date; picker?: ReactNode }) {
  const { turnaround } = data;
  return (
    <>
      <PageHead title={t("Figures")}>
        <span>{t("Counted from the ledger, by months of India Standard Time")}</span>
        {picker}
        <button type="button" className="btn no-print" onClick={() => window.print()}>{t("Print the monthly report")}</button>
      </PageHead>
      <div className="print-only">
        <h2>{t("Monthly report for {month}", { month: monthName(data.month) })}</h2>
        <p>{t("Tamper-Evident Case Management System. Printed on {time} IST. This printed page is not signed.", { time: formatDateTime(printed.toISOString()) })}</p>
      </div>
      <div className="stack">
        <Card title={t("Turnaround")} note={t("From the submission that was accepted to the first release")}>
          {turnaround.cases === 0 ? (
            <p className="empty">{t("No report was released in this month.")}</p>
          ) : (
            <p>
              {tx(turnaround.cases === 1 ? "{time} on average, over {n} case." : "{time} on average, over {n} cases.", { time: <strong>{duration(turnaround.average_seconds)}</strong>, n: turnaround.cases })}
            </p>
          )}
        </Card>
        <Card title={t("Time at each step")} note={t("Stays that ended in this month")}>
          <Table
            label={t("Time at each step")}
            empty={t("No step was finished in this month.")}
            rows={data.steps}
            rowKey={(s) => s.state}
            columns={[
              { head: t("Step"), cell: (s) => <strong>{caseStatus(s.state, false).label}</strong> },
              { head: t("Times finished"), cell: (s) => s.count },
              { head: t("Average time"), cell: (s) => (s.count === 0 ? "—" : duration(s.average_seconds)) },
            ]}
          />
          {data.steps.some((s) => s.count > 0) && (
            <BarChart
              title={t("Average time at each step")}
              bars={data.steps.map((s) => ({ name: caseStatus(s.state, false).label, value: s.average_seconds, text: s.count === 0 ? "—" : duration(s.average_seconds) }))}
            />
          )}
        </Card>
        <Card title={t("Cases sent back")} note={t("By the unit that registered them")}>
          {data.rejections.length === 0 && <p className="empty">{t("No case was sent back in this month.")}</p>}
          {data.rejections.length > 0 && (
            <BarChart
              title={t("Cases sent back by unit")}
              bars={data.rejections.map((u) => ({ name: u.unit, value: u.count, text: t(u.count === 1 ? "{n} case" : "{n} cases", { n: u.count }) }))}
            />
          )}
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

export function FiguresScreen() {
  const present = istLocal(new Date()).slice(0, 7);
  const [month, setMonth] = useState(present);
  const [load, retry] = useLoad<Figures>(`/api/figures?month=${encodeURIComponent(month)}`);
  const picker = (
    <label className="inline no-print">
      {t("Month")}
      {/* The heading is drawn anew with the figures of the chosen month, so the field takes the focus back. */}
      <input type="month" value={month} max={present} autoFocus={month !== present} onChange={(ev) => setMonth(ev.target.value || present)} />
    </label>
  );
  if (load.state === "ok") return <FiguresView data={load.data} picker={picker} />;
  return <><PageHead title={t("Figures")}>{picker}</PageHead><Loaded load={load} retry={retry}>{() => null}</Loaded></>;
}

// Find cases (F5.15). The server searches only the cases that the officer may open. What is typed stays in the page: it is not put into the address of the page.
import { useState, type FormEvent } from "react";
import type { LabManagerDashboard, Priority } from "./api";
import { due, HoldsNotKnown, priority } from "./dashboards";
import { href } from "./nav";
import { caseStatus, Status } from "./status";
import { Card, Loaded, PageHead, Table, useLoad } from "./ui";

export interface Found {
  alert?: LabManagerDashboard["alert"];
  total: number;
  page: number;
  page_size: number;
  cases: { case_ref: string; title: string; fir_no?: string; police_station: string; officer: string; priority: Priority; due_date?: string; status: string; on_hold: boolean; overdue: boolean }[];
}

export interface Criteria {
  q: string;
  status: string;
  hold: boolean;
  overdue: boolean;
}

const NONE: Criteria = { q: "", status: "", hold: false, overdue: false };
const STATUSES = ["submitted", "rejected", "accepted", "assigned", "in_examination", "tech_review", "final_review", "released", "resealed", "closed", "erased"];

export function searchPath(c: Criteria, page: number): string {
  const query = new URLSearchParams();
  if (c.q.trim()) query.set("q", c.q.trim());
  if (c.status) query.set("status", c.status);
  if (c.hold) query.set("hold", "1");
  if (c.overdue) query.set("overdue", "1");
  if (page > 1) query.set("page", String(page));
  const s = query.toString();
  return s ? `/api/cases/search?${s}` : "/api/cases/search";
}

export function SearchResults({ data, onPage }: { data: Found; onPage: (page: number) => void }) {
  const pages = Math.max(1, Math.ceil(data.total / data.page_size));
  return (
    <>
      <HoldsNotKnown alert={data.alert} />
      <Card title="Cases" note={`${data.total} ${data.total === 1 ? "case" : "cases"}, sorted by priority, then legal due date`}>
        <Table
          label="Cases found"
          empty="No case found."
          rows={data.cases}
          rowKey={(c) => c.case_ref}
          alert={(c) => c.on_hold}
          columns={[
            { head: "Case", cell: (c) => <a className="mono" href={href("custody", c.case_ref)}>{c.case_ref}</a> },
            { head: "Title", cell: (c) => <strong>{c.title}</strong> },
            { head: "FIR number", cell: (c) => <span className="mono">{c.fir_no ?? "—"}</span> },
            { head: "Police station", cell: (c) => c.police_station },
            { head: "Investigating Officer", cell: (c) => c.officer },
            { head: "Priority", cell: (c) => priority(c.priority) },
            { head: "Legal due date", cell: (c) => <>{due(c.due_date)}{c.overdue && <span className="sub">Overdue</span>}</> },
            { head: "Status", cell: (c) => <Status {...caseStatus(c.status, c.on_hold)} /> },
          ]}
        />
        {pages > 1 && (
          <div className="table-more">
            <span role="status">Page {data.page} of {pages}</span>
            <button type="button" className="btn" disabled={data.page <= 1} onClick={() => onPage(data.page - 1)}>Previous</button>
            <button type="button" className="btn" disabled={data.page >= pages} onClick={() => onPage(data.page + 1)}>Next</button>
          </div>
        )}
      </Card>
    </>
  );
}

function Results({ path, onPage }: { path: string; onPage: (page: number) => void }) {
  const [load, retry] = useLoad<Found>(path);
  return <Loaded load={load} retry={retry}>{(d) => <SearchResults data={d} onPage={onPage} />}</Loaded>;
}

export function SearchView() {
  const [typed, setTyped] = useState(NONE);
  // `run` counts the searches: the same words searched again are asked again.
  const [asked, setAsked] = useState({ criteria: NONE, page: 1, run: 0 });
  const set = (change: Partial<Criteria>) => setTyped((t) => ({ ...t, ...change }));
  const search = (e: FormEvent) => {
    e.preventDefault();
    setAsked((a) => ({ criteria: typed, page: 1, run: a.run + 1 }));
  };
  return (
    <>
      <PageHead trail="Records › Find cases" title="Find cases" />
      <div className="stack">
        <Card title="Search" note="Among the cases that you may open">
          <form className="form" role="search" onSubmit={search}>
            <label className="field wide">
              Case number, FIR number, police station, item or officer
              <input type="search" value={typed.q} maxLength={100} onChange={(e) => set({ q: e.target.value })} />
              <span>Any part of a number, station, item or officer's name. With several words, all must be found.</span>
            </label>
            <label className="field">
              Status
              <select value={typed.status} onChange={(e) => set({ status: e.target.value })}>
                <option value="">Any status</option>
                {STATUSES.map((s) => <option key={s} value={s}>{caseStatus(s).label}</option>)}
              </select>
            </label>
            <label><input type="checkbox" checked={typed.hold} onChange={(e) => set({ hold: e.target.checked })} /> On hold only</label>
            <label><input type="checkbox" checked={typed.overdue} onChange={(e) => set({ overdue: e.target.checked })} /> Overdue only</label>
            <button type="submit" className="btn primary">Search</button>
          </form>
        </Card>
        <Results key={asked.run} path={searchPath(asked.criteria, asked.page)} onPage={(page) => setAsked((a) => ({ ...a, page }))} />
      </div>
    </>
  );
}

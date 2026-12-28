// Find cases (F5.15). The server searches only the cases that the officer may open. What is typed stays in the page: it is not put into the address of the page.
import { t } from "./text";
import { useEffect, useRef, useState, type FormEvent, type ReactNode } from "react";
import type { LabManagerDashboard, Priority } from "./api";
import { HoldsNotKnown, priority } from "./dashboards";
import { dueColumn } from "./forms";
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

/** The words that were looked for, marked where they stand in the text. */
export function Marked({ text, words }: { text: string; words: string }): ReactNode {
  const list = words.trim().split(/\s+/).filter(Boolean).map((w) => w.replace(/[.*+?^${}()|[\]\\]/g, "\\$&"));
  if (list.length === 0) return text;
  // Split at the matches: every second piece is one.
  return text.split(new RegExp(`(${list.join("|")})`, "gi")).map((piece, i) => (i % 2 ? <mark key={i}>{piece}</mark> : piece));
}

export function SearchResults({ data, words = "", onPage }: { data: Found; words?: string; onPage: (page: number) => void }) {
  const pages = Math.max(1, Math.ceil(data.total / data.page_size));
  return (
    <>
      <HoldsNotKnown alert={data.alert} />
      <Card title={t("Cases")} note={t(data.total === 1 ? "{n} case, sorted by priority, then legal due date" : "{n} cases, sorted by priority, then legal due date", { n: data.total })}>
        <Table
          label={t("Cases found")}
          empty={t("No case found. Try fewer words, only part of a number, or Any status.")}
          rows={data.cases}
          rowKey={(c) => c.case_ref}
          alert={(c) => c.on_hold}
          columns={[
            { head: t("Case"), cell: (c) => <a className="mono" href={href("custody", c.case_ref)}><Marked text={c.case_ref} words={words} /></a> },
            { head: t("Title"), cell: (c) => <strong><Marked text={c.title} words={words} /></strong> },
            { head: t("FIR number"), cell: (c) => <span className="mono"><Marked text={c.fir_no ?? "—"} words={words} /></span> },
            { head: t("Police station"), cell: (c) => <Marked text={c.police_station} words={words} /> },
            { head: t("Investigating Officer"), cell: (c) => <Marked text={c.officer} words={words} /> },
            { head: t("Priority"), cell: (c) => priority(c.priority) },
            dueColumn<Found["cases"][number]>(),
            { head: t("Status"), cell: (c) => <Status {...caseStatus(c.status, c.on_hold)} /> },
          ]}
        />
        {pages > 1 && (
          <div className="table-more">
            <span role="status">{t("Page {n} of {total}", { n: data.page, total: pages })}</span>
            <button type="button" className="btn" disabled={data.page <= 1} onClick={() => onPage(data.page - 1)}>{t("Previous")}</button>
            <button type="button" className="btn" disabled={data.page >= pages} onClick={() => onPage(data.page + 1)}>{t("Next")}</button>
          </div>
        )}
      </Card>
    </>
  );
}

function Results({ path, words, onPage }: { path: string; words: string; onPage: (page: number) => void }) {
  const [load, retry] = useLoad<Found>(path);
  return <Loaded load={load} retry={retry}>{(d) => <SearchResults data={d} words={words} onPage={onPage} />}</Loaded>;
}

export function SearchView() {
  const [typed, setTyped] = useState(NONE);
  // `run` counts the searches: the same words searched again are asked again.
  const [asked, setAsked] = useState({ criteria: NONE, page: 1, run: 0 });
  const field = useRef<HTMLInputElement>(null);
  // The key / goes to the search field, except while something is typed elsewhere.
  useEffect(() => {
    const key = (ev: KeyboardEvent) => {
      if (ev.key !== "/" || ev.ctrlKey || ev.metaKey || ev.altKey || (ev.target as HTMLElement).closest("input, textarea, select")) return;
      ev.preventDefault();
      field.current?.focus();
    };
    document.addEventListener("keydown", key);
    return () => document.removeEventListener("keydown", key);
  }, []);
  const set = (change: Partial<Criteria>) => setTyped((t) => ({ ...t, ...change }));
  const search = (e: FormEvent) => {
    e.preventDefault();
    setAsked((a) => ({ criteria: typed, page: 1, run: a.run + 1 }));
  };
  return (
    <>
      <PageHead trail={t("Records › Find cases")} title={t("Find cases")} />
      <div className="stack">
        <Card title={t("Search")} note={t("Among the cases that you may open")}>
          <form className="form" role="search" onSubmit={search}>
            <label className="field wide">
              {t("Case number, FIR number, police station, item or officer")}
              <input type="search" ref={field} aria-keyshortcuts="/" value={typed.q} maxLength={100} onChange={(e) => set({ q: e.target.value })} />
              <span>{t("Any part of a number, station, item or officer's name. With several words, all must be found. Press / to come back here.")}</span>
            </label>
            <label className="field">
              {t("Status")}
              <select value={typed.status} onChange={(e) => set({ status: e.target.value })}>
                <option value="">{t("Any status")}</option>
                {STATUSES.map((s) => <option key={s} value={s}>{caseStatus(s).label}</option>)}
              </select>
            </label>
            <label><input type="checkbox" checked={typed.hold} onChange={(e) => set({ hold: e.target.checked })} /> {" "}{t("On hold only")}</label>
            <label><input type="checkbox" checked={typed.overdue} onChange={(e) => set({ overdue: e.target.checked })} /> {" "}{t("Overdue only")}</label>
            <button type="submit" className="btn primary">{t("Search")}</button>
          </form>
        </Card>
        <Results key={asked.run} words={asked.criteria.q} path={searchPath(asked.criteria, asked.page)} onPage={(page) => setAsked((a) => ({ ...a, page }))} />
      </div>
    </>
  );
}

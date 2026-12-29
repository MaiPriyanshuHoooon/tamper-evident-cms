// Find cases (F5.15). The server searches only the cases that the officer may open. What is typed stays in the page: it is not put into the address of the page.
import { t } from "./text";
import { useEffect, useRef, useState, useSyncExternalStore, type FormEvent, type ReactNode } from "react";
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

let atTop = "";
const watchers = new Set<() => void>();
const watch = (tell: () => void) => (watchers.add(tell), () => void watchers.delete(tell));
/** One text for the box at the top of every page and the box of Find cases. */
export function setWords(words: string) {
  atTop = words;
  watchers.forEach((tell) => tell());
}
export const useWords = () => useSyncExternalStore(watch, () => atTop, () => atTop);

/** The server records each search, so a word is asked for once, not at every letter. */
export const PAUSE_MS = 350;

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
          more={pages > 1}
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
  // While the next words are looked for, the cases of the words before stay, so that the list does not blink at every letter.
  const last = useRef<{ data: Found; words: string } | null>(null);
  useEffect(() => {
    if (load.state === "ok") last.current = { data: load.data, words };
  }, [load, words]);
  if (load.state === "loading" && last.current) return <div inert><SearchResults {...last.current} onPage={onPage} /></div>;
  return <div><Loaded load={load} retry={retry}>{(d) => <SearchResults data={d} words={words} onPage={onPage} />}</Loaded></div>;
}

/** `others` shows what the program itself says about the words: pages, words on them, and Help. */
export function SearchView({ others }: { others?: (words: string) => ReactNode }) {
  const words = useWords();
  const [filters, setFilters] = useState(NONE);
  // `run` counts the searches by hand: the same words searched again are asked again.
  const [asked, setAsked] = useState({ criteria: { ...NONE, q: words }, page: 1, run: 0 });
  // Leaving the page forgets the words: they may name a case or a person.
  const open = useRef(false);
  useEffect(() => {
    open.current = true;
    return () => {
      open.current = false;
      queueMicrotask(() => open.current || setWords(""));
    };
  }, []);
  useEffect(() => {
    const criteria = { ...filters, q: words };
    const timer = setTimeout(() => setAsked((a) => (searchPath(a.criteria, 1) === searchPath(criteria, 1) ? a : { ...a, criteria, page: 1 })), PAUSE_MS);
    return () => clearTimeout(timer);
  }, [words, filters]);
  const set = (change: Partial<Criteria>) => setFilters((f) => ({ ...f, ...change }));
  const search = (e: FormEvent) => {
    e.preventDefault();
    setAsked((a) => ({ criteria: { ...filters, q: words }, page: 1, run: a.run + 1 }));
  };
  return (
    <>
      <PageHead title={t("Find cases")} />
      <div className="stack">
        <Card title={t("Search")} note={t("Among the cases that you may open")}>
          <form className="form" role="search" onSubmit={search}>
            <label className="field wide">
              {t("Case number, FIR number, police station, item or officer")}
              <input type="search" value={words} maxLength={100} onChange={(e) => setWords(e.target.value)} />
              <span>{t("Any part of a number, station, item or officer's name. With several words, all must be found. The cases come while you type. Press / on any page to search from the box at the top.")}</span>
            </label>
            <label className="field">
              {t("Status")}
              <select value={filters.status} onChange={(e) => set({ status: e.target.value })}>
                <option value="">{t("Any status")}</option>
                {STATUSES.map((s) => <option key={s} value={s}>{caseStatus(s).label}</option>)}
              </select>
            </label>
            <label><input type="checkbox" checked={filters.hold} onChange={(e) => set({ hold: e.target.checked })} /> {" "}{t("On hold only")}</label>
            <label><input type="checkbox" checked={filters.overdue} onChange={(e) => set({ overdue: e.target.checked })} /> {" "}{t("Overdue only")}</label>
            <button type="submit" className="btn primary">{t("Search")}</button>
          </form>
        </Card>
        <Results key={asked.run} words={asked.criteria.q} path={searchPath(asked.criteria, asked.page)} onPage={(page) => setAsked((a) => ({ ...a, page }))} />
        {others?.(words)}
      </div>
    </>
  );
}

// Shared parts of every screen.
import { t } from "./text";
import { Fragment, useEffect, useMemo, useRef, useState, type ReactNode } from "react";
import { asApiError, request, type ApiError, type Me } from "./api";
import { useSigning } from "./busy";
import { stopByOfficer, useProgramWaits } from "./signer";
import { initials, shortHash } from "./format";
import { active, ColumnFilter, filterable, isPress, keeps, textOf, wordsIn, type Filterable, type Rule } from "./colfilter";
import { Icon, type IconName } from "./icons";
import { markTyped } from "./leave";
import { Count, MAX_ROWS, Skeleton, useLongPage, useSlidingHighlight } from "./motion";
import { Bell } from "./notices";
import { Palette } from "./palette";
import { ThemeButton } from "./theme";
import { HELP, href, menuFor, parseHash, ROLE_NAMES, SETTINGS, UNDER, wasElsewhere, type PageId } from "./nav";

const SYSTEM_NAME = "Tamper-Evident Case Management System";

export function TopBar({ me, onSignOut, accountsOnly }: { me?: Me; onSignOut?: () => void; accountsOnly?: boolean }) {
  const name = me?.name ?? me?.user_id ?? "";
  return (
    <header className="top">
      <span className="emblem"><Icon name="shield" size={18} /></span>
      <span className="system">
        {t(SYSTEM_NAME)}
        <small>{t("Digital evidence and chain of custody")}</small>
      </span>
      <div className="top-right">
        {me && <Palette me={me} accountsOnly={accountsOnly} onSignOut={onSignOut} />}
        <ThemeButton />
        {me && <>
          <Bell me={me} accountsOnly={accountsOnly} />
          <span className="who">
            <span className="avatar" aria-hidden="true">{initials(name)}</span>
            <span>
              {name}
              <small>{t(ROLE_NAMES[me.role])}</small>
            </span>
          </span>
        </>}
      </div>
    </header>
  );
}

function Menu({ me, active, onSignOut }: { me: Me; active: PageId | ""; onSignOut?: () => void }) {
  const nav = useRef<HTMLElement>(null);
  useSlidingHighlight(nav, active);
  const entry = (row: ReturnType<typeof menuFor>[number]) =>
    "section" in row ? (
      <div className="menu-section" key={row.section}>{t(row.section)}</div>
    ) : (
      <a key={row.page} href={href(row.page)} className={row.page === active ? "on" : undefined} aria-current={row.page === active ? "page" : undefined}>
        <Icon name={row.icon} />
        {t(row.label)}
        {/* The server counts the alerts, for the bell and the menu alike. */}
        {row.page === "alerts" && me.alerts ? <span className="count alert-count">{me.alerts}</span> : null}
      </a>
    );
  return (
    <nav className="menu" aria-label={t("Main menu")} ref={nav}>
      <span className="highlight" aria-hidden="true" />
      {[...menuFor(me.role, me.acting?.role), { section: "Support" }, HELP].map(entry)}
      {onSignOut && <button type="button" className="entry" onClick={onSignOut}><Icon name="leave" />{t("Sign out")}</button>}
      {entry(SETTINGS)}
    </nav>
  );
}

export function Layout({ me, active, onSignOut, accountsOnly, children }: { me: Me; active: PageId | ""; onSignOut?: () => void; accountsOnly?: boolean; children: ReactNode }) {
  const signing = useSigning();
  const waits = useProgramWaits();
  return (
    <>
      <a className="skip" href="#content" onClick={(ev) => { ev.preventDefault(); document.getElementById("content")?.focus(); }}>{t("Skip to content")}</a>
      <TopBar me={me} onSignOut={onSignOut} accountsOnly={accountsOnly} />
      <div className="wrap" inert={signing}>
        <Menu me={me} active={active} onSignOut={onSignOut} />
        <main id="content" tabIndex={-1} onChange={(ev) => markTyped(ev.target as Element)}>{children}</main>
      </div>
      <div className="signing-bar" role="status">
        {(signing || waits) && (
          <span>{signing ? t("Signing: the page is locked until the signing program has answered. To stop, select Cancel in the signing program.") : t("Waiting for your answer in the signing program's window.")}</span>
        )}
        {/* The program cannot tell the page that its window was closed. */}
        {waits && <button type="button" className="btn" onClick={stopByOfficer}>{t("Window closed? Stop waiting")}</button>}
        {/* The menu with its Sign out is locked too, and the officer may have to go. */}
        {signing && onSignOut && <button type="button" className="btn" onClick={onSignOut}>{t("Sign out")}</button>}
      </div>
    </>
  );
}

export const tabTitle = (page: string, system: string) => `${page} · ${system}`;
/** The title the tab had before any page named itself: each server's build has its own. */
const TAB = typeof document === "undefined" ? "" : document.title;

/** Where Back leads when this tab was not on another page before: the page of the menu that this one belongs to. */
export function parentOf(hash: string): string | null {
  const { page, ref } = parseHash(hash);
  if (!page) return null;
  if (page === "receipt" && ref) return href("custody", ref);
  if (page === "cosign") return "#/";
  // Help opens at a heading, which is no page of its own.
  if (page === "help") return null;
  const under = UNDER[page]?.menu;
  return under ? href(under) : ref ? href(page) : null;
}

/** Back on a page that was opened from another one, and Forward after going back. */
function Steps() {
  const parent = parentOf(globalThis.location?.hash ?? "");
  const forward = typeof window !== "undefined" && (window as { navigation?: { canGoForward: boolean } }).navigation?.canGoForward;
  return (
    <>
      {parent && (
        <a className="round" href={parent} aria-label={t("Back")} title={t("Back")} onClick={(ev) => {
          if (!wasElsewhere()) return;
          ev.preventDefault();
          history.back();
        }}><Icon name="back" /></a>
      )}
      {forward && <button type="button" className="round" aria-label={t("Forward")} title={t("Forward")} onClick={() => history.forward()}><Icon name="forward" /></button>}
    </>
  );
}

export function PageHead({ title, children }: { title: string; children?: ReactNode }) {
  useEffect(() => {
    document.title = tabTitle(title, TAB);
    return () => {
      document.title = TAB;
    };
  }, [title]);
  return (
    <div className="page-head">
      <Steps />
      <h1>{title}</h1>
      {children && <div className="actions">{children}</div>}
    </div>
  );
}

/** `reveal` fades the card in. Never set it on a card that can show an alert, a hold or a mismatch. */
/** `across`: its list of short lines takes several columns. */
export function Card({ title, note, action, reveal, across, children }: { title: string; note?: ReactNode; action?: ReactNode; reveal?: boolean; across?: boolean; children: ReactNode }) {
  return (
    <section className={`card${reveal ? " reveal" : ""}${across ? " across" : ""}`}>
      <div className="card-head">
        <h2>{title}</h2>
        {note && <span className="card-note">{note}</span>}
        {action}
      </div>
      {children}
    </section>
  );
}

export function Note({ icon = "info", children }: { icon?: IconName; children: ReactNode }) {
  return (
    <p className="note">
      <Icon name={icon} size={16} />
      <span>{children}</span>
    </p>
  );
}

/** A white card with a red left edge: title first, then a plain explanation. */
export function Banner({ icon, title, children, right }: { icon: IconName; title: string; children?: ReactNode; right?: ReactNode }) {
  return (
    <div className="banner" role="alert">
      <Icon name={icon} size={22} />
      <div>
        <strong>{title}</strong>
        {children && <p>{children}</p>}
      </div>
      {right}
    </div>
  );
}

/** `still` is for counts of holds and alerts: they appear at once, with no motion. */
export function Kpis({ items }: { items: [label: string, value: number, still?: boolean][] }) {
  return (
    <dl className={items.length % 3 === 0 ? "kpis six" : "kpis"}>
      {items.map(([label, value, still]) => (
        <div className={still ? "card still" : "card"} key={label}>
          <dt>{label}</dt>
          <dd>{still ? value : <Count to={value} />}</dd>
        </div>
      ))}
    </dl>
  );
}

export interface Column<T> {
  head: string;
  cell: (row: T) => ReactNode;
  /** The words of this row to tick in the filter, where they are not simply what the cell shows. */
  filter?: (row: T) => string | string[];
  /** What the filter is called when the heading says more than the words do. */
  filterName?: string;
}

/** The rows that fit the rule of every column; `rules` is by heading. */
export const narrowed = <T,>(rows: T[], columns: Column<T>[], rules: Record<string, Rule>, can: Record<string, Filterable | null>) =>
  rows.filter((row) => columns.every((c) => {
    const rule = rules[c.head];
    if (!active(rule)) return true;
    const text = textOf(c.cell(row)).trim();
    const words = wordsIn(text, c.filter?.(row));
    return keeps(rule!, can[c.head]?.kind ?? "text", text || words.join(" "), words);
  }));

/** What each column can be filtered by. A column that holds nothing, or the same button in each row, has none. */
export const filtersOf = <T,>(rows: T[], columns: Column<T>[]): Record<string, Filterable | null> =>
  Object.fromEntries(columns.map((c) => [c.head, filterable(rows.map((r) => textOf(c.cell(r)).trim()), rows.every((r) => isPress(c.cell(r))), c.filter && rows.flatMap((r) => wordsIn("", c.filter!(r))))]));

/** A column with a rule in use keeps its kind of filter, so that the rule can always be seen and cleared. */
export const withRules = (can: Record<string, Filterable | null>, rules: Record<string, Rule>): Record<string, Filterable | null> => ({
  ...can,
  ...Object.fromEntries(Object.entries(rules).filter(([, r]) => active(r)).map(([head, r]) => [head, { words: can[head]?.words ?? [], kind: r.kind ?? "text" }])),
});

/** What a filter leaves out, also on paper: a row on hold or with a problem is never hidden without a word. */
export function FilterNote<T>({ all, rows, bad, more, onClear }: { all: T[]; rows: T[]; bad: (row: T) => boolean; more?: boolean; onClear: () => void }) {
  const away = all.filter((r) => bad(r) && !rows.includes(r)).length;
  return (
    <div className="table-filters">
      <span role="status">
        {t("{n} of {total} rows shown.", { n: rows.length, total: all.length })}{" "}
        {more && <>{t("Only the rows on this page are filtered.")}{" "}</>}
        {away > 0 && <strong>{t(away === 1 ? "{n} row with a problem is hidden." : "{n} rows with a problem are hidden.", { n: away })}</strong>}
      </span>
      <button type="button" className="link no-print" onClick={onClear}>{t("Clear all filters")}</button>
    </div>
  );
}

export function Table<T>({ label, columns, rows: all, rowKey, alert, problem, empty, fixed, more }: {
  label: string;
  columns: Column<T>[];
  rows: T[];
  rowKey: (row: T) => string;
  alert?: (row: T) => boolean;
  /** Rows with a problem state. Like alert rows, they appear at once. */
  problem?: (row: T) => boolean;
  empty: string;
  /** Columns of the same width, so that two tables under each other stand in line. */
  fixed?: boolean;
  /** There are more rows on other pages: a filter sees only the rows of this one, and says so. */
  more?: boolean;
}) {
  const [rules, setRules] = useState<Record<string, Rule>>({});
  // Reading each cell of a long list takes time, so it is done once for a list. What a rule keeps is always read anew.
  const suits = useMemo(() => filtersOf(all, columns), [all]);
  const can = withRules(suits, rules);
  const rows = Object.values(rules).some(active) ? narrowed(all, columns, rules, can) : all;
  // A long table is drawn in parts, so that the page answers at once. A row on hold or with a problem is never left out.
  const [limit, setLimit] = useState(MAX_ROWS);
  const shown = rows.filter((row, i) => i < limit || alert?.(row) || problem?.(row));
  useLongPage(shown.length > MAX_ROWS);
  if (all.length === 0) return <p className="empty">{empty}</p>;
  return (
    <>
      {Object.values(rules).some(active) && <FilterNote all={all} rows={rows} bad={(r) => !!(alert?.(r) || problem?.(r))} more={more} onClear={() => setRules({})} />}
      <div className="table-scroll" tabIndex={0} role="region" aria-label={label}>
        <table className={fixed ? "fixed" : undefined}>
          <thead>
            <tr>{columns.map((c) => {
              const filter = can[c.head];
              return <th scope="col" key={c.head}>{c.head}{filter && <ColumnFilter id={`filter-${label}-${c.head}`.replace(/\W+/g, "-")} name={c.filterName ?? c.head} can={filter} rule={rules[c.head]} onRule={(rule) => setRules((r) => ({ ...r, [c.head]: rule }))} />}</th>;
            })}</tr>
          </thead>
          <tbody>
            {shown.map((row) => (
              <tr key={rowKey(row)} className={alert?.(row) ? "alert-row" : problem?.(row) ? "at-once" : undefined}>
                {columns.map((c) => <td key={c.head}>{c.cell(row)}</td>)}
              </tr>
            ))}
            {rows.length === 0 && <tr><td className="empty" colSpan={columns.length}>{t("No row fits these filters.")}</td></tr>}
          </tbody>
        </table>
      </div>
      {shown.length < rows.length && (
        <div className="table-more">
          <span role="status">{t(alert || problem ? "Showing {n} of {total}, with every row that has a problem." : "Showing {n} of {total}.", { n: shown.length, total: rows.length })}</span>
          <button type="button" className="btn" onClick={() => setLimit((n) => n + MAX_ROWS)}>{t("Show more")}</button>
          <button type="button" className="btn" onClick={() => setLimit(rows.length)}>{t("Show all")}</button>
        </div>
      )}
    </>
  );
}

export function Hash({ value }: { value: string }) {
  return (
    <span className="mono" title={value}>
      <span aria-hidden="true">{shortHash(value)}</span>
      <span className="sr-only">{value}</span>
    </span>
  );
}

export function Choice<V extends string>({ legend, name, options, value, onChange, hideLegend, required }: {
  legend: string;
  name: string;
  options: readonly (readonly [V, string])[];
  value: V | "";
  onChange: (v: V) => void;
  hideLegend?: boolean;
  /** Puts the mark of a mandatory field at the legend. */
  required?: boolean;
}) {
  const box = useRef<HTMLDivElement>(null);
  useSlidingHighlight(box, value);
  return (
    <fieldset className="choice">
      <legend className={hideLegend ? "sr-only" : required ? "must" : undefined}>{legend}</legend>
      <div ref={box}>
        <span className="highlight" aria-hidden="true" />
        {options.map(([v, label]) => (
          <label key={v} className={v === value ? "on" : undefined}>
            <input type="radio" name={name} value={v} checked={v === value} required={required} onChange={() => onChange(v)} />
            {label}
          </label>
        ))}
      </div>
    </fieldset>
  );
}

/** A case whose stored record differs from the ledger. The Auditor's check puts it on hold. */
function CheckFailed({ caseRef }: { caseRef: string }) {
  return (
    <>
      {caseRef && <PageHead title={t("Case {ref}", { ref: caseRef })} />}
      <Banner icon="pause" title={t("This case is stopped: its record did not pass the check")}>
        {t("A stored record of the case differs from the ledger, so nothing is shown or released. This refusal has been recorded.")}
      </Banner>
      <Card title={t("What happens now")}>
        <ol className="numbered">
          <li>{t("Tell the Lab Manager. Do not rely on a printed copy of this case.")}</li>
          <li>{t("The Auditor finds the value that was changed. The case stays on hold until then.")}</li>
          <li>{t("The original is put back. The Auditor and the Lab Manager both sign to release the hold.")}</li>
        </ol>
      </Card>
    </>
  );
}

export type Load<T> = { state: "loading" } | { state: "error"; error: ApiError } | { state: "ok"; data: T; path?: string; run?: number; again?: boolean };

/**
 * `retry` starts the page anew with a new answer; until that arrives the old one stays on the screen, locked, so that the page does not blink.
 * `reread` changes the data in place.
 */
export function useLoad<T>(path: string): [Load<T>, () => void, () => Promise<void>] {
  const [load, setLoad] = useState<Load<T>>({ state: "loading" });
  const [attempt, setAttempt] = useState(0);
  useEffect(() => {
    let current = true;
    setLoad((old) => (old.state === "ok" && old.path === path ? { ...old, again: true } : { state: "loading" }));
    request<T>("GET", path).then(
      (data) => current && setLoad({ state: "ok", data, path, run: attempt }),
      (e) => current && setLoad({ state: "error", error: asApiError(e) }),
    );
    return () => {
      current = false;
    };
  }, [path, attempt]);
  const reread = () => request<T>("GET", path).then((data) => setLoad((old) => ({ state: "ok", data, path, run: old.state === "ok" ? old.run : attempt })));
  return [load, () => setAttempt((n) => n + 1), reread];
}

export function Loaded<T>({ load, retry, children }: { load: Load<T>; retry: () => void; children: (data: T) => ReactNode }) {
  const again = load.state === "ok" && load.again;
  useEffect(() => {
    const page = document.getElementById("content");
    if (!again || !page) return;
    page.inert = true;
    return () => {
      page.inert = false;
    };
  }, [again]);
  if (load.state === "loading") return <Skeleton />;
  if (load.state === "error" && load.error.code === "check_failed") return <CheckFailed caseRef={parseHash(globalThis.location?.hash ?? "").ref} />;
  if (load.state === "error") {
    return (
      <Banner icon="warning" title={t("This page could not be shown")} right={<button type="button" className="btn" onClick={retry}>{t("Try again")}</button>}>
        {load.error.message}
      </Banner>
    );
  }
  return <Fragment key={load.run}>{children(load.data)}</Fragment>;
}

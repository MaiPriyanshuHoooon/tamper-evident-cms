// Shared parts of every screen.
import { t } from "./text";
import { useEffect, useRef, useState, type ReactNode } from "react";
import { asApiError, request, type ApiError, type Me } from "./api";
import { useSigning } from "./busy";
import { initials, shortHash } from "./format";
import { Icon, type IconName } from "./icons";
import { markTyped } from "./leave";
import { Count, MAX_ROWS, Skeleton, useLongPage, useSlidingHighlight } from "./motion";
import { ThemeButton } from "./theme";
import { HELP, href, menuFor, parseHash, ROLE_NAMES, type PageId } from "./nav";

const SYSTEM_NAME = "Tamper-Evident Case Management System";

export function TopBar({ me, onSignOut }: { me?: Me; onSignOut?: () => void }) {
  const name = me?.name ?? me?.user_id ?? "";
  // The number is given to these two only. Without it they are told so: no number would read as none.
  const unknown = me?.alerts === undefined && (me?.role === "lab_manager" || me?.role === "auditor");
  const alerts = me?.alerts !== undefined ? t("Alerts: {n}", { n: me.alerts }) : unknown ? t("Alerts: number not known") : t("Alerts");
  return (
    <header className="top">
      <span className="emblem"><Icon name="shield" size={18} /></span>
      <span className="system">
        {t(SYSTEM_NAME)}
        <small>{t("Digital evidence and chain of custody")}</small>
      </span>
      <div className="top-right">
        <ThemeButton />
        {me && <>
          <span className={me.alerts ? "bell rings" : "bell"} role="img" aria-label={alerts}>
            <Icon name="bell" />
            {me.alerts ? <b>{me.alerts}</b> : unknown ? <b>?</b> : null}
          </span>
          <a className="bell" href={href("help")} aria-label={t("Help")}><Icon name="help" /></a>
          <span className="who">
            <span className="avatar" aria-hidden="true">{initials(name)}</span>
            <span>
              {name}
              <small>{t(ROLE_NAMES[me.role])}</small>
            </span>
          </span>
          {onSignOut && <button type="button" className="link" onClick={onSignOut}>{t("Sign out")}</button>}
        </>}
      </div>
    </header>
  );
}

function Menu({ me, active }: { me: Me; active: PageId | "" }) {
  const nav = useRef<HTMLElement>(null);
  useSlidingHighlight(nav, active);
  return (
    <nav className="menu" aria-label={t("Main menu")} ref={nav}>
      <span className="highlight" aria-hidden="true" />
      {[...menuFor(me.role, me.acting?.role), { section: "Support" }, HELP].map((row) =>
        "section" in row ? (
          <div className="menu-section" key={row.section}>{t(row.section)}</div>
        ) : (
          <a key={row.page} href={href(row.page)} className={row.page === active ? "on" : undefined} aria-current={row.page === active ? "page" : undefined}>
            <Icon name={row.icon} />
            {t(row.label)}
            {/* The server counts the alerts, for the bell and the menu alike. */}
            {row.page === "alerts" && me.alerts ? <span className="count alert-count">{me.alerts}</span> : null}
          </a>
        ),
      )}
    </nav>
  );
}

export function Layout({ me, active, onSignOut, children }: { me: Me; active: PageId | ""; onSignOut?: () => void; children: ReactNode }) {
  const signing = useSigning();
  return (
    <>
      <a className="skip" href="#content" onClick={(ev) => { ev.preventDefault(); document.getElementById("content")?.focus(); }}>{t("Skip to content")}</a>
      <TopBar me={me} onSignOut={onSignOut} />
      <div className="wrap" inert={signing}>
        <Menu me={me} active={active} />
        <main id="content" tabIndex={-1} onChange={(ev) => markTyped(ev.target as Element)}>{children}</main>
      </div>
      <div className="signing-bar" role="status">
        {signing && t("Signing: the page is locked until the signing program has answered. To stop, select Cancel in the signing program.")}
      </div>
    </>
  );
}

export const tabTitle = (page: string, system: string) => `${page} · ${system}`;
/** The title the tab had before any page named itself: each server's build has its own. */
const TAB = typeof document === "undefined" ? "" : document.title;

export function PageHead({ trail, title, children }: { trail: string; title: string; children?: ReactNode }) {
  useEffect(() => {
    document.title = tabTitle(title, TAB);
    return () => {
      document.title = TAB;
    };
  }, [title]);
  return (
    <>
      <div className="trail">{trail}</div>
      <div className="page-head">
        <h1>{title}</h1>
        {children && <div className="actions">{children}</div>}
      </div>
    </>
  );
}

/** `reveal` fades the card in. Never set it on a card that can show an alert, a hold or a mismatch. */
export function Card({ title, note, action, reveal, children }: { title: string; note?: ReactNode; action?: ReactNode; reveal?: boolean; children: ReactNode }) {
  return (
    <section className={reveal ? "card reveal" : "card"}>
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
    <dl className="kpis">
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
}

export function Table<T>({ label, columns, rows, rowKey, alert, problem, empty }: {
  label: string;
  columns: Column<T>[];
  rows: T[];
  rowKey: (row: T) => string;
  alert?: (row: T) => boolean;
  /** Rows with a problem state. Like alert rows, they appear at once. */
  problem?: (row: T) => boolean;
  empty: string;
}) {
  // A long table is drawn in parts, so that the page answers at once. A row on hold or with a problem is never left out.
  const [limit, setLimit] = useState(MAX_ROWS);
  const shown = rows.filter((row, i) => i < limit || alert?.(row) || problem?.(row));
  useLongPage(shown.length > MAX_ROWS);
  if (rows.length === 0) return <p className="empty">{empty}</p>;
  return (
    <>
      <div className="table-scroll" tabIndex={0} role="region" aria-label={label}>
        <table>
          <thead>
            <tr>{columns.map((c) => <th scope="col" key={c.head}>{c.head}</th>)}</tr>
          </thead>
          <tbody>
            {shown.map((row) => (
              <tr key={rowKey(row)} className={alert?.(row) ? "alert-row" : problem?.(row) ? "at-once" : undefined}>
                {columns.map((c) => <td key={c.head}>{c.cell(row)}</td>)}
              </tr>
            ))}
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

export function Choice<V extends string>({ legend, name, options, value, onChange, hideLegend }: {
  legend: string;
  name: string;
  options: readonly (readonly [V, string])[];
  value: V | "";
  onChange: (v: V) => void;
  hideLegend?: boolean;
}) {
  const box = useRef<HTMLDivElement>(null);
  useSlidingHighlight(box, value);
  return (
    <fieldset className="choice">
      <legend className={hideLegend ? "sr-only" : undefined}>{legend}</legend>
      <div ref={box}>
        <span className="highlight" aria-hidden="true" />
        {options.map(([v, label]) => (
          <label key={v} className={v === value ? "on" : undefined}>
            <input type="radio" name={name} value={v} checked={v === value} onChange={() => onChange(v)} />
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
      {caseRef && <PageHead trail={t("Records › {ref}", { ref: caseRef })} title={t("Case {ref}", { ref: caseRef })} />}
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

export type Load<T> = { state: "loading" } | { state: "error"; error: ApiError } | { state: "ok"; data: T };

/** `retry` shows the page as loading again. `reread` keeps what is shown until the new answer has arrived. */
export function useLoad<T>(path: string): [Load<T>, () => void, () => Promise<void>] {
  const [load, setLoad] = useState<Load<T>>({ state: "loading" });
  const [attempt, setAttempt] = useState(0);
  useEffect(() => {
    let current = true;
    setLoad({ state: "loading" });
    request<T>("GET", path).then(
      (data) => current && setLoad({ state: "ok", data }),
      (e) => current && setLoad({ state: "error", error: asApiError(e) }),
    );
    return () => {
      current = false;
    };
  }, [path, attempt]);
  const reread = () => request<T>("GET", path).then((data) => setLoad({ state: "ok", data }));
  return [load, () => setAttempt((n) => n + 1), reread];
}

export function Loaded<T>({ load, retry, children }: { load: Load<T>; retry: () => void; children: (data: T) => ReactNode }) {
  if (load.state === "loading") return <Skeleton />;
  if (load.state === "error" && load.error.code === "check_failed") return <CheckFailed caseRef={parseHash(globalThis.location?.hash ?? "").ref} />;
  if (load.state === "error") {
    return (
      <Banner icon="warning" title={t("This page could not be shown")} right={<button type="button" className="btn" onClick={retry}>{t("Try again")}</button>}>
        {load.error.message}
      </Banner>
    );
  }
  return <>{children(load.data)}</>;
}

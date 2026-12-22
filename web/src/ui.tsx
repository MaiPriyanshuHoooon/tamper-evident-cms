// Shared parts of every screen.
import { useEffect, useState, type ReactNode } from "react";
import { asApiError, request, type ApiError, type Me } from "./api";
import { initials, shortHash } from "./format";
import { Icon, type IconName } from "./icons";
import { href, menuFor, ROLE_NAMES, type PageId } from "./nav";

export const SYSTEM_NAME = "Tamper-Evident Case Management System";

export function TopBar({ me, onSignOut }: { me?: Me; onSignOut?: () => void }) {
  const name = me?.name ?? me?.user_id ?? "";
  return (
    <header className="top">
      <span className="emblem"><Icon name="shield" size={18} /></span>
      <span className="system">
        {SYSTEM_NAME}
        <small>Digital evidence and chain of custody</small>
      </span>
      {me && (
        <div className="top-right">
          <span className="bell" role="img" aria-label={`Alerts: ${me.alerts ?? 0}`}>
            <Icon name="bell" />
            {me.alerts ? <b>{me.alerts}</b> : null}
          </span>
          <a href={href("help")} aria-label="Help"><Icon name="help" /></a>
          <span className="who">
            <span className="avatar" aria-hidden="true">{initials(name)}</span>
            <span>
              {name}
              <small>{ROLE_NAMES[me.role]}</small>
            </span>
          </span>
          {onSignOut && <button type="button" className="link" onClick={onSignOut}>Sign out</button>}
        </div>
      )}
    </header>
  );
}

export function Menu({ me, active }: { me: Me; active: PageId | "" }) {
  return (
    <nav className="menu" aria-label="Main menu">
      {menuFor(me.role).map((row) =>
        "section" in row ? (
          <div className="menu-section" key={row.section}>{row.section}</div>
        ) : (
          <a key={row.page} href={href(row.page)} className={row.page === active ? "on" : undefined} aria-current={row.page === active ? "page" : undefined}>
            <Icon name={row.icon} />
            {row.label}
            {me.counts?.[row.page] !== undefined && (
              <span className={row.page === "alerts" && me.counts[row.page] ? "count alert-count" : "count"}>{me.counts[row.page]}</span>
            )}
          </a>
        ),
      )}
    </nav>
  );
}

export function Layout({ me, active, onSignOut, children }: { me: Me; active: PageId | ""; onSignOut?: () => void; children: ReactNode }) {
  return (
    <>
      <a className="skip" href="#content" onClick={(ev) => { ev.preventDefault(); document.getElementById("content")?.focus(); }}>Skip to content</a>
      <TopBar me={me} onSignOut={onSignOut} />
      <div className="wrap">
        <Menu me={me} active={active} />
        <main id="content" tabIndex={-1}>{children}</main>
      </div>
    </>
  );
}

export function PageHead({ trail, title, children }: { trail: string; title: string; children?: ReactNode }) {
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

export function Card({ title, note, action, children }: { title: string; note?: ReactNode; action?: ReactNode; children: ReactNode }) {
  return (
    <section className="card">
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

export function Kpis({ items }: { items: [string, number][] }) {
  return (
    <dl className="kpis">
      {items.map(([label, value]) => (
        <div className="card" key={label}>
          <dt>{label}</dt>
          <dd>{value}</dd>
        </div>
      ))}
    </dl>
  );
}

export interface Column<T> {
  head: string;
  cell: (row: T) => ReactNode;
}

export function Table<T>({ label, columns, rows, rowKey, alert, empty }: {
  label: string;
  columns: Column<T>[];
  rows: T[];
  rowKey: (row: T) => string;
  alert?: (row: T) => boolean;
  empty: string;
}) {
  if (rows.length === 0) return <p className="empty">{empty}</p>;
  return (
    <div className="table-scroll" tabIndex={0} role="region" aria-label={label}>
      <table>
        <thead>
          <tr>{columns.map((c) => <th scope="col" key={c.head}>{c.head}</th>)}</tr>
        </thead>
        <tbody>
          {rows.map((row) => (
            <tr key={rowKey(row)} className={alert?.(row) ? "alert-row" : undefined}>
              {columns.map((c) => <td key={c.head}>{c.cell(row)}</td>)}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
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
  options: [V, string][];
  value: V | "";
  onChange: (v: V) => void;
  hideLegend?: boolean;
}) {
  return (
    <fieldset className="choice">
      <legend className={hideLegend ? "sr-only" : undefined}>{legend}</legend>
      <div>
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

export type Load<T> = { state: "loading" } | { state: "error"; error: ApiError } | { state: "ok"; data: T };

export function useLoad<T>(path: string): [Load<T>, () => void] {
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
  return [load, () => setAttempt((n) => n + 1)];
}

export function Loaded<T>({ load, retry, children }: { load: Load<T>; retry: () => void; children: (data: T) => ReactNode }) {
  if (load.state === "loading") return <p className="empty" role="status">Loading…</p>;
  if (load.state === "error") {
    return (
      <Banner icon="warning" title="This page could not be shown" right={<button type="button" className="btn" onClick={retry}>Try again</button>}>
        {load.error.message}
      </Banner>
    );
  }
  return <>{children(load.data)}</>;
}

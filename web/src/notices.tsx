// The bell (F5.24): what is new for the officer, on every page. It holds the alerts, what waits for a signature, the
// reminders and the changes of the officer's own account. Holds and mismatches stay on the pages themselves.
import { t, tx } from "./text";
import { useEffect, useRef, useState, type ReactNode } from "react";
import type { AccountChange, Me, Reminders, Waiting } from "./api";
import { formatDateTime } from "./format";
import { Icon } from "./icons";
import { href, ROLE_NAMES } from "./nav";
import { RemindersView } from "./reminders";
import { Card } from "./ui";
import { useRefreshed, WaitingView } from "./waiting";

const RESET_DONE = {
  password: "Your password was reset on {at} IST",
  authenticator: "Your authenticator was reset on {at} IST",
  both: "Your password and authenticator was reset on {at} IST",
};

/** What the officer set anew alone since the sign-in before, the newest first. */
function secretsChanged(me: Me): { factor: "password" | "authenticator"; at: string; block?: number }[] {
  return JSON.parse(me.secrets_changed ?? "[]");
}

/** The changes of the officer's account that /api/me tells, the newest first. */
function accountChanges(me: Me): AccountChange[] {
  if (!me.account_changed_at) return [];
  const newest = {
    block: me.account_changed_block, at: me.account_changed_at, role: me.account_changed_role!, active: me.account_changed_active === "true",
    reset: me.account_changed_reset, new_cert: me.account_changed_new_cert, proposed_by: me.account_changed_proposed_by!,
    confirmed_by: me.account_changed_confirmed_by!,
  };
  return [newest, ...(JSON.parse(me.account_changes_earlier ?? "[]") as AccountChange[])];
}

function accountRows(me: Me): ReactNode[] {
  return [
    ...accountChanges(me).map((c) => (
      <li className="row" key={c.block ?? c.at}>
        <span className="grow">
          {c.reset
            ? t(RESET_DONE[c.reset], { at: formatDateTime(c.at) })
            : t("Your account was changed on {at} IST: role {role}, {state}", { at: formatDateTime(c.at), role: t(ROLE_NAMES[c.role]), state: c.active ? t("active") : t("deactivated") })}
          {c.block && ` ${t("(ledger block #{n})", { n: c.block })}`}.
          {c.new_cert && <span className="sub">{tx("Your certificate was replaced. New SHA-256 fingerprint: {sha}.", { sha: <span className="mono">{c.new_cert}</span> })}</span>}
          <span className="sub">{t("Proposed by {proposer}, confirmed by {confirmer}. If you did not expect this, tell the Auditor.", { proposer: c.proposed_by, confirmer: c.confirmed_by })}</span>
        </span>
      </li>
    )),
    ...secretsChanged(me).map((c) => (
      <li className="row" key={`${c.at} ${c.factor}`}>
        <span className="grow">
          {t(c.factor === "password" ? "Your password was changed on {at} IST{block}. If you did not do this, tell the Auditor." : "Your authenticator device was changed on {at} IST{block}. If you did not do this, tell the Auditor.",
            { at: formatDateTime(c.at), block: c.block ? ` ${t("(ledger block #{n})", { n: c.block })}` : "" })}
        </span>
      </li>
    )),
  ];
}

const waitingCount = (d: Waiting) => d.to_sign.length + d.user_changes.length + (d.lists?.length ?? 0) + (d.releases?.length ?? 0);
const reminderCount = (d: Reminders) => d.due.length + d.seals.length + d.certificates.length;

const EVERY_MS = 20_000;

/** How many entries a list has: undefined until it was read, null when it could not be read. */
type Known = number | null | undefined;

/** Reads one list for the bell and tells how many entries it has. */
function Part<T>({ path, count, onCount, children }: { path: string; count: (d: T) => number; onCount: (n: Known) => void; children: (d: T, again: () => void) => ReactNode }) {
  const { load, again, failed } = useRefreshed<T>(path, EVERY_MS);
  const n = load.state === "loading" ? undefined : load.state === "error" || failed ? null : count(load.data);
  useEffect(() => onCount(n), [n]);
  if (load.state === "loading") return null;
  if (load.state === "error") {
    return (
      <p className="empty" role="alert">
        {t("This list could not be read.")} {load.error.message}{" "}
        <button type="button" className="link" onClick={again}>{t("Try again")}</button>
      </p>
    );
  }
  return <>{children(load.data, again)}{failed && <p className="empty" role="status">{t("This list could not be read again. What it shows may be old.")}</p>}</>;
}

/** `accountsOnly`: the Auditor server, which has no reminders and no list of waiting signatures. */
export function Bell({ me, accountsOnly }: { me: Me; accountsOnly?: boolean }) {
  const signs = !accountsOnly && me.role !== "super_admin";
  const [waiting, setWaiting] = useState<Known>(signs ? undefined : 0);
  const [reminders, setReminders] = useState<Known>(accountsOnly ? 0 : undefined);
  const [seen, setSeen] = useState(0);
  const panel = useRef<HTMLDivElement>(null);
  const account = accountRows(me);
  // The number is given to these two only. Without it they are told so: no number would read as none.
  const unknown = me.alerts === undefined && (me.role === "lab_manager" || me.role === "auditor");
  const alerts = me.alerts !== undefined ? t("Alerts: {n}", { n: me.alerts }) : unknown ? t("Alerts: number not known") : t("Alerts");
  const notRead = waiting === null || reminders === null;
  const reading = waiting === undefined || reminders === undefined;
  const count = (waiting ?? 0) + (reminders ?? 0) + Math.max(0, account.length - seen);
  const nothing = !me.alerts && !unknown && !notRead && !reading && count === 0 && account.length === 0;
  return (
    <>
      <button type="button" className={me.alerts || count ? "bell rings" : "bell"} popoverTarget="notices" title={t("Notices")}>
        <span className="sr-only">{t("Notices.")}</span>
        <span role="img" aria-label={alerts}><Icon name="bell" /></span>
        {me.alerts ? <b className="count alert-count">{me.alerts}</b> : unknown ? <b>?</b> : null}
        {count > 0 ? <b className="count new-count">{count}<span className="sr-only"> {t("new notices")}</span></b> : notRead ? <b>!</b> : null}
      </button>
      <div id="notices" popover="auto" className="notices" ref={panel} role="region" aria-label={t("Notices")}
        onToggle={(ev) => ev.newState === "closed" && setSeen(account.length)}
        onClick={(ev) => (ev.target as Element).closest("a") && panel.current?.hidePopover()}>
        {(me.alerts || unknown) && (
          <Card title={t("Alerts")}>
            <ul>
              <li className="row">
                <span className="grow">
                  {me.alerts ? t(me.alerts === 1 ? "{n} alert is open." : "{n} alerts are open.", { n: me.alerts }) : t("The Auditor server does not answer, so the number of alerts is not known.")}
                </span>
                <a className="btn" href={href("alerts")}>{t("Open")}</a>
              </li>
            </ul>
          </Card>
        )}
        {signs && (
          <Part<Waiting> path="/api/waiting" count={waitingCount} onCount={setWaiting}>
            {(d, again) => (waitingCount(d) + d.mine.length > 0 || d.releases_unknown ? <WaitingView data={d} onRefresh={again} /> : null)}
          </Part>
        )}
        {!accountsOnly && (
          <Part<Reminders> path="/api/reminders" count={reminderCount} onCount={setReminders}>
            {(d) => <RemindersView data={d} now={new Date()} />}
          </Part>
        )}
        {account.length > 0 && <Card title={t("Your account")}><ul>{account}</ul></Card>}
        {reading && <p className="empty" role="status">{t("Reading what waits for you…")}</p>}
        {nothing && <p className="empty alone">{t("Nothing new. Documents to sign, reminders and changes of your account are shown here.")}</p>}
      </div>
    </>
  );
}

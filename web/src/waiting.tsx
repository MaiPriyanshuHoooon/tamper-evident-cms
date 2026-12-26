// Actions that wait for an officer's signature (ui-spec §4.1): a further signature of an action started by
// another officer, and the confirmation of a user change. Being asked to sign gives no access to the case, so the
// page shows what is signed and no more.
import { m, SignedInEnglish, t } from "./i18n";
import { useEffect, useState } from "react";
import { commitActions, commitUserChange, ME_CHANGED, prepareConfirmation, refuseAction, request, type ResetWhat, type UserChange, type Waiting, type WaitingAction } from "./api";
import { isSigning, useSigning } from "./busy";
import { formatDateTime, lastDay } from "./format";
import { signedRows } from "./labels";
import { ActionButton, type Outcome } from "./motion";
import { href, ROLE_NAMES } from "./nav";
import { ensureSitting, failureText, outcomeUnknown, useLeaveSignal, waitingWords } from "./sign";
import { sign, SignerError } from "./signer";
import { awaitingAuditor, Status } from "./status";
import { Card, Loaded, Note, PageHead, useLoad, type Load } from "./ui";

// The actions of several signers and the confirmation, in the words of the pages.
const ACTIONS: Record<string, string> = {
  "case.io_changed": m("Change of Investigating Officer"),
  "record.corrected": m("Correction of a record"),
  "item.reassigned": m("Change of analyst"),
  "user.confirmed": m("Confirmation of a user change"),
};
const signedName = (action: string) => ACTIONS[action] ?? action.replaceAll(".", " "); // in English
const actionName = (action: string) => t(signedName(action));
const before = (iso: string) => t("Sign before {time} IST", { time: formatDateTime(iso) });

interface Content {
  for?: string;
  actor: string;
  role: string;
  id: string;
  time: string;
  data: unknown;
}
export const decode = (content: string): Content =>
  JSON.parse(new TextDecoder().decode(Uint8Array.from(atob(content), (c) => c.charCodeAt(0)))) as Content;

/** Signs the bytes the server holds. Nothing is prepared again: every signer signs the same content. */
export async function signWaiting(item: WaitingAction, signal: AbortSignal): Promise<Outcome> {
  let sent = false;
  try {
    await ensureSitting(signal);
    const { chain, signatures } = await sign([item.content], signal);
    sent = true;
    const { blocks, waiting } = await commitActions([{ id: item.id, chain, signature: signatures[0] ?? "" }]);
    if (waiting) return { ok: true, message: waitingWords(waiting) };
    if (blocks.length !== 1) throw new SignerError("failed", t("The server's answer was not complete."));
    return { ok: true, message: awaitingAuditor(t("Saved as block {n}.", { n: blocks[0]!.block })) };
  } catch (e) {
    const saved = outcomeUnknown(e, sent) ? t("It is not known whether this was saved. Check the custody history before you sign again.") : t("Nothing was saved.");
    return { ok: false, message: `${saved} ${failureText(e)}` };
  }
}

/** The server makes the confirmation with the name, role and certificate of the proposal; then it is signed. */
export async function signConfirmation(proposal: string, signal: AbortSignal): Promise<Outcome> {
  let sent = false;
  try {
    await ensureSitting(signal);
    const prepared = await prepareConfirmation(proposal);
    const { chain, signatures } = await sign([prepared.content], signal);
    sent = true;
    const { block } = await commitUserChange({ id: prepared.id, chain, signature: signatures[0] ?? "" });
    return { ok: true, message: awaitingAuditor(t("Confirmed and saved as block {n}.", { n: block })) };
  } catch (e) {
    const saved = outcomeUnknown(e, sent) ? t("It is not known whether this was saved. Open the list again before you sign.") : t("Nothing was saved.");
    return { ok: false, message: `${saved} ${failureText(e)}` };
  }
}

async function drop(id: string, done: string): Promise<Outcome> {
  try {
    await refuseAction(id);
    return { ok: true, message: `${done} ${t("Nothing was saved.")}` };
  } catch (e) {
    return { ok: false, message: failureText(e) };
  }
}

const Withdraw = ({ id }: { id: string }) => <ActionButton once act={() => drop(id, t("Withdrawn."))}>{t("Withdraw")}</ActionButton>;

const stillToSign = (item: WaitingAction) => item.signers.filter((s) => !s.signed).map((s) => s.name).join(t(", then "));

export function WaitingView({ data, onRefresh }: { data: Waiting; onRefresh?: () => void }) {
  const { lists = [], releases = [], releases_unknown: unknown } = data;
  const count = data.to_sign.length + data.user_changes.length + lists.length + releases.length;
  return (
    <div className="stack waiting-list">
      <Card
        title={t("Waiting for your signature")}
        action={onRefresh && <button type="button" className="btn" onClick={onRefresh}>{t("Refresh")}</button>}
      >
        {count === 0 && !unknown && <p className="empty">{t("Nothing is waiting for your signature.")}</p>}
        {unknown && <p className="empty">{t("The Auditor server cannot be reached, so whether the release of a hold waits for you cannot be asked.")}</p>}
        <ul>
          {data.to_sign.map((i) => (
            <li className="row" key={i.id}>
              <span className="grow">
                {t("Case")} <span className="mono">{i.case_ref}</span> · {actionName(i.action)}
                <span className="sub">{t("Started by {name}", { name: i.started_by })} · {before(i.expires_at)}</span>
              </span>
              <a className="btn primary" href={href("cosign", i.id)}>{t("Open")}</a>
            </li>
          ))}
          {data.user_changes.map((c) => (
            <li className="row" key={c.proposal}>
              <span className="grow">
                {c.acting
                  ? t(c.acting.ends ? "End of an appointment · {name} for {other}" : "Acting officer · {name} for {other}", { name: c.name, other: c.acting.for_name })
                  : `${t(c.reset ? "Reset of sign-in" : "User change")} · ${c.name} · ${ROLE_NAMES[c.role] ? t(ROLE_NAMES[c.role]) : c.role}`}
                <span className="sub">{t("Proposed by {name}", { name: c.proposed_by })}{c.active ? "" : ` · ${t("the account is to be closed")}`}</span>
              </span>
              <a className="btn primary" href={href("cosign", c.proposal)}>{t("Open")}</a>
            </li>
          ))}
          {releases.map((r) => (
            <li className="row" key={r.alert}>
              <span className="grow">
                {t("Release of a hold")} · {r.case_ref ? <>{t("Case")}{" "} <span className="mono">{r.case_ref}</span></> : t("the whole ledger")}
                <span className="sub">{t("The Auditor has signed. You sign second.")}</span>
              </span>
              <a className="btn primary" href={href("alerts")}>{t("Open")}</a>
            </li>
          ))}
          {lists.map((l) => (
            <li className="row" key={l.id}>
              <span className="grow">
                {t("New list of cancelled certificates")}
                <span className="sub">{t("Brought in by {name}", { name: l.started_by })} · {before(l.expires_at)}</span>
              </span>
              <a className="btn primary" href={href("revocation-lists")}>{t("Open")}</a>
            </li>
          ))}
        </ul>
      </Card>
      {data.mine.length > 0 && (
        <Card title={t("Started by you")}>
          <ul>
            {data.mine.map((i) => (
              <li className="row" key={i.id}>
                <span className="grow">
                  {t("Case")} <span className="mono">{i.case_ref}</span> · {actionName(i.action)}
                  <span className="sub">{t("Waiting for {names} · {time}. Nothing is saved until then.", { names: stillToSign(i), time: before(i.expires_at) })}</span>
                </span>
                <Withdraw id={i.id} />
              </li>
            ))}
          </ul>
        </Card>
      )}
    </div>
  );
}

export function CosignView({ item }: { item: WaitingAction }) {
  const leave = useLeaveSignal();
  const c = decode(item.content);
  const names = Object.fromEntries(item.signers.map((s) => [s.user_id, s.name]));
  // Signed or refused: there is nothing more for this officer to do here.
  const [done, setDone] = useState(false);
  const signing = useSigning();
  // A refusal ends the action for everybody, so it is asked about.
  const refuse = async (): Promise<Outcome> =>
    window.confirm(t("Refuse to sign? The action ends for every officer and nothing is saved.")) ? drop(item.id, t("Refused.")) : { ok: false, message: "" };
  const once = async (act: Promise<Outcome>) => {
    const outcome = await act;
    if (outcome.ok) setDone(true);
    return outcome;
  };
  return (
    <>
      <PageHead trail={t("Home › Waiting for your signature")} title={actionName(item.action)}>
        <span>{t("Case {ref} · started by {name}", { ref: item.case_ref, name: item.started_by })}</span>
      </PageHead>
      <div className="columns">
        <Card title={t("What you sign")} note={t("Your signing program shows the same")}>
          <SignedInEnglish />
        <dl className="pairs" lang="en">
            <dt>Action</dt><dd>{signedName(item.action)}</dd>
            <dt>Case</dt><dd className="mono">{item.case_ref}</dd>
            <dt>First officer</dt><dd>{names[c.actor] ? `${names[c.actor]} (${c.actor})` : c.actor}</dd>
            <dt>Role</dt><dd>{(ROLE_NAMES as Record<string, string>)[c.role] ?? c.role}</dd>
            {c.for && (
              <><dt>Acting for</dt><dd className="mono">{c.for}</dd></>
            )}
            <dt>Time</dt><dd className="mono">{formatDateTime(c.time)} IST</dd>
            <dt>One-time ID</dt><dd className="mono">{c.id}</dd>
            {signedRows(c.data, names).map(([name, value]) => (
              <div className="pair" key={name}><dt>{name}</dt><dd>{value}</dd></div>
            ))}
          </dl>
        </Card>
        <Card title={t("Signatures")} note={before(item.expires_at)}>
          <ol>
            {item.signers.map((s) => (
              <li className="row" key={s.user_id}>
                <span className="grow">{s.name}<span className="sub">{ROLE_NAMES[s.role] ? t(ROLE_NAMES[s.role]) : s.role}</span></span>
                {s.signed ? <Status kind="done" label={t("Signed")} /> : <Status kind="waiting" label={t("Awaiting")} />}
              </li>
            ))}
          </ol>
          <Note>{t("Nothing is saved until every officer has signed. Signing gives you no access to the case.")}</Note>
          <div className="card-foot">
            <ActionButton className="primary" icon="usb" signs disabled={done} act={() => once(signWaiting(item, leave()))}>{t("Sign")}</ActionButton>
            <ActionButton disabled={done || signing} act={() => once(refuse())}>{t("Refuse")}</ActionButton>
          </div>
        </Card>
      </div>
    </>
  );
}

function AppointmentView({ change, acting }: { change: UserChange; acting: NonNullable<UserChange["acting"]> }) {
  const leave = useLeaveSignal();
  return (
    <>
      <PageHead trail={t("Home › Waiting for your signature")} title={acting.ends ? t("Confirm the end of an appointment") : t("Confirm an acting officer")}>
        <span>{t("Proposed by {name}", { name: change.proposed_by })}</span>
      </PageHead>
      <Card title={acting.ends ? t("The appointment that ends now") : t("The appointment after your confirmation")} note={t("Your signing program shows the same")}>
        <SignedInEnglish />
        <dl className="pairs" lang="en">
          <dt>Acting officer</dt><dd><strong>{change.name}</strong> <span className="mono">({change.user_id})</span></dd>
          <dt>Acts for</dt><dd><strong>{acting.for_name}</strong> <span className="mono">({acting.for})</span></dd>
          <dt>In the role</dt><dd>{ROLE_NAMES[acting.role] ?? acting.role}</dd>
          <dt>First day</dt><dd>{formatDateTime(acting.from).slice(0, 11)}</dd>
          <dt>Last day</dt><dd>{lastDay(acting.until)}</dd>
          <dt>Proposed by</dt><dd>{change.proposed_by}</dd>
        </dl>
        <Note>{t("Check the two officers and the days before you sign. If anything is wrong, do not sign.")}</Note>
        <div className="card-foot">
          <ActionButton className="primary" icon="usb" signs once act={() => signConfirmation(change.proposal, leave())}>{t("Confirm and sign")}</ActionButton>
        </div>
      </Card>
    </>
  );
}

const RESETS: Record<ResetWhat, string> = {
  password: m("Reset the password"), authenticator: m("Reset the authenticator device"), both: m("Reset the password and the authenticator device"),
};

function ResetView({ change, reset }: { change: UserChange; reset: ResetWhat }) {
  const leave = useLeaveSignal();
  return (
    <>
      <PageHead trail={t("Home › Waiting for your signature")} title={t("Confirm a reset of sign-in")}>
        <span>{t("Proposed by {name}", { name: change.proposed_by })}</span>
      </PageHead>
      <Card title={t(RESETS[reset])} note={t("Your signing program shows the same")}>
        <SignedInEnglish />
        <dl className="pairs" lang="en">
          <dt>Name</dt><dd><strong>{change.name}</strong></dd>
          <dt>User ID</dt><dd className="mono">{change.user_id}</dd>
          <dt>Role (unchanged)</dt><dd>{ROLE_NAMES[change.role] ?? change.role}</dd>
          <dt>Certificate fingerprint (SHA-256, unchanged)</dt><dd className="mono">{change.cert_sha256}</dd>
          <dt>Reason</dt><dd>{change.reason}</dd>
          <dt>Proposed by</dt><dd>{change.proposed_by}</dd>
        </dl>
        <Note>
          {t("Make sure that this officer asked for it. After you sign, the old one stops working at once and the officer is signed out. The officer sets a new one with the own DSC within 24 hours.")}
        </Note>
        <div className="card-foot">
          <ActionButton className="primary" icon="usb" signs once act={() => signConfirmation(change.proposal, leave())}>{t("Confirm and sign")}</ActionButton>
        </div>
      </Card>
    </>
  );
}

export function UserChangeView({ change }: { change: UserChange }) {
  const leave = useLeaveSignal();
  if (change.acting) return <AppointmentView change={change} acting={change.acting} />;
  if (change.reset) return <ResetView change={change} reset={change.reset} />;
  return (
    <>
      <PageHead trail={t("Home › Waiting for your signature")} title={t("Confirm a user change")}>
        <span>{t("Proposed by {name}", { name: change.proposed_by })}</span>
      </PageHead>
      <Card title={t("The record after your confirmation")} note={t("Your signing program shows the same")}>
        <SignedInEnglish />
        <dl className="pairs" lang="en">
          <dt>Name</dt><dd><strong>{change.name}</strong></dd>
          <dt>User ID</dt><dd className="mono">{change.user_id}</dd>
          <dt>Role</dt><dd>{ROLE_NAMES[change.role] ?? change.role}</dd>
          <dt>Account</dt><dd>{change.active ? "Active" : <strong>Deactivate the account</strong>}</dd>
          <dt>Certificate fingerprint (SHA-256)</dt><dd className="mono">{change.cert_sha256}</dd>
          <dt>Proposed by</dt><dd>{change.proposed_by}</dd>
        </dl>
        <Note>{t("Check the name, the role and the fingerprint before you sign. If anything is wrong, do not sign.")}</Note>
        <div className="card-foot">
          <ActionButton className="primary" icon="usb" signs once act={() => signConfirmation(change.proposal, leave())}>{t("Confirm and sign")}</ActionButton>
        </div>
      </Card>
    </>
  );
}

const EVERY_MS = 20_000;
const IN_USE_MS = 5 * 60_000;
/** Each request keeps the sign-in alive, so the list is asked for only while somebody is at the page: an
 * unattended sign-in must still end. */
export const shouldRefresh = (inView: boolean, unusedMs: number) => inView && unusedMs < IN_USE_MS;

/** One turn of the refresh: the page is read again, and the frame is told to read the officer's state too. */
export function refreshTick(inView: boolean, unusedMs: number, read: () => void, tell: () => void) {
  // What a signing was started from stays on the screen until its answer is shown.
  if (isSigning() || !shouldRefresh(inView, unusedMs)) return;
  tell();
  read();
}

/** Reads a page and then, while somebody is at it, reads it again: the parts change in place, so typed text and the
 * focus stay. `failed` tells that the last reading did not succeed, so what is shown may be old. */
export function useRefreshed<T>(path: string, everyMs: number) {
  const [load, retry] = useLoad<T>(path);
  const [fresh, setFresh] = useState<{ path: string; data: T }>();
  const [failed, setFailed] = useState(false);
  useEffect(() => {
    let used = Date.now();
    let open = true;
    setFresh(undefined);
    setFailed(false);
    const note = () => {
      used = Date.now();
    };
    const events = ["pointermove", "pointerdown", "keydown", "scroll"] as const;
    events.forEach((e) => window.addEventListener(e, note, { passive: true }));
    const read = () =>
      void request<T>("GET", path).then(
        (data) => open && (setFresh({ path, data }), setFailed(false)),
        () => open && setFailed(true),
      );
    const tell = () => window.dispatchEvent(new Event(ME_CHANGED));
    const timer = setInterval(() => refreshTick(document.visibilityState === "visible", Date.now() - used, read, tell), everyMs);
    return () => {
      open = false;
      clearInterval(timer);
      events.forEach((e) => window.removeEventListener(e, note));
    };
  }, [path, everyMs]);
  const again = () => {
    setFresh(undefined);
    setFailed(false);
    retry();
  };
  const shown: Load<T> = load.state === "ok" && fresh?.path === path ? { state: "ok", data: fresh.data } : load;
  return { load: shown, again, failed };
}

/** The proposals to confirm alone, for the page User changes. */
export const userChangesOnly = (d: Waiting): Waiting =>
  ({ ...d, to_sign: [], mine: [], lists: [], releases: [], releases_unknown: false });

/** The list on a dashboard, read again quietly: the rows change in place. */
export function WaitingPanel({ only = (d: Waiting) => d }: { only?: (d: Waiting) => Waiting }) {
  const { load, again, failed } = useRefreshed<Waiting>("/api/waiting", EVERY_MS);
  return (
    <Loaded load={load} retry={again}>
      {(d) => (
        <>
          <WaitingView data={only(d)} onRefresh={again} />
          {failed && <p className="sub" role="status">{t("The waiting list could not be read again. Use Refresh.")}</p>}
        </>
      )}
    </Loaded>
  );
}

function Cosign({ id }: { id: string }) {
  // Read once: the screen keeps showing what was signed, with the answer under the button.
  const [load, retry] = useLoad<Waiting>("/api/waiting");
  return (
    <Loaded load={load} retry={retry}>
      {(d) => {
        const item = d.to_sign.find((i) => i.id === id);
        if (item) return <CosignView item={item} />;
        const change = d.user_changes.find((c) => c.proposal === id);
        if (change) return <UserChangeView change={change} />;
        return (
          <>
            <PageHead trail={t("Home")} title={t("Waiting for your signature")} />
            {id && <Card title={t("This action")}><p className="empty">{t("This is no longer waiting for your signature.")}</p></Card>}
            <WaitingView data={d} onRefresh={retry} />
          </>
        );
      }}
    </Loaded>
  );
}

export const CosignScreen = ({ id }: { id: string }) => <Cosign key={id} id={id} />;

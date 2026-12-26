// The screen of installation: the first three users of an empty system (D-9, FR-ADM-04; installation guide
// §11.1; SDS §11). The officers use one computer in turn, each with their own DSC token. Nobody has a sign-in
// yet, and the server says which step is next, so an interrupted installation goes on where it stopped.
import { m, t } from "./i18n";
import { useCallback, useEffect, useRef, useState, type FormEvent } from "react";
import { asApiError, request, type Prepared, type Role } from "./api";
import { Icon } from "./icons";
import { ROLE_NAMES } from "./nav";
import { failureText, lockToken, outcomeUnknown, pairForSetup, stepFailure } from "./sign";
import { sign, SignerError } from "./signer";
import { Banner, Table, TopBar } from "./ui";
import { useLeavePage } from "./useLeavePage";

type FirstRole = Extract<Role, "super_admin" | "lab_manager" | "auditor">;

interface SetupRecord {
  user_id: string;
  name: string;
  role: FirstRole;
  cert_sha256: string;
}
interface Proposal extends SetupRecord {
  id: string;
  proposer: string;
}
export type InstallationState = { open: true; users: SetupRecord[]; proposals: Proposal[] } | { open: false };
type OpenState = Extract<InstallationState, { open: true }>;

const PATH = "/api/setup/installation";
const readState = () => request<InstallationState>("GET", PATH);

/** False whenever it cannot be told, so that the sign-in page offers installation only when it is sure. */
export async function installationOpen(): Promise<boolean> {
  try {
    return (await readState()).open === true;
  } catch {
    return false;
  }
}

// The order of the installation guide §11.1. `by` signs; `of` is whose record it is.
const STEPS: { by: FirstRole; of: FirstRole; propose: boolean; words: string }[] = [
  { by: "super_admin", of: "super_admin", propose: true, words: m("The Super Admin proposes their own record") },
  { by: "lab_manager", of: "lab_manager", propose: true, words: m("The Lab Manager proposes their own record") },
  { by: "super_admin", of: "auditor", propose: true, words: m("The Super Admin proposes the Auditor") },
  { by: "lab_manager", of: "auditor", propose: false, words: m("The Lab Manager confirms the Auditor") },
  { by: "auditor", of: "super_admin", propose: false, words: m("The Auditor confirms the Super Admin") },
  { by: "auditor", of: "lab_manager", propose: false, words: m("The Auditor confirms the Lab Manager") },
];

const ofRole = <T extends SetupRecord>(records: T[], role: FirstRole) => records.find((r) => r.role === role);

/** The first step that is not finished; -1 if every one is. */
const currentStep = (s: OpenState) =>
  STEPS.findIndex((step) => !(ofRole(s.users, step.of) || (step.propose && ofRole(s.proposals, step.of))));

/** Reads the new officer's certificate from their token (step 3), and locks the token again. */
export async function readCertificate(signal: AbortSignal): Promise<string[]> {
  let chain: string[];
  try {
    chain = (await pairForSetup(signal)).chain;
  } catch (e) {
    const warning = await lockToken();
    if (!warning) throw e;
    throw new SignerError("failed", `${failureText(e)} ${warning}`);
  }
  const warning = await lockToken();
  if (warning) throw new SignerError("failed", warning);
  return chain;
}

export interface StepOutcome {
  ok: boolean;
  message: string;
  /** The token may still be unlocked; the message says so. */
  warning?: boolean;
  next?: InstallationState;
}

export async function signStep(
  state: InstallationState,
  input: { userId?: string; name?: string; chain?: string[] },
  signal: AbortSignal,
): Promise<StepOutcome> {
  const at = state.open ? currentStep(state) : -1;
  const step = STEPS[at];
  if (!state.open || !step) return { ok: false, message: t("Installation has ended. Nothing was done.") };

  const userId = (input.userId ?? "").trim();
  const name = (input.name ?? "").trim();
  // An officer who proposes the own record is the one named in it; any other signer has a record already.
  const actor = step.propose && step.by === step.of ? userId : (ofRole(state.users, step.by) ?? ofRole(state.proposals, step.by))?.user_id;
  const proposal = step.propose ? undefined : ofRole(state.proposals, step.of)?.id;
  if (step.propose && step.by !== step.of && !input.chain?.length) {
    return { ok: false, message: t("Read the {role}'s certificate first. Nothing was done.", { role: t(ROLE_NAMES[step.of]) }) };
  }
  if (step.propose && (!userId || !name)) return { ok: false, message: t("Type the user ID and the name. Nothing was done.") };
  if (!actor || (!step.propose && !proposal)) {
    return { ok: false, message: t("A record that this step needs is missing. Load the page again. Nothing was done.") };
  }

  let sent = false;
  let outcome: StepOutcome;
  try {
    const own = (await pairForSetup(signal)).chain;
    const form = step.propose
      ? { action: "user.proposed", actor, role: step.by, record: { user_id: userId, name, role: step.of, chain: input.chain ?? own } }
      : { action: "user.confirmed", actor, role: step.by, proposal };
    const prepared = await request<Prepared>("POST", `${PATH}/prepare`, form);
    const { chain, signatures } = await sign([prepared.content], signal);
    sent = true;
    await request("POST", `${PATH}/commit`, { id: prepared.id, chain, signature: signatures[0] ?? "" });
    outcome = { ok: true, message: t("Step {n} is signed and saved.", { n: at + 1 }) };
  } catch (e) {
    const words = stepFailure(e);
    outcome = { ok: false, message: outcomeUnknown(e, sent) ? `${t("It is not known whether this step was saved. Look at the list of records.")} ${words}` : words };
  }
  // The next officer uses the same computer, so the token is locked on every path.
  const warning = await lockToken();
  if (warning) outcome = { ...outcome, warning: true, message: `${outcome.message} ${warning}` };
  if (!outcome.ok) return outcome;
  try {
    return { ...outcome, next: await readState() };
  } catch (e) {
    return { ...outcome, message: `${outcome.message} ${t("The list could not be read again. Load the page again.")} ${asApiError(e).message}` };
  }
}

// ---- the screen

/** Who proposed a record (D-9): the name, where the proposer has a record of their own, and the user ID. */
function proposedBy(state: OpenState, userId: string) {
  const known = [...state.users, ...state.proposals].find((r) => r.user_id === userId);
  return known ? `${known.name} (${userId})` : userId;
}

function Records({ state }: { state: OpenState }) {
  const rows = [
    ...state.users.map((r) => ({ ...r, id: "", proposer: "", state: m("Confirmed") })),
    ...state.proposals.map((r) => ({ ...r, state: m("Proposed, not yet confirmed") })),
  ];
  return (
    <section className="card">
      <div className="card-head">
        <h2>{t("Records so far")}</h2>
        <span className="card-note">{t("Compare before you sign")}</span>
      </div>
      <Table
        label={t("Records so far")}
        rows={rows}
        rowKey={(r) => r.id || r.user_id}
        empty={t("No record yet.")}
        columns={[
          { head: t("Role"), cell: (r) => t(ROLE_NAMES[r.role]) },
          { head: t("User ID"), cell: (r) => <span className="mono">{r.user_id}</span> },
          { head: t("Name"), cell: (r) => r.name },
          { head: t("Certificate fingerprint (SHA-256)"), cell: (r) => <span className="mono full-hash">{r.cert_sha256}</span> },
          { head: t("One-time ID of the proposal"), cell: (r) => (r.id ? <span className="mono full-hash">{r.id}</span> : "—") },
          { head: t("Proposed by"), cell: (r) => (r.proposer ? proposedBy(state, r.proposer) : "—") },
          { head: t("State"), cell: (r) => t(r.state) },
        ]}
      />
    </section>
  );
}

interface ViewProps {
  state: InstallationState;
  certificateRead?: boolean;
  finished?: boolean;
  /** A refusal or a warning. */
  message?: string;
  /** What has just been done. */
  done?: string;
  busy?: boolean;
  onRead?: () => void;
  onSign?: (fields: { userId: string; name: string }) => void;
  onCancel?: () => void;
}

function Step({ state, at, certificateRead, busy, onRead, onSign, onCancel }: ViewProps & { state: OpenState; at: number }) {
  const step = STEPS[at]!;
  const signer = t(ROLE_NAMES[step.by]);
  const other = step.propose && step.by !== step.of ? t(ROLE_NAMES[step.of]) : "";
  const confirmed = step.propose ? undefined : ofRole(state.proposals, step.of);
  const submit = (ev: FormEvent<HTMLFormElement>) => {
    ev.preventDefault();
    const f = new FormData(ev.currentTarget);
    onSign?.({ userId: String(f.get("user_id") ?? ""), name: String(f.get("name") ?? "") });
  };
  const needsCertificate = other !== "" && !certificateRead;
  return (
    <form className="card sign-in" onSubmit={submit}>
      <h2>{t("Step {n}: {words}", { n: at + 1, words: t(step.words) })}</h2>
      {step.propose && (
        <>
          <label>
            {other ? t("User ID of the {role}", { role: other }) : t("Your user ID")}
            <input name="user_id" autoComplete="off" autoCapitalize="none" spellCheck={false} required />
          </label>
          <label>
            {other ? t("Name of the {role}", { role: other }) : t("Your name")}
            <input name="name" autoComplete="off" required />
          </label>
        </>
      )}
      {confirmed && (
        <p>
          {t("You confirm {name} ({id}), proposed by {proposer}. The signing program shows the one-time ID of the proposal (field \"proposal\"), the name, role and certificate fingerprint. Compare them with the list and with the note of the owner.",
            { name: confirmed.name, id: confirmed.user_id, proposer: proposedBy(state, confirmed.proposer) })}
        </p>
      )}
      {needsCertificate ? (
        <p>{t("First the {role}'s DSC token is needed, to read the certificate. Put the {role}'s DSC token in the computer.", { role: other })}</p>
      ) : (
        <p>
          {other && `${t("The {role}'s certificate is read. Take that token out.", { role: other })} `}
          {t("Put the {role}'s DSC token in the computer. The {role} types the PIN in the signing program.", { role: signer })}
        </p>
      )}
      {busy ? (
        <>
          <p className="btn wide waiting" role="status"><Icon name="usb" size={16} />{t("Waiting for your DSC… Answer in the signing program.")}</p>
          <button key="cancel" type="button" className="link" onClick={onCancel}>{t("Cancel")}</button>
        </>
      ) : needsCertificate ? (
        <button key="read" type="button" className="btn primary wide" onClick={onRead}><Icon name="usb" size={16} />{t("Read the {role}'s certificate", { role: other })}</button>
      ) : (
        <>
          <button key="sign" className="btn primary wide"><Icon name="usb" size={16} />{t("Sign")}</button>
          {other && <button key="again" type="button" className="link" onClick={onRead}>{t("Read the certificate again")}</button>}
        </>
      )}
    </form>
  );
}

export function InstallationView(props: ViewProps) {
  const { state, finished, message, done } = props;
  if (!state.open) {
    return (
      <section className="card sign-in">
        <h1>{finished ? t("Installation is finished") : t("Installation has ended")}</h1>
        {message && <p className="form-error" role="alert"><Icon name="ban" size={16} />{message}</p>}
        {finished ? (
          <>
            <p>
              {t("The three first users are saved. Each of them now sets a password and an authenticator device, alone, with their own DSC token. The Auditor does this a second time on the Auditor server's own pages.")}
            </p>
            <a className="btn primary wide" href="#/first-password">{t("Set your password and authenticator")}</a>
          </>
        ) : (
          <p>{t("These steps cannot be opened again.")}</p>
        )}
        <a href="#/">{t("Go to sign-in")}</a>
      </section>
    );
  }
  const at = currentStep(state);
  return (
    <>
      <div className="setup-grid">
        <section className="card sign-in">
          <h1>{t("Installation: the first users")}</h1>
          <p>
            {t("The first Super Admin, Lab Manager and Auditor make these records together, on this computer, each with their own DSC token. A step that is finished stays.")}
          </p>
          <ol className="steps-list">
            {STEPS.map((s, i) => (
              <li key={s.words} className={i === at ? "now" : undefined} aria-current={i === at ? "step" : undefined}>
                <Icon name={i === at ? "progress" : at < 0 || i < at ? "check" : "clock"} size={20} />
                <div>
                  {i + 1}. {t(s.words)}
                  <small>{at < 0 || i < at ? t("Done") : i === at ? t("Do this now") : t("Later")}</small>
                </div>
              </li>
            ))}
          </ol>
          <a href="#/">{t("Go to sign-in")}</a>
        </section>
        <div className="stack">
          {done && <p className="card sign-in said" role="status">{done}</p>}
          {message && <p className="card sign-in said form-error shake" role="alert"><Icon name="ban" size={16} />{message}</p>}
          {at >= 0 && <Step key={at} {...props} state={state} at={at} />}
        </div>
      </div>
      <Records state={state} />
    </>
  );
}

export function InstallationPage() {
  const [state, setState] = useState<InstallationState>();
  const [failed, setFailed] = useState("");
  const [chain, setChain] = useState<string[]>();
  const [busy, setBusy] = useState(false);
  const [message, setMessage] = useState("");
  const [done, setDone] = useState("");
  const [finished, setFinished] = useState(false);
  const attempt = useRef<AbortController>(null);

  const load = useCallback(() => {
    setFailed("");
    readState().then(setState, (e) => setFailed(asApiError(e).message));
  }, []);
  useEffect(() => {
    load();
    return () => attempt.current?.abort();
  }, [load]);
  useLeavePage(() => {
    attempt.current?.abort();
    setChain(undefined);
  });

  const start = () => {
    attempt.current = new AbortController();
    setBusy(true);
    setMessage("");
    setDone("");
    return attempt.current.signal;
  };
  const read = () => {
    setChain(undefined);
    readCertificate(start())
      .then(setChain, (e) => setMessage(failureText(e)))
      .finally(() => setBusy(false));
  };
  const signNow = async (fields: { userId: string; name: string }) => {
    const outcome = await signStep(state!, { ...fields, chain }, start());
    setBusy(false);
    if (outcome.ok && !outcome.warning) setDone(outcome.message);
    else setMessage(outcome.message);
    if (outcome.ok) {
      setChain(undefined);
      if (outcome.next && !outcome.next.open) setFinished(true);
    }
    // After a refusal the records may differ from the ones shown, for example when a step was already saved.
    if (outcome.next) setState(outcome.next);
    else load();
  };

  return (
    <>
      <TopBar />
      <main className="sign-in-page setup-page">
        {failed && (
          <Banner icon="warning" title={t("This page could not be shown")} right={<button type="button" className="btn" onClick={load}>{t("Try again")}</button>}>
            {failed}
          </Banner>
        )}
        {state ? (
          <InstallationView
            state={state}
            certificateRead={chain !== undefined}
            finished={finished}
            message={message}
            done={done}
            busy={busy}
            onRead={read}
            onSign={signNow}
            onCancel={() => attempt.current?.abort()}
          />
        ) : (
          !failed && <p className="empty" role="status">{t("Loading…")}</p>
        )}
        <p className="recorded"><Icon name="lock" size={15} />{t("Each record is signed with a DSC and kept in the ledger. A refused step is recorded too.")}</p>
      </main>
    </>
  );
}

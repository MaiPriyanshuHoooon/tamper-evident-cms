// An officer who forgot the password, or lost the authenticator, sets that one anew alone (FR-AUTH-01, D-75,
// ADR-042; user guide 1.0a). The same screen serves the Auditor server's own pages.
//
// The password lives only in the form and in the one call that sends it. The new key is shown once.
import { t, tx } from "./text";
import { useEffect, useRef, useState, type FormEvent } from "react";
import { ApiError, request } from "./api";
import { passwordProblem } from "./firstPassword";
import { PasswordInput } from "./password";
import { Icon } from "./icons";
import { QrCode } from "./qr";
import { failureText, lockToken, stepFailure } from "./sign";
import { pair, sign } from "./signer";
import { Card, Choice, Note, TopBar } from "./ui";
import { useLeavePage } from "./useLeavePage";

export type Factor = "password" | "authenticator";

const REFUSED = "Refused. Check your user ID, that your own DSC token is in the computer, and the password or code you typed. If two officers have reset your sign-in, finish that on the first sign-in page instead.";

export interface Shown {
  renewId: string;
  secret: string;
  otpauth: string;
  signature: string;
}

/** Proves the officer by the DSC and the factor that is kept, and signs the record of the change. A new password is
 * stored at once. For a new authenticator the answer holds its key, to be confirmed with a code. */
export async function beginRenewal(
  who: { userId: string; factor: Factor; password: string; otp: string },
  signal: AbortSignal,
): Promise<{ renewId?: string; secret?: string; otpauth?: string; signature?: string; warning?: string }> {
  if (who.factor === "password") {
    const problem = passwordProblem(who.password);
    if (problem) throw new Error(problem);
  }
  let shown = {};
  try {
    const { id, challenge } = await request<{ id: string; challenge: string }>("POST", "/api/setup/renew/challenge");
    const token = await pair(challenge, signal);
    // No body: the Auditor server stores a new password at once.
    const answer = await request<{ renew_id: string; content?: string; secret?: string; otpauth?: string } | undefined>(
      "POST", "/api/setup/renew", { id, user_id: who.userId.trim(), factor: who.factor, password: who.password, otp: who.otp, ...token });
    if (answer) {
      // The main server records the change in the ledger, signed by the officer.
      const signature = answer.content ? ((await sign([answer.content], signal)).signatures[0] ?? "") : "";
      if (who.factor === "password") {
        await request("POST", "/api/setup/renew/confirm", { renew_id: answer.renew_id, otp: "", signature });
      } else {
        shown = { renewId: answer.renew_id, secret: answer.secret, otpauth: answer.otpauth, signature };
      }
    }
  } catch (e) {
    const words = e instanceof ApiError && e.kind === "signed_out" ? t(REFUSED) : stepFailure(e);
    const warning = await lockToken();
    throw new Error(warning ? `${words} ${warning}` : words);
  }
  const warning = await lockToken();
  return { ...shown, ...(warning && { warning }) };
}

export async function confirmRenewal(renewId: string, otp: string, signature: string): Promise<{ ok: boolean; message: string }> {
  try {
    await request("POST", "/api/setup/renew/confirm", { renew_id: renewId, otp, signature });
    return { ok: true, message: t("Your new authenticator is saved.") };
  } catch (e) {
    if (e instanceof ApiError && e.kind === "signed_out") {
      return { ok: false, message: t("Refused. Type the newest code of the new entry on your device. If it is still refused, start again.") };
    }
    const unknown = e instanceof ApiError && ["unreachable", "server"].includes(e.kind);
    return { ok: false, message: `${unknown ? `${t("It is not known whether this was saved. Try the next code, or try to sign in.")} ` : ""}${failureText(e)}` };
  }
}

export type RenewState =
  | { stage: "form"; error?: string }
  | ({ stage: "authenticator"; error?: string } & Shown)
  | { stage: "done"; warning?: string };

interface ViewProps {
  state: RenewState;
  factor: Factor | "both" | "";
  busy?: boolean;
  onFactor?: (f: Factor | "both") => void;
  onBegin?: (who: { userId: string; password: string; again: string; otp: string }) => void;
  onConfirm?: (otp: string) => void;
  onRestart?: () => void;
  onCancel?: () => void;
  /** In Settings: the user ID of the officer who is signed in, and the way back to the choice. */
  own?: string;
  onBack?: () => void;
}

const Problem = ({ words }: { words?: string }) =>
  words ? <p className="form-error" role="alert"><Icon name="ban" size={16} />{words}</p> : null;

const Code = ({ label }: { label: string }) => (
  <label>
    {label}
    <input name="otp" className="otp mono" inputMode="numeric" autoComplete="one-time-code" pattern="[0-9]{6}" maxLength={6} title={t("Six digits")} required />
  </label>
);

export function RenewView({ state, factor, busy, onFactor, onBegin, onConfirm, onRestart, onCancel, own, onBack }: ViewProps) {
  const title = !own ? t("Forgot password or lost phone?") : factor === "password" ? t("Change password") : t("Change authenticator");
  const begin = (ev: FormEvent<HTMLFormElement>) => {
    ev.preventDefault();
    const f = new FormData(ev.currentTarget);
    const password = String(f.get("password"));
    // The present password is typed once.
    const again = factor === "password" ? String(f.get("again")) : password;
    onBegin?.({ userId: String(f.get("user_id")), password, again, otp: String(f.get("otp") ?? "") });
  };
  const confirm = (ev: FormEvent<HTMLFormElement>) => {
    ev.preventDefault();
    onConfirm?.(String(new FormData(ev.currentTarget).get("otp")));
    ev.currentTarget.reset();
  };

  if (state.stage === "done") {
    return (
      <section className="card sign-in">
        <h1>{t("Saved")}</h1>
        <Problem words={state.warning} />
        <p>{t("Your open sign-ins have ended. Sign in again with what you have now.")}</p>
        <p>{t("The code you typed here cannot be used again. Wait for the next code on your device before you sign in.")}</p>
        <a className="btn primary wide" href="#/">{t("Go to sign-in")}</a>
      </section>
    );
  }
  if (state.stage === "authenticator") {
    return (
      <form className={state.error ? "card sign-in shake" : "card sign-in"} onSubmit={confirm}>
        <h1>{t("Add your new authenticator")}</h1>
        <Problem words={state.error} />
        <p>{t("On your authenticator device, add a new account and scan this code with it.")}</p>
        <QrCode text={state.otpauth} label={t("QR code of your authenticator key")} />
        <p>{t("If the device cannot scan, type this key by hand. Choose a code that changes with time (TOTP), 6 digits, every 30 seconds.")}</p>
        <p className="mono secret">{(state.secret.match(/.{1,4}/g) ?? []).join(" ")}</p>
        <p className="muted">{t("This key is shown only once. It works for 10 minutes. The old authenticator stops working when you confirm.")}</p>
        <Code label={t("Code shown by your device")} />
        <button className="btn primary wide" disabled={busy}>{busy ? t("Checking…") : t("Confirm")}</button>
        <button type="button" className="link" onClick={onRestart}>{t("Start again")}</button>
      </form>
    );
  }
  if (busy) {
    return (
      <section className="card sign-in">
        <h1>{title}</h1>
        <p>{t("Use the signing program's own window: type your PIN there, then select Sign. This page never asks for the PIN.")}</p>
        <p className="btn wide waiting" role="status"><Icon name="usb" size={16} />{t("Waiting for your DSC…")}</p>
        <button type="button" className="link" onClick={onCancel}>{t("Cancel and start again")}</button>
      </section>
    );
  }
  return (
    <form className={state.error ? "card sign-in shake" : "card sign-in"} onSubmit={begin}>
      <h1>{title}</h1>
      <Problem words={state.error} />
      {!own && <Choice legend={t("What happened?")} name="factor" value={factor} onChange={(v) => onFactor?.(v)}
        options={[["password", "I forgot my password"], ["authenticator", "I lost my phone (authenticator)"], ["both", "I have lost both"]]} />}
      {!own && <p>
        {tx("If you lost one of the two, you set a new one here yourself, with your own DSC token and the other one. If you have lost both, you cannot do it alone. Two other officers reset your sign-in: tell your Super Admin. Then you set new ones on the {page}, within 24 hours.",
          { page: <a href="#/first-password">{t("first sign-in page")}</a> })}
      </p>}
      {(factor === "password" || factor === "authenticator") && (
        <>
          <p className="muted">{t("Put your DSC token in the computer and start CMS Signing Program.")}</p>
          <label>
            {t("User ID")}
            <input name="user_id" autoComplete="username" autoCapitalize="none" spellCheck={false} required defaultValue={own} readOnly={!!own} />
          </label>
          {factor === "password" ? (
            <>
              <label>
                {t("New password")}
                <PasswordInput aria-label={t("New password")} name="password" autoComplete="new-password" required />
              </label>
              <label>
                {t("Type the password again")}
                <PasswordInput aria-label={t("Type the password again")} name="again" autoComplete="new-password" required />
              </label>
              <Code label={t("Code shown by your authenticator device")} />
              <p className="muted">{t("At least 12 characters, and not the old one.")}</p>
            </>
          ) : (
            <label>
              {t("Your present password")}
              <PasswordInput aria-label={t("Your present password")} name="password" autoComplete="current-password" required />
            </label>
          )}
          <button className="btn primary wide">{t("Continue with your DSC")}</button>
        </>
      )}
      {onBack ? <button type="button" className="link" onClick={onBack}>{t("Cancel")}</button> : <a href="#/">{t("Back to sign-in")}</a>}
    </form>
  );
}

/** Runs a renewal: the state of its form and what its buttons do. */
function useRenewal() {
  const [state, setState] = useState<RenewState>({ stage: "form" });
  const [factor, setFactor] = useState<Factor | "both" | "">("");
  const [busy, setBusy] = useState(false);
  const attempt = useRef<AbortController>(null);
  useEffect(() => () => attempt.current?.abort(), []);
  useLeavePage(() => {
    attempt.current?.abort();
    setBusy(false);
    setState({ stage: "form" });
  });

  const begin = ({ userId, password, again, otp }: { userId: string; password: string; again: string; otp: string }) => {
    if (factor !== "password" && factor !== "authenticator") return;
    if (password !== again) {
      setState({ stage: "form", error: t("The two passwords are not the same.") });
      return;
    }
    const controller = new AbortController();
    attempt.current = controller;
    setState({ stage: "form" });
    setBusy(true);
    beginRenewal({ userId, factor, password, otp }, controller.signal).then(
      ({ renewId, secret, otpauth, signature, warning }) => {
        if (controller.signal.aborted) return;
        setBusy(false);
        setState(renewId
          ? { stage: "authenticator", renewId, secret: secret!, otpauth: otpauth!, signature: signature!, ...(warning && { error: warning }) }
          : { stage: "done", ...(warning && { warning }) });
      },
      (e: Error) => {
        setBusy(false);
        setState({ stage: "form", error: e.message });
      },
    );
  };
  const confirm = (otp: string) => {
    if (state.stage !== "authenticator") return;
    const controller = new AbortController();
    attempt.current = controller;
    setBusy(true);
    confirmRenewal(state.renewId, otp, state.signature).then((outcome) => {
      if (controller.signal.aborted) return;
      setBusy(false);
      setState(outcome.ok ? { stage: "done" } : { ...state, error: outcome.message });
    });
  };

  const stop = () => {
    attempt.current?.abort();
    setState({ stage: "form" });
  };
  return { stop, view: { state, factor, busy, onFactor: setFactor, onBegin: begin, onConfirm: confirm, onRestart: () => setState({ stage: "form" }), onCancel: () => attempt.current?.abort() } };
}

export function RenewPage() {
  const { view } = useRenewal();
  return (
    <>
      <TopBar />
      <main className="sign-in-page">
        <RenewView {...view} />
        <p className="recorded"><Icon name="lock" size={15} />{t("A change, and a refused one, is recorded.")}</p>
      </main>
    </>
  );
}

/** The card of Settings: a signed-in officer changes the password or the authenticator, by the same proof. */
export function Renewal({ userId }: { userId: string }) {
  const { view, stop } = useRenewal();
  const choose = (f: Factor | "") => {
    stop();
    view.onFactor(f);
  };
  if (view.factor === "") {
    return (
      <Card title={t("Password and authenticator")}>
        <ul className="same-buttons">
          <li className="row">
            <span className="grow">{t("Password")}<span className="sub">{t("Needs your DSC token and the code of your authenticator.")}</span></span>
            <button type="button" className="btn" onClick={() => choose("password")}>{t("Change password")}</button>
          </li>
          <li className="row">
            <span className="grow">{t("Authenticator device")}<span className="sub">{t("Needs your DSC token and your password.")}</span></span>
            <button type="button" className="btn" onClick={() => choose("authenticator")}>{t("Change authenticator")}</button>
          </li>
        </ul>
        <Note>{t("After a change you sign in again, on every computer. The change is recorded and told to you in the bell.")}</Note>
      </Card>
    );
  }
  return <RenewView {...view} own={userId} onBack={() => choose("")} />;
}

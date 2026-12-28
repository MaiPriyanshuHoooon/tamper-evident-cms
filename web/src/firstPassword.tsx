// Each officer's first password and authenticator device, and the new ones after a reset (FR-AUTH-01, D-44, ADR-042; SDS §11 and §12; installation
// guide §11.3; user guide 1.0). The same screen serves the Auditor server's own pages (SDS §11.1).
//
// The password lives only in the form and in the one call that sends it. The key of the authenticator is kept
// in memory only while it is on the page, and is shown once, as a QR code drawn in the page and as text.
import { t, tx } from "./text";
import { useEffect, useReducer, useRef, useState, type FormEvent } from "react";
import { ApiError, request } from "./api";
import { PasswordInput } from "./password";
import { Icon } from "./icons";
import { QrCode } from "./qr";
import { failureText, lockToken, pairForSetup, stepFailure } from "./sign";
import { Choice, TopBar } from "./ui";
import { useLeavePage } from "./useLeavePage";

// The rules of server/internal/auth/password.go (D-44), told here before anything is sent.
const MIN_CHARS = 12;
const MAX_BYTES = 1024;

/** "" or why the password may not be set. */
export function passwordProblem(password: string): string {
  // By character, so that a letter of any script counts once.
  if ([...password].length < MIN_CHARS) return t("The password must have at least {n} characters.", { n: MIN_CHARS });
  if (new TextEncoder().encode(password).length > MAX_BYTES) return t("The password is too long. At most {n} bytes are taken.", { n: MAX_BYTES });
  return "";
}

const REFUSED = "Set-up was refused. Check your user ID, that your own DSC token is in the computer, and that you have not set a password before. After a reset: check what was reset and what you typed, and that the reset was confirmed less than 24 hours ago. Your user record must be proposed and confirmed by two people.";

/** What the officer sets: everything (the first time, or both were reset), or the one that was reset. */
export type SetUpWhat = "first" | "password" | "authenticator";

export interface Shown {
  setupId: string;
  secret: string;
  otpauth: string;
  /** Set when the token may still be unlocked. */
  warning?: string;
}

/** Proves the officer by the DSC and sends the account with `typed`. The token is locked again afterwards. */
async function withDSC<T>(userId: string, typed: { password: string; otp?: string }, signal: AbortSignal) {
  let answer: T;
  try {
    const { id, chain, signature } = await pairForSetup(signal);
    answer = await request<T>("POST", "/api/setup/account", { id, user_id: userId.trim(), ...typed, chain, signature });
  } catch (e) {
    // The server answers an unknown user, a wrong certificate and an account that is set up alike.
    const words = e instanceof ApiError && e.kind === "signed_out" ? t(REFUSED) : stepFailure(e);
    const warning = await lockToken();
    throw new Error(warning ? `${words} ${warning}` : words);
  }
  return { answer, warning: await lockToken() };
}

/** Names the account and proves the officer by the DSC. The answer holds a new authenticator key. */
export async function beginSetUp(who: { userId: string; password: string }, signal: AbortSignal): Promise<Shown> {
  const problem = passwordProblem(who.password);
  if (problem) throw new Error(problem);
  const { answer, warning } = await withDSC<{ setup_id: string; secret: string; otpauth: string }>(who.userId, { password: who.password }, signal);
  return { setupId: answer.setup_id, secret: answer.secret, otpauth: answer.otpauth, ...(warning && { warning }) };
}

/** After a reset of the password alone: the new password, proved by a code of the device the officer keeps. It is
 * stored at once. Returns the warning about the token, if any. */
export async function setNewPassword(who: { userId: string; password: string; otp: string }, signal: AbortSignal): Promise<string | undefined> {
  const problem = passwordProblem(who.password);
  if (problem) throw new Error(problem);
  return (await withDSC<void>(who.userId, { password: who.password, otp: who.otp }, signal)).warning || undefined;
}

export async function confirmSetUp(setupId: string, otp: string): Promise<{ ok: boolean; message: string }> {
  try {
    await request("POST", "/api/setup/account/confirm", { setup_id: setupId, otp });
    return { ok: true, message: t("Your password and authenticator device are saved.") };
  } catch (e) {
    if (e instanceof ApiError && e.kind === "signed_out") {
      return {
        ok: false,
        message:
          t("Set-up was refused. Check the code: type the newest code of the new entry on your device. If it is still refused, the key is too old or had too many wrong codes: start again."),
      };
    }
    const unknown = e instanceof ApiError && ["unreachable", "server"].includes(e.kind);
    return { ok: false, message: `${unknown ? `${t("It is not known whether this was saved. Try the next code, or try to sign in.")} ` : ""}${failureText(e)}` };
  }
}

export type SetUpState =
  | { stage: "form"; error?: string }
  | { stage: "authenticator"; userId: string; setupId: string; secret: string; otpauth: string; error?: string }
  | { stage: "done"; warning?: string };

export type SetUpEvent =
  | { type: "shown"; userId: string; setupId: string; secret: string; otpauth: string }
  | { type: "refused"; message: string }
  | { type: "confirmed"; warning?: string }
  | { type: "left" };

export function nextSetUp(state: SetUpState, event: SetUpEvent): SetUpState {
  switch (event.type) {
    case "shown":
      return { stage: "authenticator", userId: event.userId, setupId: event.setupId, secret: event.secret, otpauth: event.otpauth };
    case "refused":
      return state.stage === "done" ? state : { ...state, error: event.message };
    case "confirmed":
      return { stage: "done", ...(event.warning && { warning: event.warning }) };
    case "left":
      return { stage: "form" };
  }
}

interface ViewProps {
  state: SetUpState;
  busy?: boolean;
  userId?: string;
  what?: SetUpWhat;
  onWhat?: (what: SetUpWhat) => void;
  onBegin?: (who: { userId: string; password: string; again: string; otp: string }) => void;
  onConfirm?: (otp: string) => void;
  onRestart?: () => void;
  onCancel?: () => void;
}

const Problem = ({ words }: { words?: string }) =>
  words ? <p className="form-error" role="alert"><Icon name="ban" size={16} />{words}</p> : null;

export function FirstPasswordView({ state, busy, userId, what = "first", onWhat, onBegin, onConfirm, onRestart, onCancel }: ViewProps) {
  const begin = (ev: FormEvent<HTMLFormElement>) => {
    ev.preventDefault();
    const f = new FormData(ev.currentTarget);
    const password = String(f.get("password"));
    // The present password is typed once.
    const again = what === "authenticator" ? password : String(f.get("again"));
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
        <h1>{t("Set-up is finished")}</h1>
        <Problem words={state.warning} />
        <p>{t("Your password and authenticator device are saved.")}</p>
        <p>{t("The code you typed here cannot be used again. Wait for the next code on your device before you sign in.")}</p>
        <a className="btn primary wide" href="#/">{t("Go to sign-in")}</a>
      </section>
    );
  }
  if (state.stage === "authenticator") {
    return (
      <form className={state.error ? "card sign-in shake" : "card sign-in"} onSubmit={confirm}>
        <h1>{t("Add your authenticator device")}</h1>
        <p className="sub">{state.userId}</p>
        <Problem words={state.error} />
        <p>{t("On your authenticator device, add a new account and scan this code with it.")}</p>
        <QrCode text={state.otpauth} label={t("QR code of your authenticator key")} />
        <p>
          {t("If the device cannot scan, type this key by hand. Choose a code that changes with time (TOTP), 6 digits, every 30 seconds.")}
        </p>
        <p className="mono secret">{(state.secret.match(/.{1,4}/g) ?? []).join(" ")}</p>
        <p>
          {tx("If the authenticator is on this computer, {link}.", { link: <a href={state.otpauth}>{t("open it with this link")}</a> })}
        </p>
        <p className="muted">
          {t("This key is shown only once. It works for 10 minutes. After five wrong codes, or after that time, start again: you get a new key, and the old entry on your device is to be removed.")}
        </p>
        <label>
          {t("Code shown by your device")}
          <input name="otp" className="otp mono" inputMode="numeric" autoComplete="one-time-code" pattern="[0-9]{6}" maxLength={6} title={t("Six digits")} required autoFocus />
        </label>
        <button className="btn primary wide" disabled={busy}>{busy ? t("Checking…") : t("Confirm")}</button>
        <button type="button" className="link" onClick={onRestart}>{t("Start again")}</button>
      </form>
    );
  }
  if (busy) {
    return (
      <section className="card sign-in">
        <h1>{t("Set your password")}</h1>
        <p className="sub">{userId}</p>
        <p>{t("Type your PIN in the signing program's own window. This page never asks for the PIN.")}</p>
        <p className="btn wide waiting" role="status"><Icon name="usb" size={16} />{t("Waiting for your DSC…")}</p>
        <button type="button" className="link" onClick={onCancel}>{t("Cancel and start again")}</button>
      </section>
    );
  }
  return (
    <form className={state.error ? "card sign-in shake" : "card sign-in"} onSubmit={begin}>
      <h1>{t("Set your password")}</h1>
      <p className="sub">{t("For an officer who has not signed in before, or whose sign-in was reset")}</p>
      <Problem words={state.error} />
      <p>
        {t("Do this alone. Put your DSC token in the computer and start CMS Signing Program. You type the PIN in its window. After that you add your authenticator device.")}
      </p>
      <label>
        {t("User ID")}
        <input name="user_id" autoComplete="username" autoCapitalize="none" spellCheck={false} defaultValue={userId} required autoFocus />
      </label>
      <Choice legend={t("What do you set?")} name="what" value={what} onChange={(v) => onWhat?.(v)}
        options={[["first", "My first set-up, or both were reset"], ["password", "Only my password was reset"], ["authenticator", "Only my authenticator device was reset"]]} />
      {what === "authenticator" ? (
        <label>
          {t("Your present password")}
          <PasswordInput aria-label={t("Your present password")} name="password" autoComplete="current-password" required />
        </label>
      ) : (
        <>
          <label>
            {t("New password")}
            <PasswordInput aria-label={t("New password")} name="password" autoComplete="new-password" required />
          </label>
          <label>
            {t("Type the password again")}
            <PasswordInput aria-label={t("Type the password again")} name="again" autoComplete="new-password" required />
          </label>
        </>
      )}
      {what === "password" && (
        <label>
          {t("Code shown by your authenticator device")}
          <input name="otp" className="otp mono" inputMode="numeric" autoComplete="one-time-code" pattern="[0-9]{6}" maxLength={6} title={t("Six digits")} required />
        </label>
      )}
      <p className="muted">
        {t("At least {n} characters. A sentence that you can remember is a good password. A password cannot be replaced without your own DSC token. If you forget it, or lose the device, use Forgot password or lost phone? on the sign-in page.", { n: MIN_CHARS })}
      </p>
      <button className="btn primary wide">{t("Continue with your DSC")}</button>
      <a href="#/">{t("Back to sign-in")}</a>
    </form>
  );
}

export function FirstPasswordPage() {
  const [state, dispatch] = useReducer(nextSetUp, { stage: "form" });
  const [busy, setBusy] = useState(false);
  const [userId, setUserId] = useState("");
  const [what, setWhat] = useState<SetUpWhat>("first");
  const attempt = useRef<AbortController>(null);
  useEffect(() => () => attempt.current?.abort(), []);
  useLeavePage(() => {
    attempt.current?.abort();
    setBusy(false);
    dispatch({ type: "left" });
  });

  const begin = ({ userId: id, password, again, otp }: { userId: string; password: string; again: string; otp: string }) => {
    // Told before anything is sent.
    const problem = passwordProblem(password) || (password === again ? "" : t("The two passwords are not the same."));
    setUserId(id.trim());
    if (problem) {
      dispatch({ type: "refused", message: problem });
      return;
    }
    const controller = new AbortController();
    attempt.current = controller;
    dispatch({ type: "left" });
    setBusy(true);
    if (what === "password") {
      setNewPassword({ userId: id, password, otp }, controller.signal).then(
        (warning) => {
          if (controller.signal.aborted) return;
          setBusy(false);
          dispatch({ type: "confirmed", warning });
        },
        (e: Error) => {
          setBusy(false);
          dispatch({ type: "refused", message: e.message });
        },
      );
      return;
    }
    beginSetUp({ userId: id, password }, controller.signal).then(
      (shown) => {
        if (controller.signal.aborted) return;
        setBusy(false);
        dispatch({ type: "shown", userId: id.trim(), ...shown });
        if (shown.warning) dispatch({ type: "refused", message: shown.warning });
      },
      (e: Error) => {
        setBusy(false);
        dispatch({ type: "refused", message: e.message });
      },
    );
  };
  const confirm = (otp: string) => {
    if (state.stage !== "authenticator") return;
    const controller = new AbortController();
    attempt.current = controller;
    setBusy(true);
    confirmSetUp(state.setupId, otp).then((outcome) => {
      if (controller.signal.aborted) return;
      setBusy(false);
      dispatch(outcome.ok ? { type: "confirmed" } : { type: "refused", message: outcome.message });
    });
  };

  return (
    <>
      <TopBar />
      <main className="sign-in-page">
        <FirstPasswordView
          state={state}
          busy={busy}
          userId={userId}
          what={what}
          onWhat={setWhat}
          onBegin={begin}
          onConfirm={confirm}
          onRestart={() => dispatch({ type: "left" })}
          onCancel={() => attempt.current?.abort()}
        />
        <p className="recorded"><Icon name="lock" size={15} />{t("A set-up, and a refused one, is recorded.")}</p>
      </main>
    </>
  );
}

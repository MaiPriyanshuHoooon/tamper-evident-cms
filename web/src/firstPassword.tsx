// Each officer's first password and authenticator device (FR-AUTH-01, D-44; SDS §11 and §12; installation
// guide §11.3; user guide 1.0). The same screen serves the Auditor server's own pages (SDS §11.1).
//
// The password lives only in the form and in the one call that sends it. The key of the authenticator is kept
// in memory only while it is on the page, and is shown once.
import { useEffect, useReducer, useRef, useState, type FormEvent } from "react";
import { ApiError, request } from "./api";
import { Icon } from "./icons";
import { failureText, lockToken, pairForSetup, stepFailure } from "./sign";
import { TopBar } from "./ui";
import { useLeavePage } from "./useLeavePage";

// The rules of server/internal/auth/password.go (D-44), told here before anything is sent.
const MIN_CHARS = 12;
const MAX_BYTES = 1024;

/** "" or why the password may not be set. */
export function passwordProblem(password: string): string {
  // By character, so that a letter of any script counts once.
  if ([...password].length < MIN_CHARS) return `The password must have at least ${MIN_CHARS} characters.`;
  if (new TextEncoder().encode(password).length > MAX_BYTES) return `The password is too long. At most ${MAX_BYTES} bytes are taken.`;
  return "";
}

const REFUSED =
  "Set-up was refused. Check your user ID, that your own DSC token is in the computer, and that you have not set a password before. Your user record must be proposed and confirmed by two people.";

export interface Shown {
  setupId: string;
  secret: string;
  otpauth: string;
  /** Set when the token may still be unlocked. */
  warning?: string;
}

/** Names the account and proves the officer by the DSC. The answer holds a new authenticator key. */
export async function beginSetUp(who: { userId: string; password: string }, signal: AbortSignal): Promise<Shown> {
  const problem = passwordProblem(who.password);
  if (problem) throw new Error(problem);
  let shown: { setup_id: string; secret: string; otpauth: string };
  try {
    const { id, chain, signature } = await pairForSetup(signal);
    shown = await request("POST", "/api/setup/account", { id, user_id: who.userId.trim(), password: who.password, chain, signature });
  } catch (e) {
    // The server answers an unknown user, a wrong certificate and an account that is set up alike.
    const words = e instanceof ApiError && e.kind === "signed_out" ? REFUSED : stepFailure(e);
    const warning = await lockToken();
    throw new Error(warning ? `${words} ${warning}` : words);
  }
  const warning = await lockToken();
  return { setupId: shown.setup_id, secret: shown.secret, otpauth: shown.otpauth, ...(warning && { warning }) };
}

export async function confirmSetUp(setupId: string, otp: string): Promise<{ ok: boolean; message: string }> {
  try {
    await request("POST", "/api/setup/account/confirm", { setup_id: setupId, otp });
    return { ok: true, message: "Your password and authenticator device are saved." };
  } catch (e) {
    if (e instanceof ApiError && e.kind === "signed_out") {
      return {
        ok: false,
        message:
          "Set-up was refused. Check the code: type the newest code of the new entry on your device. If it is still refused, the key is too old or had too many wrong codes: start again.",
      };
    }
    const unknown = e instanceof ApiError && ["unreachable", "server"].includes(e.kind);
    return { ok: false, message: `${unknown ? "It is not known whether this was saved. Try the next code, or try to sign in. " : ""}${failureText(e)}` };
  }
}

export type SetUpState =
  | { stage: "form"; error?: string }
  | { stage: "authenticator"; userId: string; setupId: string; secret: string; otpauth: string; error?: string }
  | { stage: "done" };

export type SetUpEvent =
  | { type: "shown"; userId: string; setupId: string; secret: string; otpauth: string }
  | { type: "refused"; message: string }
  | { type: "confirmed" }
  | { type: "left" };

export function nextSetUp(state: SetUpState, event: SetUpEvent): SetUpState {
  switch (event.type) {
    case "shown":
      return { stage: "authenticator", userId: event.userId, setupId: event.setupId, secret: event.secret, otpauth: event.otpauth };
    case "refused":
      return state.stage === "done" ? state : { ...state, error: event.message };
    case "confirmed":
      return { stage: "done" };
    case "left":
      return { stage: "form" };
  }
}

interface ViewProps {
  state: SetUpState;
  busy?: boolean;
  userId?: string;
  onBegin?: (who: { userId: string; password: string; again: string }) => void;
  onConfirm?: (otp: string) => void;
  onRestart?: () => void;
  onCancel?: () => void;
}

const Problem = ({ words }: { words?: string }) =>
  words ? <p className="form-error" role="alert"><Icon name="ban" size={16} />{words}</p> : null;

export function FirstPasswordView({ state, busy, userId, onBegin, onConfirm, onRestart, onCancel }: ViewProps) {
  const begin = (ev: FormEvent<HTMLFormElement>) => {
    ev.preventDefault();
    const f = new FormData(ev.currentTarget);
    onBegin?.({ userId: String(f.get("user_id")), password: String(f.get("password")), again: String(f.get("again")) });
  };
  const confirm = (ev: FormEvent<HTMLFormElement>) => {
    ev.preventDefault();
    onConfirm?.(String(new FormData(ev.currentTarget).get("otp")));
    ev.currentTarget.reset();
  };

  if (state.stage === "done") {
    return (
      <section className="card sign-in">
        <h1>Set-up is finished</h1>
        <p>Your password and authenticator device are saved.</p>
        <p>The code you typed here cannot be used again. Wait for the next code on your device before you sign in.</p>
        <a className="btn primary wide" href="#/">Go to sign-in</a>
      </section>
    );
  }
  if (state.stage === "authenticator") {
    return (
      <form className={state.error ? "card sign-in shake" : "card sign-in"} onSubmit={confirm}>
        <h1>Add your authenticator device</h1>
        <p className="sub">{state.userId}</p>
        <Problem words={state.error} />
        <p>
          On your authenticator device, add a new account and type this key by hand. Choose a code that changes with time
          (TOTP), 6 digits, every 30 seconds.
        </p>
        <p className="mono secret">{(state.secret.match(/.{1,4}/g) ?? []).join(" ")}</p>
        <p>
          If the authenticator is on this computer, <a href={state.otpauth}>open it with this link</a>.
        </p>
        <p className="muted">
          This key is shown only once. It works for 10 minutes. After five wrong codes, or after that time, start again: you
          get a new key, and the old entry on your device is to be removed.
        </p>
        <label>
          Code shown by your device
          <input name="otp" className="otp mono" inputMode="numeric" autoComplete="one-time-code" pattern="[0-9]{6}" maxLength={6} title="Six digits" required autoFocus />
        </label>
        <button className="btn primary wide" disabled={busy}>{busy ? "Checking…" : "Confirm"}</button>
        <button type="button" className="link" onClick={onRestart}>Start again</button>
      </form>
    );
  }
  if (busy) {
    return (
      <section className="card sign-in">
        <h1>Set your password</h1>
        <p className="sub">{userId}</p>
        <p>Type your PIN in the signing program&apos;s own window. This page never asks for the PIN.</p>
        <p className="btn wide waiting" role="status"><Icon name="usb" size={16} />Waiting for your DSC…</p>
        <button type="button" className="link" onClick={onCancel}>Cancel and start again</button>
      </section>
    );
  }
  return (
    <form className={state.error ? "card sign-in shake" : "card sign-in"} onSubmit={begin}>
      <h1>Set your password</h1>
      <p className="sub">For an officer who has not signed in before</p>
      <Problem words={state.error} />
      <p>
        Do this alone. Put your DSC token in the computer and start CMS Signing Program. You type the PIN in its window.
        After that you add your authenticator device.
      </p>
      <label>
        User ID
        <input name="user_id" autoComplete="username" autoCapitalize="none" spellCheck={false} defaultValue={userId} required autoFocus />
      </label>
      <label>
        New password
        <input name="password" type="password" autoComplete="new-password" required />
      </label>
      <label>
        Type the password again
        <input name="again" type="password" autoComplete="new-password" required />
      </label>
      <p className="muted">
        At least {MIN_CHARS} characters. A sentence that you can remember is a good password. You cannot change a password
        after you set it, and a forgotten one cannot be replaced yet.
      </p>
      <button className="btn primary wide">Continue with your DSC</button>
      <a href="#/">Back to sign-in</a>
    </form>
  );
}

export function FirstPasswordPage() {
  const [state, dispatch] = useReducer(nextSetUp, { stage: "form" });
  const [busy, setBusy] = useState(false);
  const [userId, setUserId] = useState("");
  const attempt = useRef<AbortController>(null);
  useEffect(() => () => attempt.current?.abort(), []);
  useLeavePage(() => {
    attempt.current?.abort();
    setBusy(false);
    dispatch({ type: "left" });
  });

  const begin = ({ userId: id, password, again }: { userId: string; password: string; again: string }) => {
    // Told before anything is sent: a password that is set cannot be replaced.
    const problem = passwordProblem(password) || (password === again ? "" : "The two passwords are not the same.");
    setUserId(id.trim());
    if (problem) {
      dispatch({ type: "refused", message: problem });
      return;
    }
    const controller = new AbortController();
    attempt.current = controller;
    dispatch({ type: "left" });
    setBusy(true);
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
          onBegin={begin}
          onConfirm={confirm}
          onRestart={() => dispatch({ type: "left" })}
          onCancel={() => attempt.current?.abort()}
        />
        <p className="recorded"><Icon name="lock" size={15} />A set-up, and a refused one, is recorded.</p>
      </main>
    </>
  );
}

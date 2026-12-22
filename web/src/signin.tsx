// Sign in (ui-spec §4.1: login, login-dsc). The DSC token PIN is typed in the
// signing program on the officer's computer. This page never asks for it.
import { useEffect, useState, type FormEvent } from "react";
import { asApiError, getSignInState, startSignIn } from "./api";
import { Icon } from "./icons";
import { TopBar } from "./ui";

export interface Credentials {
  userId: string;
  password: string;
  otp: string;
}

export function SignInForm({ busy, error, refused, onSubmit }: { busy: boolean; error: string; refused?: boolean; onSubmit: (c: Credentials) => void }) {
  const submit = (ev: FormEvent<HTMLFormElement>) => {
    ev.preventDefault();
    const f = new FormData(ev.currentTarget);
    onSubmit({ userId: String(f.get("user_id")).trim(), password: String(f.get("password")), otp: String(f.get("otp")) });
  };
  return (
    <form className={refused && !busy ? "card sign-in shake" : "card sign-in"} onSubmit={submit}>
      <h1>Sign in</h1>
      <p className="sub">Authorised users only</p>
      {error && <p className="form-error" role="alert"><Icon name="ban" size={16} />{error}</p>}
      <label>
        User ID
        <input name="user_id" autoComplete="username" required autoFocus />
      </label>
      <label>
        Password
        <input name="password" type="password" autoComplete="current-password" required />
      </label>
      <label>
        One-time code (from your authenticator)
        <input name="otp" className="otp mono" inputMode="numeric" autoComplete="one-time-code" pattern="[0-9]{6}" maxLength={6} title="Six digits" required />
      </label>
      <div className="dsc-box">
        <Icon name="usb" />
        <p>
          <strong>Digital Signature Certificate (DSC)</strong>
          Your token is checked after the password and code. DSC token: PIN entered in the signing program, once per sitting;
          locks after 30 minutes idle.
        </p>
      </div>
      <button className="btn primary wide" disabled={busy}>{busy ? "Checking…" : "Sign in"}</button>
    </form>
  );
}

export function SignInWaiting({ userId, error, onCancel }: { userId: string; error: string; onCancel: () => void }) {
  const step = (label: string, detail: string, done: boolean) => (
    <li className={done ? "done" : "now"}>
      <span className={done ? "draw" : undefined}><Icon name={done ? "check" : "progress"} size={22} /></span>
      <div>
        {label}
        <small>{detail}</small>
      </div>
    </li>
  );
  return (
    <section className="card sign-in">
      <h1>Sign in</h1>
      <p className="sub">{userId}</p>
      {error && <p className="form-error" role="alert"><Icon name="ban" size={16} />{error}</p>}
      <ol className="steps-list">
        {step("Password", "Checked", true)}
        {step("One-time code from your authenticator", "Checked", true)}
        {step("DSC token: type your PIN in the signing program", "The signing program opens its own window. This page never asks for the PIN.", false)}
      </ol>
      <p className="btn wide waiting" role="status"><Icon name="usb" size={16} />Waiting for your DSC…</p>
      <button type="button" className="link" onClick={onCancel}>Cancel and start again</button>
    </section>
  );
}

const POLL_MS = 2000;

export function SignIn({ onSignedIn }: { onSignedIn: () => void }) {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [refused, setRefused] = useState(false);
  const [waiting, setWaiting] = useState<{ id: string; userId: string } | null>(null);

  useEffect(() => {
    if (!waiting) return;
    let timer: number | undefined;
    let current = true;
    const ask = () =>
      getSignInState(waiting.id).then(
        ({ state }) => {
          if (!current) return;
          if (state === "done") onSignedIn();
          else if (state === "refused") {
            setWaiting(null);
            setRefused(true);
            setError("Sign-in was refused. The attempt is recorded.");
          } else timer = window.setTimeout(ask, POLL_MS);
        },
        (e) => {
          if (!current) return;
          setError(asApiError(e).message);
          setWaiting(null);
        },
      );
    timer = window.setTimeout(ask, POLL_MS);
    return () => {
      current = false;
      window.clearTimeout(timer);
    };
  }, [waiting, onSignedIn]);

  const submit = (c: Credentials) => {
    setBusy(true);
    setError("");
    setRefused(false);
    startSignIn(c.userId, c.password, c.otp).then(
      (r) => {
        setBusy(false);
        setWaiting({ id: r.sign_in_id, userId: c.userId });
      },
      (e) => {
        const err = asApiError(e);
        setBusy(false);
        const isRefusal = err.kind === "signed_out" || err.kind === "refused";
        setRefused(isRefusal);
        setError(isRefusal ? "Sign-in was refused. Check your details and try again." : err.message);
      },
    );
  };

  return (
    <>
      <TopBar />
      <main className="sign-in-page">
        {waiting ? <SignInWaiting userId={waiting.userId} error={error} onCancel={() => setWaiting(null)} /> : <SignInForm busy={busy} error={error} refused={refused} onSubmit={submit} />}
        <p className="recorded"><Icon name="lock" size={15} />Every sign-in, including failed attempts, is recorded.</p>
      </main>
    </>
  );
}

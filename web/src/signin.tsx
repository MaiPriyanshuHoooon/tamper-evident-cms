// Sign in (ui-spec §4.1: login, login-dsc). The DSC token PIN is typed in the
// signing program on the officer's computer. This page never asks for it.
import { t } from "./text";
import { useEffect, useRef, useState, type FormEvent } from "react";
import { ApiError } from "./api";
import { PrintBackdrop } from "./backdrop";
import { Icon } from "./icons";
import { PasswordInput } from "./password";
import { installationOpen as askInstallationOpen } from "./installation";
import { failureText, signInWithToken } from "./sign";
import { SignerError } from "./signer";
import { TopBar } from "./ui";

export interface Credentials {
  userId: string;
  password: string;
  otp: string;
}

export function SignInForm({ error, refused, userId, installationOpen, onSubmit }: {
  error: string;
  refused?: boolean;
  userId?: string;
  /** True on a system whose first users are not made yet. */
  installationOpen?: boolean;
  onSubmit: (c: Credentials) => void;
}) {
  const submit = (ev: FormEvent<HTMLFormElement>) => {
    ev.preventDefault();
    const f = new FormData(ev.currentTarget);
    onSubmit({ userId: String(f.get("user_id")).trim(), password: String(f.get("password")), otp: String(f.get("otp")) });
  };
  return (
    <form className={refused ? "card sign-in shake" : "card sign-in"} onSubmit={submit}>
      <h1>{t("Sign in")}</h1>
      <p className="sub">{t("Authorised users only")}</p>
      {error && <p className="form-error" role="alert"><Icon name="ban" size={16} />{error}</p>}
      <label>
        {t("User ID")}
        <input name="user_id" autoComplete="username" defaultValue={userId} required autoFocus />
      </label>
      <label>
        {t("Password")}
        <PasswordInput aria-label={t("Password")} name="password" autoComplete="current-password" required />
      </label>
      <label>
        {t("One-time code (from your authenticator)")}
        <input name="otp" className="otp mono" inputMode="numeric" autoComplete="one-time-code" pattern="[0-9]{6}" maxLength={6} title={t("Six digits")} required />
      </label>
      <div className="dsc-box">
        <Icon name="usb" />
        <p>
          <strong>{t("Digital Signature Certificate (DSC)")}</strong>
          {t("Plug in your token and start CMS Signing Program. DSC token: PIN entered in the signing program, once per sitting; locks after 30 minutes idle.")}
        </p>
      </div>
      <button className="btn primary wide">{t("Sign in")}</button>
      <a href="#/forgot">{t("Forgot password or lost phone?")}</a>
      <a href="#/first-password">{t("First sign-in? Set your password and authenticator")}</a>
      {installationOpen && <a href="#/installation">{t("The system has no users yet: start the installation")}</a>}
    </form>
  );
}

export function SignInWaiting({ userId, checking, onCancel }: { userId: string; checking: boolean; onCancel: () => void }) {
  const step = (label: string, detail: string, state: "done" | "now" | "next") => (
    <li className={state}>
      {/* No tick: the server has not answered yet (ui-spec §6). */}
      <Icon name={state === "done" ? "usb" : state === "now" ? "progress" : "clock"} size={22} />
      <div>
        {label}
        <small>{detail}</small>
      </div>
    </li>
  );
  return (
    <section className="card sign-in">
      <h1>{t("Sign in")}</h1>
      <p className="sub">{userId}</p>
      <ol className="steps-list">
        {checking
          ? step(t("DSC token"), t("Unlocked in the signing program"), "done")
          : step(t("DSC token: type your PIN in the signing program"), t("The signing program opens its own window. This page never asks for the PIN."), "now")}
        {step(t("Password, one-time code and certificate"), checking ? t("Being checked by the server") : t("Checked next"), checking ? "now" : "next")}
      </ol>
      <p className="btn wide waiting" role="status"><Icon name="usb" size={16} />{checking ? t("Checking…") : t("Waiting for your DSC…")}</p>
      <button type="button" className="link" onClick={onCancel}>{t("Cancel and start again")}</button>
    </section>
  );
}

/** The words for a failed sign-in. The server refuses every wrong detail alike. */
export function signInFailure(e: unknown): { message: string; refused: boolean } {
  const refused = e instanceof ApiError && (e.kind === "signed_out" || e.kind === "refused");
  return { refused, message: refused ? t("Sign-in was refused. Check your details and try again.") : failureText(e) };
}

export function SignIn({ notice, onSignedIn, accountsOnly }: { notice?: string; onSignedIn: () => void; accountsOnly?: boolean }) {
  const [stage, setStage] = useState<"form" | "pin" | "checking">("form");
  const [userId, setUserId] = useState("");
  const [failure, setFailure] = useState({ message: notice ?? "", refused: false });
  const attempt = useRef<AbortController>(null);
  useEffect(() => () => attempt.current?.abort(), []);
  const [open, setOpen] = useState(false);
  useEffect(() => {
    if (!accountsOnly) askInstallationOpen().then(setOpen);
  }, [accountsOnly]);

  // The password and code live only in this call: the form that held them is
  // taken off the page at once, and nothing keeps them afterwards.
  const submit = (c: Credentials) => {
    const controller = new AbortController();
    attempt.current = controller;
    setUserId(c.userId);
    setFailure({ message: "", refused: false });
    setStage("pin");
    signInWithToken(c, controller.signal, () => setStage("checking")).then(onSignedIn, (e) => {
      if (e instanceof SignerError && e.kind === "stopped") return;
      setStage("form");
      setFailure(signInFailure(e));
    });
  };
  const cancel = () => {
    attempt.current?.abort();
    setStage("form");
  };

  return (
    <>
      <TopBar />
      <PrintBackdrop />
      <main className="sign-in-page">
        {stage === "form" ? (
          <SignInForm error={failure.message} refused={failure.refused} userId={userId} installationOpen={open} onSubmit={submit} />
        ) : (
          <SignInWaiting userId={userId} checking={stage === "checking"} onCancel={cancel} />
        )}
        <p className="recorded"><Icon name="lock" size={15} />{t("Every sign-in, including failed attempts, is recorded.")}</p>
      </main>
    </>
  );
}

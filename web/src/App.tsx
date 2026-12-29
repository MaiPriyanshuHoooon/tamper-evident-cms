import { t, tx } from "./text";
import { useCallback, useEffect, useLayoutEffect, useRef, useState } from "react";
import { asApiError, getMe, ME_CHANGED, onSessionEnded, requestsStopped, setCsrfToken, signOut, type ApiError, type Me } from "./api";
import { isSigning } from "./busy";
import { lastDay } from "./format";
import { newCaseTyped } from "./intake";
import { hasUnsaved, markSaved, mayLeave } from "./leave";
import { MaintenanceStrip } from "./maintenance";
import { arrive } from "./motion";
import { notePageChange, parseHash, ROLE_NAMES, type PageId } from "./nav";
import { TOP_BOX } from "./palette";
import { resolve, type Screen } from "./pages";
import { SCREENS } from "./screens";
import { setWords } from "./search";
import { FirstPasswordPage } from "./firstPassword";
import { RenewPage } from "./renew";
import { InstallationPage } from "./installation";
import { lockToken } from "./sign";
import { SignIn } from "./signin";
import { SignerError, tokenEnded, type TokenEnd } from "./signer";
import { loadAnew, onSignedOutElsewhere, readAgain, tellSignedOut } from "./tabs";
import { Banner, Layout, Note, TopBar } from "./ui";

/** Returns a warning if the token may still be unlocked. The server session is ended in every case. */
export async function signOutEverywhere(): Promise<string> {
  const warning = await lockToken();
  try {
    await signOut();
  } catch (e) {
    // The session had already ended, so the officer is signed out.
    if (asApiError(e).kind !== "signed_out") throw e;
  }
  // Only now: a tab that loads anew must find no session.
  tellSignedOut();
  return warning;
}

/** What is said when the page is left without a question: the server or the token ended the sign-in. */
const lostWords = (newCase: boolean, typed: boolean) =>
  newCase ? t("What you typed in New case is lost.") : typed ? t("What you typed on this page and had not saved is lost.") : "";

/** The words for the sign-in screen when the server says that the session has ended. */
export async function endedSession(newCase: boolean, typed = false): Promise<string> {
  const lost = lostWords(newCase, typed);
  return [t("Your sign-in has ended. Sign in again."), lost, await lockToken()].filter(Boolean).join(" ");
}

export const tokenWords: Record<TokenEnd, string> = {
  removed: "Your DSC token was removed, so you are signed out. Sign in again.",
  unreadable: "Your DSC token could not be read, so you are signed out. Check that only one token is inserted, then sign in again.",
};

/**
 * While somebody is signed in: asks the signing program every few seconds whether the token was taken out, or
 * could not be read for some time, which ends the sign-in (FR-AUTH-05). Returns what stops the asking.
 */
export function watchToken(ended: (why: TokenEnd) => void | Promise<void>): () => void {
  let busy = false;
  const timer = setInterval(async () => {
    if (busy) return;
    busy = true;
    try {
      const why = await tokenEnded();
      if (why) await ended(why);
    } catch (e) {
      // A program that does not answer cannot tell; the sign-in then ends by the server's own limits.
      if (!(e instanceof SignerError && e.kind === "unreachable")) console.warn("the token could not be checked", e);
    } finally {
      busy = false;
    }
  }, 5000);
  return () => clearInterval(timer);
}

export type Session = { state: "loading" } | { state: "signed_out"; notice?: string } | { state: "error"; error: ApiError } | { state: "ok"; me: Me };

export function AppView({ session, hash, onSignedIn, onSignOut, signOutError, screens = SCREENS, accountsOnly }: {
  screens?: Partial<Record<PageId, Screen>>;
  /** The Auditor server's pages: it has accounts, but no installation (SDS §11.1). */
  accountsOnly?: boolean;
  session: Session;
  hash: string;
  onSignedIn: () => void;
  onSignOut: () => void;
  signOutError?: string;
}) {
  if (session.state === "signed_out") {
    // The screens of an officer who is not signed in.
    if (hash === "#/first-password") return <FirstPasswordPage />;
    if (hash === "#/forgot") return <RenewPage />;
    if (hash === "#/installation" && !accountsOnly) return <InstallationPage />;
    return <SignIn notice={session.notice} onSignedIn={onSignedIn} accountsOnly={accountsOnly} />;
  }
  if (session.state !== "ok") {
    return (
      <>
        <TopBar />
        <main className="sign-in-page">
          {session.state === "loading" ? (
            <p className="empty" role="status">{t("Loading…")}</p>
          ) : (
            <Banner icon="warning" title={t("The system could not be opened")} right={<button type="button" className="btn" onClick={onSignedIn}>{t("Try again")}</button>}>
              {session.error.message}
            </Banner>
          )}
        </main>
      </>
    );
  }
  const { active, body } = resolve(session.me, hash, screens);
  return (
    <Layout me={session.me} active={active} onSignOut={onSignOut} accountsOnly={accountsOnly}>
      {signOutError && <Banner icon="warning" title={t("You are still signed in")}>{signOutError}</Banner>}
      {session.me.acting && (
        <Note icon="userCheck">
          {tx("Acting for {name} as {role}, until the end of {day}. What you do for him or her is recorded and signed with your own DSC.",
            { name: <strong>{session.me.acting.name}</strong>, role: t(ROLE_NAMES[session.me.acting.role]), day: lastDay(session.me.acting.until) })}
        </Note>
      )}
      <MaintenanceStrip role={session.me.role} />
      {session.me.list_warning && <Banner icon="warning" title={t("The list of cancelled certificates is old")}>{session.me.list_warning}</Banner>}
      {body}
    </Layout>
  );
}

/**
 * Reads GET /api/me again without touching what is on the screen: the alerts, the warning of an old list and the
 * acting appointment. One request at a time; asked meanwhile, it reads once more after it.
 */
export function meReader(apply: (me: Me) => void, ended: () => void) {
  let busy = false;
  let again = false;
  return async function read(): Promise<void> {
    // What the page shows does not change under a signing.
    if (isSigning()) return;
    if (busy) {
      again = true;
      return;
    }
    busy = true;
    try {
      apply(await getMe());
    } catch (e) {
      if (asApiError(e).kind === "signed_out") ended();
      // What is shown stays; the next change of page asks again.
      else console.warn("the officer's state could not be read again", e);
    } finally {
      busy = false;
    }
    if (!again) return;
    again = false;
    await read();
  };
}

type Page = {
  location: { hash: string };
  history: { pushState: (data: null, unused: string, url: string) => void };
  confirm: (question: string) => boolean;
};

/** Called when the address changed from `shown`: shows the new page, or puts the address back. */
export function changePage(shown: string, win: Page, show: (hash: string) => void) {
  const next = win.location.hash;
  if (next === shown) return;
  // The answer of a signing is shown on the page that started it, so that page stays.
  if (isSigning() || !mayLeave((q) => win.confirm(q))) return win.history.pushState(null, "", shown || "#");
  markSaved();
  notePageChange();
  if (parseHash(next).page !== "search") setWords("");
  show(next);
}

/** After the sign-out: the first page, with no way forward to the pages of the officer before. A new entry drops those. */
export function firstAddress(win: { location: { hash: string; pathname: string }; history: Page["history"] }) {
  win.location.hash = "";
  win.history.pushState(null, "", win.location.pathname);
}

/** A new page gets the focus, so that the keyboard and a screen reader start there. `from` is null on the first one. */
export function followPage(doc: { getElementById: (id: string) => { focus: () => void } | null }, from: string | null, to: string) {
  if (from !== null && from !== to) doc.getElementById("content")?.focus();
}

/** `screens` are the pages of the server that serves this build: the main server's unless the Auditor's. */
export function App({ screens, accountsOnly }: { screens?: Partial<Record<PageId, Screen>>; accountsOnly?: boolean }) {
  const [session, setSession] = useState<Session>({ state: "loading" });
  const [signOutError, setSignOutError] = useState("");
  const [hash, setHash] = useState(() => (typeof window === "undefined" ? "" : window.location.hash));

  const load = useCallback(() => {
    getMe().then(
      (me) => {
        setCsrfToken(me.csrf_token ?? "");
        setSession({ state: "ok", me });
      },
      (e) => {
        const error = asApiError(e);
        setSession(error.kind === "signed_out" ? { state: "signed_out" } : { state: "error", error });
      },
    );
  }, []);

  const shown = useRef(hash);
  shown.current = hash;
  const signedIn = useRef(false);
  signedIn.current = session.state === "ok";
  const latest = useRef(session);
  latest.current = session;
  const ending = useRef(false);
  const signedOut = useCallback((notice: string) => {
    markSaved();
    setWords(""); // the next officer at this computer does not see what was searched for
    setSignOutError("");
    setCsrfToken("");
    firstAddress(window);
    setHash("");
    setSession({ state: "signed_out", notice });
  }, []);
  const sessionOver = useCallback(() => {
    // Several requests may be refused together; the page leaves once.
    if (!signedIn.current || ending.current) return;
    ending.current = true;
    // Read now, while the screen that holds the typed text is still open.
    endedSession(newCaseTyped(), hasUnsaved()).then((notice) => {
      ending.current = false;
      signedOut(notice);
    });
  }, [signedOut]);
  useEffect(() => {
    onSessionEnded(sessionOver);
    return () => onSessionEnded(() => {});
  }, [sessionOver]);
  // A tab at the sign-in screen has nothing of an officer to clear.
  useEffect(() => onSignedOutElsewhere(() => void (latest.current.state !== "signed_out" && loadAnew(window))), []);

  useEffect(() => {
    load();
    const reread = meReader((me) => {
      // An answer that arrives after the sign-out does not bring the pages back.
      const shownNow = latest.current;
      if (shownNow.state !== "ok" || ending.current) return;
      readAgain(shownNow.me, me, window, (next) => setSession({ state: "ok", me: next }));
    }, sessionOver);
    // On a change of page, and when a screen or the refresh of a list asks for it (ME_CHANGED).
    const again = () => void (signedIn.current && reread());
    const changed = () => {
      // The screens without a sign-in have their own steps, and nothing of an officer to lose.
      if (!signedIn.current) return setHash(window.location.hash);
      changePage(shown.current, window, (next) => {
        setHash(next);
        again();
      });
    };
    window.addEventListener("hashchange", changed);
    window.addEventListener(ME_CHANGED, again);
    return () => {
      window.removeEventListener("hashchange", changed);
      window.removeEventListener(ME_CHANGED, again);
    };
  }, [load, sessionOver]);

  const signedInNow = session.state === "ok";
  const focused = useRef<string | null>(null);
  // Before the page is painted, so that no part of it is seen in its place first.
  useLayoutEffect(() => {
    if (signedInNow) arrive();
  }, [signedInNow, hash]);
  useEffect(() => {
    if (!signedInNow) {
      focused.current = null;
      return;
    }
    // The results come while the officer still types in the box at the top.
    if (document.activeElement?.id !== TOP_BOX || parseHash(hash).page !== "search") followPage(document, focused.current, hash);
    focused.current = hash;
  }, [signedInNow, hash]);
  useEffect(() => {
    if (!signedInNow) return;
    return watchToken(async (why) => {
      // Read now, while the screen that holds the typed text is still open.
      const lost = lostWords(newCaseTyped(), hasUnsaved());
      try {
        const warning = await signOutEverywhere();
        signedOut([t(tokenWords[why]), lost, warning].filter(Boolean).join(" "));
      } catch (e) {
        setSignOutError(asApiError(e).message); // tried again in a few seconds
      }
    });
  }, [signedInNow, signedOut]);

  useEffect(() => {
    // Asks the browser to question a reload or a close.
    const unload = (ev: BeforeUnloadEvent) => {
      // A page that is loaded anew for another officer asks nothing.
      if (!requestsStopped() && (isSigning() || hasUnsaved())) ev.preventDefault();
    };
    window.addEventListener("beforeunload", unload);
    return () => window.removeEventListener("beforeunload", unload);
  }, []);

  const leave = () => {
    const ask = (question: string) => window.confirm(question);
    if (isSigning() ? !ask(t("Something is being signed. If you sign out now, you may not learn whether it was saved. Sign out?")) : !mayLeave(ask)) return;
    signOutEverywhere().then(signedOut, (e) => setSignOutError(asApiError(e).message));
  };

  return <AppView session={session} hash={hash} onSignedIn={load} onSignOut={leave} signOutError={signOutError} screens={screens} accountsOnly={accountsOnly} />;
}

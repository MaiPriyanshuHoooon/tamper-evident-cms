import { useCallback, useEffect, useState } from "react";
import { asApiError, getMe, setCsrfToken, signOut, type ApiError, type Me } from "./api";
import { withTransition } from "./motion";
import { resolve } from "./pages";
import { SCREENS } from "./screens";
import { failureText } from "./sign";
import { endSitting } from "./signer";
import { SignIn } from "./signin";
import { Banner, Layout, TopBar } from "./ui";

/** Returns a warning if the token may still be unlocked. The server session is ended in every case. */
export async function signOutEverywhere(): Promise<string> {
  let warning = "";
  try {
    await endSitting();
  } catch (e) {
    warning = `${failureText(e)} Remove your DSC token.`;
  }
  await signOut();
  return warning;
}

export type Session = { state: "loading" } | { state: "signed_out"; notice?: string } | { state: "error"; error: ApiError } | { state: "ok"; me: Me };

export function AppView({ session, hash, onSignedIn, onSignOut, signOutError }: {
  session: Session;
  hash: string;
  onSignedIn: () => void;
  onSignOut: () => void;
  signOutError?: string;
}) {
  if (session.state === "signed_out") return <SignIn notice={session.notice} onSignedIn={onSignedIn} />;
  if (session.state !== "ok") {
    return (
      <>
        <TopBar />
        <main className="sign-in-page">
          {session.state === "loading" ? (
            <p className="empty" role="status">Loading…</p>
          ) : (
            <Banner icon="warning" title="The system could not be opened" right={<button type="button" className="btn" onClick={onSignedIn}>Try again</button>}>
              {session.error.message}
            </Banner>
          )}
        </main>
      </>
    );
  }
  const { active, body } = resolve(session.me, hash, SCREENS);
  return (
    <Layout me={session.me} active={active} onSignOut={onSignOut}>
      {signOutError && <Banner icon="warning" title="You are still signed in">{signOutError}</Banner>}
      {body}
    </Layout>
  );
}

export function App() {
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

  useEffect(() => {
    load();
    const changed = () => withTransition(() => setHash(window.location.hash));
    window.addEventListener("hashchange", changed);
    return () => window.removeEventListener("hashchange", changed);
  }, [load]);

  const leave = () => {
    signOutEverywhere().then(
      (notice) => {
        setSignOutError("");
        setCsrfToken("");
        window.location.hash = "";
        setSession({ state: "signed_out", notice });
      },
      (e) => setSignOutError(asApiError(e).message),
    );
  };

  return <AppView session={session} hash={hash} onSignedIn={load} onSignOut={leave} signOutError={signOutError} />;
}

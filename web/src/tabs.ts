// One browser may be used by two officers, one after the other (finding S1 of M5). The session cookie belongs to
// the browser, so a tab that is left open can find itself in another officer's session. Such a page is loaded anew:
// nothing typed in it is kept, asked about or sent.
import { setCsrfToken, stopRequests, type Me } from "./api";
import { markSaved } from "./leave";

export const CHANNEL = "cms-signed-out";
// One object for both directions: a channel does not hear what it posted itself, so the tab that signs out is not told.
let channel: BroadcastChannel | undefined;
const tabs = () => (channel ??= new BroadcastChannel(CHANNEL));

export const tellSignedOut = () => tabs().postMessage(null);

export function onSignedOutElsewhere(listener: () => void) {
  tabs().onmessage = listener;
  return () => void (tabs().onmessage = null);
}

type Win = { location: { pathname: string; reload: () => void }; history: { replaceState: (data: null, unused: string, url: string) => void } };

export function loadAnew(win: Win) {
  stopRequests();
  markSaved();
  // Without the old address, which may name a case of the other officer.
  win.history.replaceState(null, "", win.location.pathname);
  win.location.reload();
}

/** GET /api/me read again by a page that shows `shown`. */
export function readAgain(shown: Me, me: Me, win: Win, show: (me: Me) => void) {
  if (me.user_id !== shown.user_id || me.role !== shown.role) return loadAnew(win);
  setCsrfToken(me.csrf_token ?? "");
  show(me);
}

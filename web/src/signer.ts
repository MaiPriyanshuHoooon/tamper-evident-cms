import { useSyncExternalStore } from "react";
import { t } from "./text";
// The client of cms-signer, the signing program on the officer's computer
// (walkthrough M2 F2.5). The program never talks to the server: this page
// carries data between them. []byte values are standard base64.

const BASE = "http://127.0.0.1:47615";
const POLL_MS = 1000;
const GIVE_UP_MS = 10 * 60 * 1000; // as the program's own request expiry, which waits while a file is read

export const NO_ANSWER = "The signing program does not answer. Start CMS Signing Program on this computer, then try again. If it is running, ask your administrator to check the browser setting.";

export type SignerErrorKind = "unreachable" | "no_sitting" | "waiting" | "refused" | "cancelled" | "timeout" | "stopped" | "failed";

export class SignerError extends Error {
  constructor(
    readonly kind: SignerErrorKind,
    message: string,
  ) {
    super(message);
  }
}

// The bearer of this sitting. In memory only: never stored, never in an
// address, never written to a log. A reload forgets it.
let bearer = "";
export const hasSitting = () => bearer !== "";

// How many requests wait for the officer in the program's window. If that window was closed, the program cannot tell
// the page, so the officer stops the waiting here.
let waits = 0;
let stopper = new AbortController();
const watchers = new Set<() => void>();
const count = (by: number) => {
  waits += by;
  watchers.forEach((changed) => changed());
};
const watch = (changed: () => void) => {
  watchers.add(changed);
  return () => void watchers.delete(changed);
};
const isWaiting = () => waits > 0;
export const useProgramWaits = () => useSyncExternalStore(watch, isWaiting, isWaiting);
/** Ends every wait of this page, and tells the program so. Nothing was sent to the server yet. */
export function stopByOfficer() {
  const now = stopper;
  stopper = new AbortController();
  now.abort();
}

// The IDs of the requests this page still waits for. When it stops waiting, the program is told, so that no window
// stays behind that would unlock the token for nobody. A beacon still arrives while the page is being closed.
const open = new Set<string>();

function stop(id: string) {
  if (open.delete(id)) navigator.sendBeacon?.(`${BASE}/v1/cancel/${id}`);
}

/** Stops waiting for everything: the page is being closed or loaded again. */
export const stopWaiting = () => [...open].forEach(stop);
if (typeof window !== "undefined") window.addEventListener("pagehide", stopWaiting);

/** Stops waiting for the request at `path`. */
export const abandon = (path: string) => stop(path.slice(path.lastIndexOf("/") + 1));

async function call(method: "GET" | "POST", path: string, body?: unknown, signal?: AbortSignal, keepalive?: boolean): Promise<Response> {
  const headers: Record<string, string> = {};
  if (bearer) headers.Authorization = `Bearer ${bearer}`;
  const bytes = body instanceof Blob;
  if (body !== undefined) headers["Content-Type"] = bytes ? "application/octet-stream" : "application/json";
  let res: Response;
  try {
    res = await fetch(BASE + path, {
      method,
      headers,
      signal,
      keepalive,
      credentials: "omit",
      cache: "no-store",
      body: body === undefined ? undefined : bytes ? body : JSON.stringify(body),
    });
  } catch {
    if (signal?.aborted) throw new SignerError("stopped", t("Stopped."));
    throw new SignerError("unreachable", t(NO_ANSWER));
  }
  if (res.ok) return res;
  const text = (await res.text()).trim();
  if (res.status === 401) {
    bearer = "";
    throw new SignerError("no_sitting", t("The signing program has no sitting for this page. Try again to unlock your token."));
  }
  if (res.status === 409) throw new SignerError("waiting", t("A request is already waiting in the signing program. Answer it there first."));
  if (res.status === 422) throw new SignerError("refused", t("The signing program refused: {text}", { text }));
  throw new SignerError("failed", `${t("The signing program reported an error.")} ${text}`);
}

function pause(ms: number, signal: AbortSignal): Promise<void> {
  return new Promise((resolve, reject) => {
    const stop = () => {
      clearTimeout(timer);
      reject(new SignerError("stopped", t("Stopped.")));
    };
    const timer = setTimeout(() => {
      signal.removeEventListener("abort", stop);
      resolve();
    }, ms);
    if (signal.aborted) stop();
    else signal.addEventListener("abort", stop, { once: true });
  });
}

interface Answer {
  state: "waiting" | "cancelled" | "done";
}

/** How far the program is with reading a file, or the page with sending it, in bytes. */
export interface Progress {
  read: number;
  of: number;
  /** The file is being sent to the server, not read. */
  sending?: boolean;
  /** Sending waits for the connection and goes on by itself. */
  waiting?: boolean;
}
export type OnProgress = (p: Progress | null) => void;

/**
 * Asks about once a second until the officer has answered in the program's window. The wait starts again for as
 * long as the program says that it is reading: a large disk image takes hours (D-66).
 */
async function until<T extends { state: string }>(path: string, left: AbortSignal, onProgress?: OnProgress): Promise<T> {
  let end = Date.now() + GIVE_UP_MS;
  const officer = stopper.signal;
  const signal = AbortSignal.any([left, officer]);
  count(1);
  try {
    while (Date.now() < end) {
      await pause(POLL_MS, signal);
      const answer = (await (await call("GET", path, undefined, signal)).json()) as T & { reading?: boolean; read?: number; of?: number };
      if (answer.state !== "waiting") return answer;
      if (answer.reading) end = Date.now() + GIVE_UP_MS;
      onProgress?.(answer.reading ? { read: answer.read ?? 0, of: answer.of ?? 0 } : null);
    }
    throw new SignerError("timeout", t("The signing program was not answered in time. Nothing was done. Try again."));
  } catch (e) {
    abandon(path);
    if (officer.aborted && !left.aborted) throw new SignerError("stopped", t("Stopped. You can start again."));
    throw e;
  } finally {
    count(-1);
  }
}

async function answerTo<T extends Answer>(path: string, signal: AbortSignal, onProgress?: OnProgress): Promise<T> {
  const answer = await until<T>(path, signal, onProgress);
  open.delete(path.slice(path.lastIndexOf("/") + 1));
  if (answer.state === "cancelled") throw new SignerError("cancelled", t("You cancelled in the signing program. Nothing was done."));
  return answer;
}

async function ask(path: string, body: unknown, signal: AbortSignal): Promise<string> {
  // Not stopped by the signal: the ID is needed to tell the program that the page stopped waiting.
  const { id } = (await (await call("POST", path, body)).json()) as { id: string };
  const name = encodeURIComponent(id);
  open.add(name);
  if (signal.aborted) {
    stop(name);
    throw new SignerError("stopped", t("Stopped."));
  }
  return `${path}/${name}`;
}

export interface Signed {
  chain: string[];
  signature: string;
}

/** Opens a sitting: the officer types the PIN in the program, which signs the challenge. */
export async function pair(challenge: string, signal: AbortSignal): Promise<Signed> {
  bearer = "";
  let path: string;
  try {
    path = await ask("/v1/pair", { challenge }, signal);
  } catch (e) {
    // A program of before the challenge named its server says only this to the current form.
    if (e instanceof SignerError && e.message.endsWith("this is not a sign-in challenge"))
      throw new SignerError("refused", t("The signing program on this computer is too old for this server. Install its current version, then try again."));
    throw e;
  }
  const a = await answerTo<Answer & Signed & { session: string }>(path, signal);
  bearer = a.session;
  return { chain: a.chain, signature: a.signature };
}

/** One click in the program signs what is listed here. */
export async function sign(contents: string[], signal: AbortSignal): Promise<{ chain: string[]; signatures: string[] }> {
  const path = await ask("/v1/sign", { contents }, signal);
  const a = await answerTo<Answer & { chain: string[]; signatures: string[] }>(path, signal);
  return { chain: a.chain, signatures: a.signatures };
}

export interface PickedFile {
  name: string;
  size: number;
  sha256: string;
  /** Where the bytes can be fetched from, for the upload. */
  content: string;
}

/** The officer picks the file in the program's own window, which fingerprints it. */
export async function pickFile(signal: AbortSignal, onProgress?: OnProgress): Promise<PickedFile> {
  const path = await ask("/v1/files", undefined, signal);
  const a = await answerTo<Answer & { name: string; size?: number; sha256: string }>(path, signal, onProgress);
  return { name: a.name, size: a.size ?? 0, sha256: a.sha256, content: `${path}/content` };
}

export async function fileBytes(file: PickedFile, signal: AbortSignal): Promise<Blob> {
  const res = await call("GET", file.content, undefined, signal);
  try {
    // The program holds back the last byte of a file that has changed.
    return await res.blob();
  } catch {
    throw new SignerError("failed", t("The file could not be read in full. It may have changed. Pick it again."));
  }
}

// ---- The released report (step 10, FR-AUD-12): the program asks the Auditor server, this page carries the files.

export interface ReportState {
  state: "waiting" | "cancelled" | "ready" | "done" | "refused";
  /** Why it was refused. */
  reason?: string;
  files?: { mark: string; sha256: string }[];
  /** The items released as not examined, which have no report. */
  not_examined?: string[];
}

export async function reportState(path: string, signal: AbortSignal): Promise<ReportState> {
  const answer = (await (await call("GET", path, undefined, signal)).json()) as ReportState;
  // Waiting, and ready for the files, are the states in which the program still waits for this page.
  if (answer.state !== "waiting" && answer.state !== "ready") open.delete(path.slice(path.lastIndexOf("/") + 1));
  return answer;
}

/** The officer confirms in the program, which then asks the Auditor. Ends when the program has its answer. */
export async function askReport(caseRef: string, signal: AbortSignal): Promise<{ path: string; answer: ReportState }> {
  const path = await ask("/v1/reports", { case: caseRef }, signal);
  const answer = await until<ReportState>(path, signal);
  if (answer.state !== "ready") open.delete(path.slice(path.lastIndexOf("/") + 1));
  return { path, answer };
}

/** Gives the program the bytes of one report. It refuses (422) bytes that are not the released report. */
export async function sendReport(path: string, mark: string, bytes: Blob, signal: AbortSignal): Promise<void> {
  await call("POST", `${path}/file?mark=${encodeURIComponent(mark)}`, bytes, signal);
}

/** Why the sign-in is to end: its token was taken out, or could not be read for some time (FR-AUTH-05). */
export type TokenEnd = "removed" | "unreadable";

export async function tokenEnded(): Promise<TokenEnd | null> {
  const a = (await (await call("GET", "/v1/token")).json()) as { removed: boolean; unreadable?: boolean };
  return a.removed ? "removed" : a.unreadable ? "unreadable" : null;
}

/**
 * Ends the sitting and locks the token. The program is always told: a page that was loaded again, or a second tab,
 * holds no bearer or an old one.
 */
export async function endSitting(): Promise<void> {
  const held = bearer !== "";
  try {
    // keepalive: the request still arrives when the page is being closed or reloaded.
    if (held) {
      try {
        await call("POST", "/v1/end", undefined, undefined, true);
        return;
      } catch (e) {
        if (!(e instanceof SignerError && e.kind === "no_sitting")) throw e;
      }
    }
    try {
      await call("POST", "/v1/signout", undefined, undefined, true);
    } catch (e) {
      // A program that is not running holds no unlocked token. A page that had no sitting has nothing to warn of.
      if (held || !(e instanceof SignerError && e.kind === "unreachable")) throw e;
    }
  } finally {
    bearer = "";
  }
}

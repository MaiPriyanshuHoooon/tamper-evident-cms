// The one place that talks to the server. Same origin only; the session is a
// cookie, and writes carry the CSRF token from GET /api/me.

export type Role = "io" | "lab_manager" | "team_lead" | "analyst" | "auditor" | "super_admin";

export interface Me {
  user_id: string;
  role: Role;
  name?: string;
  csrf_token?: string;
  alerts?: number;
  /** Menu counts, keyed by page id (see nav.ts). */
  counts?: Record<string, number>;
}

export type ErrorKind = "unreachable" | "signed_out" | "refused" | "not_found" | "rejected" | "server";

export class ApiError extends Error {
  constructor(
    readonly kind: ErrorKind,
    message: string,
  ) {
    super(message);
  }
}

const messages: Record<ErrorKind, string> = {
  unreachable: "The server could not be reached. Check the connection and try again.",
  signed_out: "You are signed out. Sign in again.",
  refused: "You are not allowed to do this.",
  not_found: "The server did not find what was asked for. Tell your administrator if this continues.",
  rejected: "The server did not accept this.",
  server: "The server reported an error. Try again, and tell your administrator if it continues.",
};

export function errorFor(status: number, detail = "", retryAfter: string | null = null): ApiError {
  if (status === 429) {
    const wait = retryAfter && /^\d+$/.test(retryAfter) ? `after ${retryAfter} seconds` : "later";
    return new ApiError("rejected", `Too many tries. Try again ${wait}.`);
  }
  const kind: ErrorKind =
    status === 401 ? "signed_out"
    : status === 403 ? "refused"
    : status === 404 ? "not_found"
    : status >= 500 ? "server"
    : "rejected";
  const text = kind === "rejected" && detail.trim() ? `${messages.rejected} ${detail.trim()}` : messages[kind];
  return new ApiError(kind, text);
}

export function asApiError(e: unknown): ApiError {
  return e instanceof ApiError ? e : new ApiError("unreachable", messages.unreachable);
}

let csrfToken = "";
export const setCsrfToken = (token: string) => {
  csrfToken = token;
};

let sessionEnded = () => {};
/** `listener` is called when the server answers 401 to a signed-in page's request. */
export const onSessionEnded = (listener: () => void) => {
  sessionEnded = listener;
};
// For these a 401 is an ordinary answer: a refused sign-in, "nobody is signed in", or already signed out.
const MAY_BE_SIGNED_OUT = /^\/api\/(sign-in|sign-out$|me$)/;

export async function request<T>(method: "GET" | "POST" | "PUT", path: string, body?: unknown): Promise<T> {
  const headers: Record<string, string> = {};
  if (method !== "GET" && csrfToken) headers["X-CSRF-Token"] = csrfToken;
  const form = body instanceof FormData;
  if (body !== undefined && !form) headers["Content-Type"] = "application/json";

  let res: Response;
  try {
    res = await fetch(path, {
      method,
      headers,
      credentials: "same-origin",
      body: body === undefined ? undefined : form ? body : JSON.stringify(body),
    });
  } catch {
    throw new ApiError("unreachable", messages.unreachable);
  }
  if (res.status === 401 && !MAY_BE_SIGNED_OUT.test(path)) sessionEnded();
  if (!res.ok) throw errorFor(res.status, await res.text().catch((e: Error) => e.message), res.headers.get("Retry-After"));
  if (res.status === 204) return undefined as T;
  // A page that is not JSON means the endpoint is not there.
  if (!res.headers.get("Content-Type")?.includes("application/json")) {
    throw new ApiError("not_found", messages.not_found);
  }
  return (await res.json()) as T;
}

// ---- Sign-in and sign-out. []byte values are standard base64.

export const getMe = () => request<Me>("GET", "/api/me");
export const getChallenge = () => request<{ id: string; challenge: string }>("POST", "/api/sign-in/challenge");
/** 204 with the session cookie. Every refusal is 401 with the same words. */
export const signIn = (body: { id: string; user_id: string; password: string; otp: string; chain: string[]; signature: string }) =>
  request<void>("POST", "/api/sign-in", body);
export const signOut = () => request<void>("POST", "/api/sign-out");

// ---- Signed actions (SDS §3.3): prepare, sign in the signing program, commit

export interface Prepared {
  id: string;
  /** The exact bytes to sign. */
  content: string;
}
/** Action names are those of SDS §10.3. One call makes one block, so one case. */
export const prepareAction = (action: string, case_ref: string, data: unknown) =>
  request<Prepared>("POST", "/api/actions/prepare", { action, case_ref, data });
export interface SignedAction {
  id: string;
  chain: string[];
  signature: string;
}
/** Saves every action or none (D-19). */
export const commitActions = (actions: SignedAction[]) =>
  request<{ blocks: { block: number; code: string }[] }>("POST", "/api/actions/commit", { actions });

/** The signed reveal of a lock secret. `secret` (base64) is absent if the block was saved but the value could not be read. */
export const revealAction = (id: string, chain: string[], signature: string) =>
  request<{ block: number; code: string; secret?: string | null }>("POST", `/api/actions/${encodeURIComponent(id)}/reveal`, { chain, signature });

// ---- Dashboards: GET /api/dashboard answers for the signed-in role

export type Priority = "critical" | "urgent" | "routine";

export interface IoDashboard {
  open_cases: number;
  on_hold: number;
  returned_to_me: number;
  items_to_collect: number;
  cases: { case_ref: string; title: string; priority?: Priority; due_date?: string; status: string; on_hold: boolean; note?: string }[];
  collect: { case_ref: string; mark: string; description: string; note: string }[];
  reports: { case_ref: string; kind: "report" | "court_package"; released_at: string }[];
}

export interface Analyst {
  user_id: string;
  name: string;
  open_items: number;
}

export interface LabManagerDashboard {
  awaiting_acceptance: number;
  awaiting_final_review: number;
  on_hold: number;
  awaiting_return: number;
  alert?: { case_ref: string; detail: string };
  cases: { case_ref: string; title: string; requested: Priority; approved?: Priority; due_date?: string; analysts: string[]; status: string; on_hold: boolean }[];
  analysts: Analyst[];
}

export interface TeamLeadDashboard {
  awaiting_assignment: number;
  in_examination: number;
  awaiting_review: number;
  returned: number;
  /** Analysts who may be chosen. The reviewer is never the author, so the Team Lead is not listed. */
  analysts: Analyst[];
  assign: { case_ref: string; title: string; priority: Priority; accepted_at: string; items: { mark: string; type: string; description: string }[] }[];
}

export interface AnalystDashboard {
  items_with_me: number;
  critical: number;
  on_hold: number;
  returned: number;
  items: { case_ref: string; mark: string; description: string; priority: Priority; due_date?: string; status: string; on_hold: boolean }[];
  next?: { case_ref: string; mark: string; lock_held: boolean; steps: { label: string; state: "done" | "current" | "todo"; at?: string; hint?: string }[] };
}

// ---- Super Admin: users and no case content

export interface UsersPage {
  users: { user_id: string; name: string; role: Role; certificate: "registered" | "change_proposed" | "none"; active: boolean }[];
  pending?: { name: string; role: Role; change: string; proposed_by: string; confirmer: string };
}

// ---- Custody timeline: GET /api/cases/timeline?case=318%2F2026

export type CheckResult = "match" | "mismatch" | "pending";

export interface Timeline {
  case_ref: string;
  title: string;
  on_hold: boolean;
  case_blocks: { count: number; missing: number };
  checks: { chain: CheckResult; tables: CheckResult; auditor_copy: CheckResult; receipts: CheckResult; hourly_check_at?: string };
  steps: {
    case_seq: number;
    time: string;
    step: string;
    action: string;
    officer: string;
    role: Role;
    signature: "dsc" | "session";
    ledger_block: number;
    receipt: boolean;
    fingerprint?: string;
  }[];
  remaining: { step: number; action: string; state: "awaiting" | "progress" }[];
  files: { name: string; sha256: string }[];
}

// ---- Intake: files and drafts

export interface Stored {
  sha256: string;
  alg: string;
}
/** The server fingerprints what it receives. limit: the browser holds the file while it is sent. */
export function uploadFile(name: string, bytes: Blob) {
  const form = new FormData();
  form.append("file", bytes, name);
  return request<Stored>("POST", "/api/files", form);
}
export const createDraft = (draft: unknown) => request<{ id: string }>("POST", "/api/drafts", draft);
export const saveDraft = (id: string, draft: unknown) => request<void>("PUT", `/api/drafts/${encodeURIComponent(id)}`, draft);
/** The lock secret goes on its own, is encrypted by the server at once and never comes back (FR-ITEM-05). */
export const saveLock = (draft: string, mark: string, kind: string, value: string) =>
  request<void>("PUT", `/api/drafts/${encodeURIComponent(draft)}/items/${encodeURIComponent(mark)}/lock`, { kind, value });

// ---- Receiving (step 6) and return (step 12)

export interface Receiving {
  case_ref: string;
  title: string;
  priority: Priority;
  handed_over_by: string;
  items: { mark: string; description: string; seal_no: string; upload?: boolean }[];
}

export interface Returning {
  case_ref: string;
  title: string;
  released_at: string;
  items: { mark: string; description: string; seal_no: string; resealed_by: string; condition: string; examination: string; photographs: number }[];
}

// The one place that talks to the server. Same origin only; the session is a
// cookie, and writes carry the CSRF token from GET /api/me.

import { m, t } from "./i18n";
import { serverSentence } from "./serverWords";
import type { SignedCondition } from "./record";

export type Role = "io" | "lab_manager" | "team_lead" | "analyst" | "auditor" | "super_admin";

/** While an appointment of the officer is in force (FR-AUTH-06): whom he or she acts for, in which role. */
interface Acting {
  for: string;
  name: string;
  role: Role;
  until: string;
}

/** One appointment of an acting officer. `until` is the first moment it no longer holds. */
export interface Appointment {
  proposal: string;
  user_id: string;
  name: string;
  for: string;
  for_name: string;
  role: Role;
  from: string;
  until: string;
}

/** The dashboard of a role: one's own, or that of the role acted in. */
export const dashboardPath = (me: Me, role: Role) => (me.role === role ? "/api/dashboard" : `/api/dashboard?as=${role}`);

/** One confirmed change of the officer's account (FR-ADM-04). */
export interface AccountChange {
  block?: number | string;
  at: string;
  role: Role;
  active: boolean;
  proposed_by: string;
  confirmed_by: string;
  reset?: ResetWhat;
  new_cert?: string;
}

export interface Me {
  user_id: string;
  role: Role;
  acting?: Acting;
  /** Set together when the officer's own account was changed since the sign-in before this one (FR-ADM-04). */
  account_changed_block?: string;
  account_changed_at?: string;
  account_changed_role?: Role;
  account_changed_active?: "true" | "false";
  account_changed_proposed_by?: string;
  account_changed_confirmed_by?: string;
  /** Set when that change was a reset of sign-in. */
  account_changed_reset?: ResetWhat;
  account_changed_new_cert?: string;
  /** JSON text: what the officer set anew alone since the sign-in before (D-75). */
  secrets_changed?: string;
  /** The changes before that one since the sign-in before this one, newest first: a list of AccountChange as JSON. */
  account_changes_earlier?: string;
  name?: string;
  csrf_token?: string;
  alerts?: number;
  /** Told to those who see the lists of cancelled certificates when the newest one is old (FR-SIG-03). */
  list_warning?: string;
}

type ErrorKind = "unreachable" | "signed_out" | "refused" | "not_found" | "rejected" | "server";

export class ApiError extends Error {
  /** `words` as a function words the message each time it is read, so that it follows the chosen language. */
  constructor(
    readonly kind: ErrorKind,
    words: string | (() => string),
    /** The server's fixed code for a refusal of a case endpoint (Cms-Error). */
    readonly code = "",
  ) {
    super();
    Object.defineProperty(this, "message", typeof words === "function" ? { get: words } : { value: words });
  }
}

const messages: Record<ErrorKind, string> = {
  unreachable: m("The server could not be reached. Check the connection and try again."),
  signed_out: m("You are signed out. Sign in again."),
  refused: m("You are not allowed to do this."),
  not_found: m("The server did not find what was asked for. Tell your administrator if this continues."),
  rejected: m("The server did not accept this."),
  server: m("The server reported an error. Try again, and tell your administrator if it continues."),
};

// The words for each code of the header Cms-Error (server/internal/api/refuse.go).
const codes: Record<string, string> = {
  bad_request: m("The server could not read the request."),
  too_large: m("What was sent is too large."),
  not_allowed: m("You may not take this action."),
  not_found: m("There is no such record for you."),
  not_prepared: m("This action is no longer waiting. Start it again."),
  too_many: m("Too many actions or drafts are waiting. Finish or sign them first, or try again in a few minutes."),
  out_of_order: m("The case is not in a state for this action. Open the page again."),
  held: m("The case is on hold. No action can be taken on it."),
  case_exists: m("A case with this reference is already registered."),
  signer_changed: m("An officer named in this action no longer has that role or an active account. Start it again."),
  user_rules: m("The rules for changing users do not allow this."),
  certificate_chain: m("The certificate file does not lead to an installed root. Choose a file that holds the officer's certificate and the certificate of the authority that issued it."),
  use_reveal: m("A lock PIN is revealed from its own button."),
  unknown_action: m("The server does not know this action."),
  invalid: m("Something in the record is missing or not in the expected form."),
  mismatch: m("The evidence does not match what was registered. Do not sign. Tell the Lab Manager."),
  signature: m("The signature was not accepted. Sign with your own registered DSC."),
  revocation_list: m("The list of cancelled certificates is out of date, so nobody can sign. Tell your administrator."),
  file: m("A file named here is not one you uploaded. Attach it again."),
  fingerprint: m("The file arrived changed: its fingerprint is not the one your computer made. Attach it again."),
  file_type: m("Only PDF, JPEG, PNG and raw image files are taken."),
  file_stored: m("The server holds a different record of this file and cannot take it. Tell your administrator."),
  upload_gone: m("The half-sent file is no longer on the server. Attach it again."),
  upload_busy: m("This file is being sent from another window."),
  upload_offset: m("This file is being sent from another window."),
  upload_incomplete: m("The file is not complete on the server. Attach it again."),
  too_many_uploads: m("Too many files are waiting half sent. Pick one of them again to finish it. A half-sent file is removed after one day."),
  uploads_full: m("The server has no room for more half-sent files now. Try again later, or tell your administrator."),
  uploads_own_full: m("Your half-sent files leave no room for this one. Pick one of them again to finish it. A half-sent file is removed after one day."),
  disk_full: m("The server's disk is full, so the file was not taken. Tell your administrator."),
  check_failed: m("This case did not pass its check, so nothing is shown or released. The refusal has been recorded. Tell the Lab Manager."),
  no_auditor: m("The Auditor server cannot be reached. Reports, court packages, alerts and releases of a hold need it. Try again later."),
  release_refused: m("The Auditor server did not take this signature. Open the page again."),
  not_released: m("The reports of this case are not released, so no court package or certificate can be made."),
  not_checked: m("The Auditor server has not yet checked the newest record of this case. A check has been asked for. Try again in a few minutes."),
  awaiting_auditor: m("A record of this case has not reached the Auditor server yet. Try again in a few minutes."),
  record_damaged: m("A stored record of a case cannot be read, so the figures cannot be worked out; tell the Auditor."),
  case_changed: m("A record was added while the case was being checked. Open the page again."),
  list_unreadable: m("This file is not a list of cancelled certificates that the system can use."),
  list_issuer: m("The list is not signed by the authority whose certificate was given, or the system does not trust that authority."),
  list_old: m("The list is not newer than the one the system already has."),
  list_dates: m("The dates of the list are not right: it is issued in the future, or its next update has passed."),
  list_limited: m("The list covers only some of the certificates of the authority, so it cannot be used. Get the full list of the authority."),
  list_part: m("The list may be only one part of the list of the authority: it is for another distribution point than the list the system has. Get the full list of the authority."),
};

export function errorFor(status: number, detail = "", retryAfter: string | null = null, code = ""): ApiError {
  const known = Object.hasOwn(codes, code) ? codes[code] : undefined;
  if (status === 429 && !known) {
    const wait = retryAfter && /^\d+$/.test(retryAfter) ? retryAfter : "";
    return new ApiError("rejected", () => (wait ? t("Too many tries. Try again after {n} seconds.", { n: wait }) : t("Too many tries. Try again later.")));
  }
  const kind: ErrorKind =
    status === 401 ? "signed_out"
    : status === 403 ? "refused"
    : status === 404 ? "not_found"
    : status >= 500 ? "server"
    : "rejected";
  // The server says which field or item it is.
  if ((code === "draft_lock" || code === "invalid") && detail.trim()) return new ApiError(kind, () => serverSentence(detail.trim()), code);
  if (known) return new ApiError(kind, () => t(known), code);
  return new ApiError(kind, () => (kind === "rejected" && detail.trim() ? `${t(messages.rejected)} ${serverSentence(detail.trim())}` : t(messages[kind])));
}

export function asApiError(e: unknown): ApiError {
  return e instanceof ApiError ? e : new ApiError("unreachable", () => t(messages.unreachable));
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
// Installation and account set-up are done without a sign-in: their 401 is a refused set-up.
const MAY_BE_SIGNED_OUT = /^\/api\/(sign-in|setup\/|sign-out$|me$)/;

// Set when the page is being loaded anew because the officer changed (tabs.ts). From then on nothing is sent, and an
// answer to what was already on its way is not used, so that no further step follows it.
let stopped = false;
export const stopRequests = () => {
  stopped = true;
};
export const requestsStopped = () => stopped;
function checkStopped() {
  if (stopped) throw new ApiError("signed_out", () => t(messages.signed_out));
}

export async function request<T>(method: "GET" | "POST" | "PUT", path: string, body?: unknown, signal?: AbortSignal): Promise<T> {
  const headers: Record<string, string> = {};
  if (method !== "GET" && csrfToken) headers["X-CSRF-Token"] = csrfToken;
  // A form and the bytes of a part are sent as they are.
  const raw = body instanceof FormData || body instanceof Blob;
  if (body !== undefined && !(body instanceof FormData)) headers["Content-Type"] = raw ? "application/octet-stream" : "application/json";

  checkStopped();
  let res: Response;
  try {
    res = await fetch(path, {
      method,
      headers,
      credentials: "same-origin",
      body: body === undefined ? undefined : raw ? body : JSON.stringify(body),
      signal,
    });
  } catch {
    throw new ApiError("unreachable", () => t(messages.unreachable));
  }
  checkStopped();
  if (res.status === 401 && !MAY_BE_SIGNED_OUT.test(path)) sessionEnded();
  if (!res.ok) throw errorFor(res.status, await res.text().catch((e: Error) => e.message), res.headers.get("Retry-After"), res.headers.get("Cms-Error") ?? "");
  // An answer with no body says at most the name of a stored lock secret.
  if (res.status === 204) return (res.headers.get("Cms-Lock") ?? undefined) as T;
  // A page that is not JSON means the endpoint is not there.
  if (!res.headers.get("Content-Type")?.includes("application/json")) {
    throw new ApiError("not_found", () => t(messages.not_found));
  }
  return (await res.json()) as T;
}

/**
 * The bytes of one released report, for the signing program to check and save (FR-AUD-12). The page never saves
 * them itself. limit: a report is held in the browser's memory on its way.
 */
export async function reportBytes(caseRef: string, mark: string, signal: AbortSignal): Promise<Blob> {
  const path = `/api/cases/report?case=${encodeURIComponent(caseRef)}&mark=${encodeURIComponent(mark)}`;
  checkStopped();
  let res: Response;
  let bytes: Blob | undefined;
  try {
    res = await fetch(path, { credentials: "same-origin", cache: "no-store", signal });
    if (res.ok) bytes = await res.blob();
  } catch {
    throw new ApiError("unreachable", () => t(messages.unreachable));
  }
  checkStopped();
  if (bytes) return bytes;
  if (res.status === 401) sessionEnded();
  throw errorFor(res.status, await res.text().catch((e: Error) => e.message), res.headers.get("Retry-After"), res.headers.get("Cms-Error") ?? "");
}

// ---- Sign-in and sign-out. []byte values are standard base64.

export const getMe = () => request<Me>("GET", "/api/me");
/** The name of the window event that asks the page to read GET /api/me again. */
export const ME_CHANGED = "cms:me-changed";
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
interface SignedAction {
  id: string;
  chain: string[];
  signature: string;
}
export interface Signer {
  user_id: string;
  name: string;
  role: Role;
  signed: boolean;
}
interface Saved {
  block: number;
  code: string;
}
/** Saves every action or none (D-19). An action of several signers goes alone; until its last signature the
 * answer has no block and says who has signed (`waiting`). */
export const commitActions = (actions: SignedAction[], draft?: SignedDraft) =>
  request<{ blocks: Saved[]; waiting?: { id: string; expires_at: string; signers: Signer[] }; /** Drafts of the registered case that are left. */ other_drafts?: number }>(
    "POST", "/api/actions/commit", { actions, draft });
/** With a registration: the draft that is signed ("" when none was saved) and the name of each lock secret that the
 * form holds, by item mark. Not part of what is signed. */
export interface SignedDraft {
  id: string;
  locks: Record<string, string>;
}

// ---- Several signers and user changes (SDS §3.3, §10)

export interface WaitingAction {
  id: string;
  action: string;
  case_ref: string;
  /** The exact bytes that every signer signs. */
  content: string;
  started_by: string;
  expires_at: string;
  signers: Signer[];
}
export interface UserChange {
  /** Set for an appointment of an acting officer: the other fields are then those of the acting officer. */
  acting?: Pick<Appointment, "for" | "for_name" | "role" | "from" | "until"> & { ends?: boolean };
  proposal: string;
  user_id: string;
  name: string;
  role: Role;
  cert_sha256: string;
  active: boolean;
  proposed_by: string;
  /** Set for a reset of sign-in: the record itself does not change. */
  reset?: ResetWhat;
  reason?: string;
}
export interface Waiting {
  to_sign: WaitingAction[];
  mine: WaitingAction[];
  user_changes: UserChange[];
  /** The second signatures of a Lab Manager that are no action of a case: a list of cancelled DSCs, a release. */
  lists?: { id: string; started_by: string; content: string; expires_at: string }[];
  releases?: { alert: number; case_ref: string }[];
  /** The Auditor server could not be asked, so a release may wait. */
  releases_unknown?: boolean;
}
export type ReminderStep = "returned" | "accept" | "assign" | "receive" | "examine" | "technical_review" | "final_review";
export interface Reminders {
  due: { case_ref: string; due_date: string; overdue: boolean; step: ReminderStep }[];
  seals: { case_ref: string; mark: string; description: string }[];
  certificates: { name: string; until: string; own: boolean }[];
}
/** The officer whose turn it is refuses, or the first one withdraws. */
export const refuseAction = (id: string) => request<object>("POST", `/api/actions/${encodeURIComponent(id)}/refuse`);
export const prepareConfirmation = (proposal: string) =>
  request<Prepared>("POST", "/api/users/changes/prepare", { action: "user.confirmed", proposal });
export type ResetWhat = "password" | "authenticator" | "both";
export const RESET_WORDS: Record<ResetWhat, string> = { password: m("password"), authenticator: m("authenticator"), both: m("password and authenticator") };
/** The first step of a reset of a forgotten password or a lost authenticator (FR-ADM-04). */
export const prepareReset = (reset: { user_id: string; what: ResetWhat; reason: string }) =>
  request<Prepared>("POST", "/api/users/changes/prepare", { action: "user.proposed", reset });
/** The Super Admin's proposal of a user record. `chain` (base64 DER) is left out when the certificate stays. */
export const prepareProposal = (record: { user_id: string; name: string; role: Role; active: boolean; chain?: string[] }) =>
  request<Prepared>("POST", "/api/users/changes/prepare", { action: "user.proposed", record });
/** The Super Admin's proposal of an acting officer, on days in IST, `to` being the last; or of an early end. */
export const prepareActing = (acting: { user_id: string; for: string; from: string; to: string }) =>
  request<Prepared>("POST", "/api/users/changes/prepare", { action: "acting.proposed", acting });
export const prepareActingEnd = (ends: string) =>
  request<Prepared>("POST", "/api/users/changes/prepare", { action: "acting.proposed", ends });
export const commitUserChange = (signed: SignedAction) => request<Saved>("POST", "/api/users/changes/commit", signed);

/** The signed reveal of a lock secret. `secret` (base64) is absent if the block was saved but the value could not be read. */
export const revealAction = (id: string, chain: string[], signature: string) =>
  request<{ block: number; code: string; secret?: string | null }>("POST", `/api/actions/${encodeURIComponent(id)}/reveal`, { chain, signature });

// ---- Lists of cancelled certificates (FR-SIG-03): two officers bring a new one in

export interface RevocationLists {
  lists: { issuer: string; number: string; this_update: string; next_update: string; sha256: string }[];
  /** Imports that have the first signature and wait for the Lab Manager's. */
  waiting: { id: string; content: string; started_by: string; expires_at: string }[];
}
/** `list` and `issuer` are base64 DER: the list and the certificate of the authority that signed it. */
export const prepareList = (list: string, issuer: string) => request<Prepared>("POST", "/api/revocation-lists/prepare", { list, issuer });
/** The Super Admin's signature is kept (`waiting`); the Lab Manager's saves the block. */
export const commitList = (signed: SignedAction) =>
  request<{ waiting?: boolean; block?: number; code?: string }>("POST", "/api/revocation-lists/commit", signed);

// ---- Dashboards: GET /api/dashboard answers for the signed-in role

export type Priority = "critical" | "urgent" | "routine";

export interface IoDashboard {
  /** Only while the Auditor server is silent. */
  alert?: LabManagerDashboard["alert"];
  open_cases: number;
  on_hold: number;
  returned_to_me: number;
  items_to_collect: number;
  cases: { case_ref: string; title: string; priority?: Priority; due_date?: string; overdue?: boolean; status: string; on_hold: boolean; note?: string; /** A released case that is being amended. */ reopened?: boolean }[];
  collect: ({ case_ref: string; mark: string; description: string; note: string } & DueDate)[];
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
  /** While a hold lasts; `unknown` when the Auditor server could not be asked. `case_ref` "" is the whole ledger. */
  alert?: { case_ref: string; detail: string; unknown?: boolean; ended?: boolean };
  cases: { case_ref: string; title: string; requested: Priority; approved?: Priority; due_date?: string; overdue?: boolean; analysts: string[]; status: string; on_hold: boolean }[];
  analysts: Analyst[];
}

/** GET /api/figures?month=YYYY-MM: the Lab Manager's figures of one month of IST. `month` "" asks for this one. */
export interface Figures {
  month: string;
  turnaround: { cases: number; average_seconds: number };
  steps: { state: string; count: number; average_seconds: number }[];
  rejections: { unit: string; count: number; cases: { case_ref: string; reason: string; at: string }[] }[];
}

/** The legal due date of the case of a queue row (FR-CASE-05); overdue: it has passed and no report is released. */
export interface DueDate { due_date?: string; overdue?: boolean }

export interface TeamLeadDashboard {
  /** Only while the Auditor server is silent. */
  alert?: LabManagerDashboard["alert"];
  awaiting_assignment: number;
  in_examination: number;
  awaiting_review: number;
  returned: number;
  review?: ({ case_ref: string; title: string; priority: Priority } & DueDate)[];
  /** Cases before review whose items have an analyst. */
  reassign?: ({ case_ref: string; title: string } & DueDate)[];
  /** Released cases with a device that is still to be re-sealed. */
  reseal?: ({ case_ref: string; title: string } & DueDate)[];
  /** Analysts who may be chosen. The reviewer is never the author, so the Team Lead is not listed. */
  analysts: Analyst[];
  assign: ({ case_ref: string; title: string; priority: Priority; on_hold?: boolean; accepted_at: string; items: { mark: string; type: string; description: string }[] } & DueDate)[];
}

export interface AnalystDashboard {
  /** Only while the Auditor server is silent. */
  alert?: LabManagerDashboard["alert"];
  items_with_me: number;
  critical: number;
  on_hold: number;
  returned: number;
  items: { case_ref: string; mark: string; description: string; priority: Priority; due_date?: string; overdue?: boolean; status: string; on_hold: boolean; /** The lock secret can be revealed now. */ reveal?: boolean }[];
  next?: { case_ref: string; mark: string; lock_held: boolean; steps: { label: string; state: "done" | "current" | "todo"; at?: string; hint?: string }[] };
}

// ---- Super Admin: users and no case content

export interface ProposedChange { user_id: string; name: string; role: Role; change: string; new_certificate: boolean; proposed_by: string; confirmer: string }
export interface UsersPage {
  users: { user_id: string; name: string; role: Role; certificate: "registered" | "change_proposed" | "none"; active: boolean }[];
  /** Every change of an account that waits for a second person, oldest first. */
  waiting?: ProposedChange[];
  pending?: Omit<ProposedChange, "user_id" | "new_certificate">;
}

// ---- Custody timeline: GET /api/cases/timeline?case=318%2F2026

export type CheckResult = "match" | "mismatch" | "pending";

export interface Handover {
  kind: "in" | "out";
  ledger_block: number;
  /** SHA-256 of the block. */
  code: string;
  time: string;
  /** The Auditor's receipt of the block. */
  receipt: boolean;
  handed_over_by: { name: string; rank?: string; id?: string };
  received_by: { name: string; rank?: string; id?: string };
  signed_by: string;
  role: Role;
  acting_for?: string;
  corrected_in?: number[];
  items: { mark: string; description: string; seal_no: string; condition: SignedCondition; fingerprints: { kind: "file" | "image"; sha256: string }[] }[];
}

export interface Timeline {
  case_ref: string;
  title: string;
  on_hold: boolean;
  case_blocks: { count: number; missing: number };
  checks: { chain: CheckResult; tables: CheckResult; auditor_copy: CheckResult; receipts: CheckResult; /** Not sent by the server, and not shown. */ hourly_check_at?: string };
  steps: {
    case_seq: number;
    time: string;
    step: string;
    action: string;
    officer: string;
    role: Role;
    /** The name of the person acted for, on a step taken by an acting officer. */
    acting_for?: string;
    signature: "dsc" | "session";
    ledger_block: number;
    receipt: boolean;
    fingerprint?: string;
    /** On a correction: the block it corrects, why, and each value before and after. */
    correction?: { corrects: number; reason: string; sent_back?: boolean; changes: { field: string; mark?: string; old: string; new: string }[] };
    /** On a reopening: why. On an amended report: what changed. */
    reason?: string;
    changes?: { mark: string; changes: string }[];
  }[];
  remaining: { step: number; action: string; state: "awaiting" | "progress" }[];
  /** What a receipt is printed for (F4.22): the acceptance and each return to the officer. */
  handovers?: Handover[];
  files: { name: string; sha256: string }[];
}

// ---- Intake: files and drafts

interface Stored {
  sha256: string;
  alg: string;
}
/** The server fingerprints what it receives. limit: the browser holds the file while it is sent. */
export function uploadFile(name: string, bytes: Blob, sha256: string) {
  const form = new FormData();
  form.append("file", bytes, name);
  // After the file: the server compares it with what arrived and keeps nothing that differs.
  form.append("sha256", sha256);
  return request<Stored>("POST", "/api/files", form);
}
// A large file goes up in parts and goes on where it stopped (F5.20, ADR-050). The server says what it has.

/** Begins the upload, or finds it. With `sha256` in the answer the server has the whole file already. */
export const startUpload = (ref: string, file: { name: string; size: number; sha256: string; type: string }, signal: AbortSignal) =>
  request<{ id: string; received: number; part_size: number; sha256?: string }>("POST", `/api/uploads?case=${encodeURIComponent(ref)}`, file, signal);
export const sendUploadPart = (id: string, offset: number, part: Blob, signal: AbortSignal) =>
  request<{ received: number }>("POST", `/api/uploads/${encodeURIComponent(id)}/part?offset=${offset}`, part, signal);
export const finishUpload = (id: string, signal: AbortSignal) =>
  request<Stored>("POST", `/api/uploads/${encodeURIComponent(id)}/finish`, undefined, signal);

/** Drops an unfinished upload of the officer. */
export const stopUpload = (id: string) => request<object>("POST", `/api/uploads/${encodeURIComponent(id)}/stop`);

/** Removes an own draft, with the device lock PINs it holds. */
export const deleteDraft = (id: string) => request<unknown>("POST", `/api/drafts/${encodeURIComponent(id)}/delete`);
export const createDraft = (draft: unknown) => request<{ id: string }>("POST", "/api/drafts", draft);
export const saveDraft = (id: string, draft: unknown) => request<void>("PUT", `/api/drafts/${encodeURIComponent(id)}`, draft);
/** The lock secret goes on its own, is encrypted by the server at once and never comes back (FR-ITEM-05). The
 * answer is the name of what is now held. */
export const saveLock = (draft: string, mark: string, kind: string, value: string) =>
  request<string>("PUT", `/api/drafts/${encodeURIComponent(draft)}/items/${encodeURIComponent(mark)}/lock`, { kind, value });

// ---- Receiving (step 6) and return (step 12)

export interface Receiving {
  case_ref: string;
  title: string;
  priority: Priority;
  handed_over_by: string;
  items: { mark: string; description: string; seal_no: string; upload?: boolean; sha256?: string }[];
}

export interface Returning {
  case_ref: string;
  title: string;
  released_at: string;
  items: { mark: string; description: string; seal_no: string; resealed_by: string; condition: string; examination: string; photographs: number }[];
}

/** What each role may and may never do (GET /api/roles, F5.12). */
export interface RolesPage {
  roles: { role: Role; may: { words: string; from: string[] }[]; never: string[] }[];
  /** `actions` are the names of the records concerned. */
  two_persons: { what: string; first: Role; then: Role[]; actions: string[] }[];
}

export interface DiskSpace {
  free: number;
  total: number;
}

/** Figures of the main server (GET /api/health, F5.13). `null` or "" is a figure that is not known. */
export interface HealthPage {
  checked_at: string;
  database: { reachable: boolean; bytes: number | null };
  storage: DiskSpace | null;
  database_disk: DiskSpace | null;
  auditor: { last_contact: string; difference_ms: number } | null;
  waiting_receipts: number | null;
  lists: { authority: string; issued: string; next_due: string }[] | null;
  version: string;
}

/** How a nightly job last ended. `ended` is "" when not known. */
export interface LastRun {
  state: "ok" | "failed" | "old" | "missing" | "unreadable";
  ended: string;
}

/** GET /api/backups (F5.14). */
export interface BackupsPage {
  checked_at: string;
  backup: LastRun;
  filecopy: LastRun;
}

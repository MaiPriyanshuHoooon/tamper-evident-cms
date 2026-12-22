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

export type ErrorKind = "unreachable" | "signed_out" | "refused" | "rejected" | "server";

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
  rejected: "The server did not accept this.",
  server: "The server reported an error. Try again, and tell your administrator if it continues.",
};

export function errorFor(status: number, detail = ""): ApiError {
  const kind: ErrorKind =
    status === 401 ? "signed_out"
    : status === 403 ? "refused"
    : status === 404 ? "unreachable"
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
  if (!res.ok) throw errorFor(res.status, await res.text().catch((e: Error) => e.message));
  if (res.status === 204) return undefined as T;
  // A page that is not JSON means the endpoint is not there.
  if (!res.headers.get("Content-Type")?.includes("application/json")) {
    throw new ApiError("unreachable", messages.unreachable);
  }
  return (await res.json()) as T;
}

// ---- Sign-in

export interface SignInStart {
  sign_in_id: string;
}
export interface SignInState {
  state: "waiting" | "done" | "refused";
}

export const getMe = () => request<Me>("GET", "/api/me");
export const startSignIn = (user_id: string, password: string, otp: string) =>
  request<SignInStart>("POST", "/api/sign-in", { user_id, password, otp });
/** The signing program completes the DSC step with the server; the page only asks how it went. */
export const getSignInState = (id: string) => request<SignInState>("GET", `/api/sign-in/${encodeURIComponent(id)}`);
export const signOut = () => request<void>("POST", "/api/sign-out");

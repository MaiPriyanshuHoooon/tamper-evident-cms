import { renderToString } from "react-dom/server";
import { describe, expect, it } from "vitest";
import { App, AppView, type Session } from "./App";
import { ApiError, asApiError, errorFor, type Role } from "./api";
import { formatDate, formatDateTime, formatToday, initials, shortHash } from "./format";
import { canOpen, entries, parseHash, href, type PageId } from "./nav";
import { Icon } from "./icons";
import { SignInForm, SignInWaiting } from "./signin";
import { caseStatus, isProblem, itemStatus, Status, type StatusKind } from "./status";
import { Hash, Loaded } from "./ui";

const noop = () => {};
const view = (session: Session, hash = "") =>
  renderToString(<AppView session={session} hash={hash} onSignedIn={noop} onSignOut={noop} />);
const as = (role: Role, hash = "") => view({ state: "ok", me: { user_id: "u1", name: "V. Kapoor", role } }, hash);

describe("App", () => {
  it("shows the system name, and never claims to be tamper-proof", () => {
    const html = renderToString(<App />) + view({ state: "signed_out" });
    expect(html).toContain("Tamper-Evident Case Management System");
    expect(html.toLowerCase()).not.toContain("tamper-proof");
    expect(html.toLowerCase()).not.toContain("blockchain integrated");
  });

  it("says that the server could not be reached only when the network failed", () => {
    expect(view({ state: "error", error: asApiError(new TypeError("Failed to fetch")) })).toContain("could not be reached");
    const missing = view({ state: "error", error: errorFor(404) });
    expect(missing).not.toContain("could not be reached");
    expect(missing).toContain("did not find");
  });
});

describe("sign in", () => {
  const form = renderToString(<SignInForm error="" onSubmit={noop} />);
  const waiting = renderToString(<SignInWaiting userId="rsharma" checking={false} onCancel={noop} />);

  it("asks for user ID, password and one-time code, and has no PIN field", () => {
    const names = [...form.matchAll(/<input[^>]*name="([^"]+)"/g)].map((m) => m[1]);
    expect(names).toEqual(["user_id", "password", "otp"]);
    expect(waiting).not.toContain("<input");
  });

  it("says where the PIN is typed and that sign-ins are recorded", () => {
    expect(form).toContain("PIN entered in the signing program");
    expect(waiting).toContain("This page never asks for the PIN");
    expect(view({ state: "signed_out" })).toContain("including failed attempts, is recorded");
  });
});

describe("waiting for the server's answer to a sign-in", () => {
  it("draws no tick at the unlocked token", () => {
    const checking = renderToString(<SignInWaiting userId="rsharma" checking onCancel={noop} />);
    expect(checking).toContain("Unlocked in the signing program");
    expect(checking).not.toContain('class="draw"');
    expect(checking).not.toContain(renderToString(<Icon name="check" size={22} />));
  });
});

describe("role menu", () => {
  it("differs by role", () => {
    expect(entries("io").map((m) => m.label)).toContain("New case");
    expect(entries("analyst").map((m) => m.label)).toEqual(["My queue", "Examinations", "Reports", "Find cases", "Custody history"]);
    expect(as("team_lead")).toContain("Assign analyst");
    expect(as("team_lead")).not.toContain("New case");
  });

  it("gives an admin no case page", () => {
    const casePages: PageId[] = ["new-case", "custody", "receive", "return", "collect", "my-cases"];
    for (const page of casePages) {
      expect(canOpen("super_admin", page)).toBe(false);
      expect(as("super_admin", href(page, "318/2026"))).toContain("Case records are not available to admin accounts");
    }
    expect(as("super_admin")).not.toContain("Custody history");
  });

  it("refuses a page outside the role", () => {
    expect(as("analyst", "#/new-case")).toContain("not available to your role");
  });

  it("keeps a case number with a slash in the address", () => {
    expect(parseHash(href("custody", "318/2026"))).toEqual({ page: "custody", ref: "318/2026" });
    expect(parseHash("#/custody/%E0%A4%A").ref).toBe("%E0%A4%A");
  });
});

describe("status style (NFR-USE-01)", () => {
  it("is red only for refused, mismatch, on hold and alerts", () => {
    const kinds: StatusKind[] = ["done", "progress", "waiting", "review", "refused", "mismatch", "hold", "alert"];
    expect(kinds.filter(isProblem)).toEqual(["refused", "mismatch", "hold", "alert"]);
    for (const kind of kinds) {
      const html = renderToString(<Status kind={kind} label="x" />);
      expect(html.includes("problem")).toBe(isProblem(kind));
      expect(html).toContain("<svg");
    }
  });

  it("shows a case on hold as on hold whatever its state", () => {
    expect(caseStatus("released", true)).toEqual({ kind: "hold", label: "On hold" });
    expect(isProblem(itemStatus("mismatch").kind)).toBe(true);
    expect(isProblem(caseStatus("closed").kind)).toBe(false);
  });

  it("does not show an unknown state as finished", () => {
    expect(caseStatus("something_new")).toEqual({ kind: "waiting", label: "something_new" });
  });
});

describe("times and hashes", () => {
  it("shows UTC times in IST", () => {
    expect(formatDateTime("2026-12-09T06:17:12Z")).toBe("09 Dec 2026 11:47:12");
    expect(formatDateTime("2026-12-31T20:00:00Z")).toBe("01 Jan 2027 01:30:00");
    expect(formatDateTime("not a time")).toBe("not a time");
    expect(formatToday(new Date("2026-12-08T20:00:00Z"))).toBe("Wednesday, 9 December 2026");
  });

  it("does not shift a calendar date", () => {
    expect(formatDate("2027-02-05")).toBe("05 Feb 2027");
    expect(formatDate("2027-13-05")).toBe("2027-13-05");
  });

  it("shortens a hash and keeps the full value on hover", () => {
    const full = `a3f9${"0".repeat(56)}02be`;
    expect(shortHash(full)).toBe("a3f9…02be");
    expect(renderToString(<Hash value={full} />)).toContain(`title="${full}"`);
    expect(initials("R. Sharma")).toBe("RS");
  });
});

describe("loading and errors", () => {
  const show = (load: Parameters<typeof Loaded<string>>[0]["load"]) =>
    renderToString(<Loaded load={load} retry={noop}>{(d) => <p>{d}</p>}</Loaded>);

  it("shows loading, the error and the data", () => {
    expect(show({ state: "loading" })).toContain("Loading");
    expect(show({ state: "error", error: errorFor(404) })).toContain("did not find");
    expect(show({ state: "ok", data: "here" })).toContain("here");
    // A case that fails its check is named as stopped, with what to do; a try again would not help.
    const stopped = show({ state: "error", error: errorFor(409, "", null, "check_failed") });
    expect(stopped).toContain("This case is stopped: its record did not pass the check");
    expect(stopped).not.toContain("Try again");
  });

  it("sorts server answers into kinds", () => {
    expect([401, 403, 404, 409, 500].map((s) => errorFor(s).kind)).toEqual(["signed_out", "refused", "not_found", "rejected", "server"]);
    expect(errorFor(400, "items: needs at least one item").message).toContain("needs at least one item");
    expect(errorFor(500, "pq: secret detail").message).not.toContain("secret detail");
    expect(new ApiError("server", "m").message).toBe("m");
  });
});

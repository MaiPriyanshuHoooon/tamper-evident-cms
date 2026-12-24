// F6.14: the pages of the Auditor server (FR-AUD-09, FR-DASH-03, FR-ALR-04),
// after docs/04-ui/mockups checks, ledger, alert, incident and audit-log.
//
// Under test, in ./screens (views of what the server answers; the answers are
// described in server/internal/auditor/screens_data_test.go):
//   ChecksView({ state, checks })  LedgerView({ state, blocks })
//   AlertsView({ alerts })         AlertView({ alert })
//   IncidentView({ incident })     AuditLogView({ entries })
//   signIncident(alert, action, signal) -> { ok, message }
import { renderToString } from "react-dom/server";
import { afterEach, describe, expect, it, vi } from "vitest";
import { sign } from "../signer";
import { AlertsView, AlertView, AuditLogView, ChecksView, IncidentView, LedgerView, NoticesView, signIncident } from "./screens";

vi.mock("../signer", async (actual) => ({
  ...(await actual<typeof import("../signer")>()),
  hasSitting: () => true,
  sign: vi.fn(async (contents: string[]) => ({ chain: ["CERT"], signatures: contents.map(() => "SIG") })),
}));

const html = (el: React.ReactElement) => renderToString(el).replaceAll("<!-- -->", "");
const signal = () => new AbortController().signal;
afterEach(() => {
  vi.unstubAllGlobals();
  vi.mocked(sign).mockClear();
});

const at = "2026-12-15T09:00:00Z";
const atIST = "15 Dec 2026 14:30:00";
const rootA = `a3f9${"0".repeat(56)}02be`;
const rootB = `77c1${"0".repeat(56)}9d10`;
const state = {
  last_check: { time: at, type: "quick" as const, result: "match" as const },
  next_full_check: "2026-12-15T10:00:00Z", connected: true, last_comparison: at, blocks: 42,
  latest_root: rootA, blocks_without_receipt: 0, open_incidents: 0, clock: { time: at, difference_ms: 12 },
};
const check = { time: at, type: "full" as const, blocks: 42, root_calculated: rootA, root_copy: rootA, result: "match" as const };
const bad = { ...check, type: "quick" as const, root_calculated: rootB, result: "mismatch" as const, alert_no: 7 };
const block = {
  n: 42, time: at, case_ref: "318/2026", action: "items.received", signed_by: "u-an",
  prev_code: rootB, code: rootA, received: true,
};
const difference = { table: "items", case: "318/2026", key: "M-1", field: "seal_no", what: "changed", right: "S-1001", found: "S-9999" };
const alert = { no: 7, time: at, kind: "mismatch", case_ref: "318/2026", differences: [difference] };
const record = { account: "cms_owner", session: "4711", cause: "A seal number was changed.", restoration: "The row was put back." };
const incident = {
  alert: 7, case_ref: "318/2026", since: at, released: false, differences: [difference],
  record: null as typeof record | null, signatures: [] as { action: string; user_id: string; role: string }[],
};
const entry = {
  source: "main" as const, no: 9, time: at, user_id: "u-an", role: "analyst", ip: "10.0.0.5",
  action: "comment.added", target: "318/2026", result: "refused:not_allowed",
};

describe("Integrity checks (FR-DASH-03)", () => {
  it("shows the history with both roots, the times in IST and the result", () => {
    const out = html(<ChecksView state={state} checks={[bad, check]} />);
    for (const words of ["Integrity checks", atIST, "a3f9…02be", "77c1…9d10", "Mismatch", "Match", "Run check now"]) {
      expect(out).toContain(words);
    }
  });

  it("says when the main server is not answering", () => {
    const off = html(<ChecksView state={{ ...state, connected: false }} checks={[check]} />);
    expect(off).toMatch(/main server (is )?not|cannot reach the main server|main server cannot/i);
    expect(html(<ChecksView state={state} checks={[check]} />)).not.toMatch(/main server (is )?not|cannot reach the main server/i);
  });

  it("has an empty state before the first check", () => {
    const out = html(<ChecksView state={{ ...state, last_check: null, connected: false }} checks={[]} />);
    expect(out).toMatch(/No check|Nothing/);
    expect(out).not.toContain(">Match<");
  });
});

describe("results of the checks (FR-DASH-03)", () => {
  const apart = {
    ...state,
    last_check: { time: at, type: "quick" as const, result: "match" as const },
    last_full: { time: "2026-12-15T08:00:00Z", result: "mismatch" as const },
    last_quick: { time: at, result: "match" as const },
  };

  it("shows the last full check apart from the last comparison", () => {
    for (const out of [html(<ChecksView state={apart} checks={[]} />), html(<LedgerView state={apart} blocks={[block]} />)]) {
      expect(out).toMatch(/Last full check.*?15 Dec 2026 13:30:00.*?Mismatch/);
      expect(out).toMatch(/Last comparison.*?15 Dec 2026 14:30:00.*?Match/);
    }
  });

  it("shows how far the clock of the main server differs", () => {
    const out = html(<ChecksView state={{ ...state, clock: { time: at, difference_ms: -2500 } }} checks={[]} />);
    expect(out).toMatch(/Clock of the main server.*?2\.5 s/);
    expect(html(<ChecksView state={{ ...state, clock: null }} checks={[]} />)).toMatch(/Clock of the main server.*?Not yet reported/);
  });
});

describe("Hash-chained ledger (FR-DASH-03)", () => {
  it("lists the blocks with their codes and says whether every receipt was given", () => {
    const out = html(<LedgerView state={state} blocks={[block]} />);
    for (const words of ["Hash-chained ledger", "42", "318/2026", "u-an", atIST, "a3f9…02be", "77c1…9d10", "Add-only"]) {
      expect(out).toContain(words);
    }
    expect(out).not.toContain("items.received");
    expect(out).not.toMatch(/blockchain/i);
    const held = html(<LedgerView state={{ ...state, blocks_without_receipt: 3 }} blocks={[block]} />);
    expect(held).not.toContain("All received");
    expect(out).toContain("All received");
  });
});

describe("alerts (FR-DASH-03)", () => {
  const kinds = ["mismatch", "no_comparison", "command", "log", "case_check", "late", "audit_log", "clock", "file",
    "held_block", "refused", "restored"];

  it("names each kind in plain words of its own", () => {
    const shown = kinds.map((kind) => html(<AlertsView alerts={[{ ...alert, kind, differences: [] }]} />));
    expect(new Set(shown).size).toBe(kinds.length);
    for (const out of shown) expect(out).not.toMatch(/no_comparison|case_check|audit_log|held_block/);
  });

  it("shows the record that differs, in the Auditor's copy and in the main server's table", () => {
    const out = html(<AlertView alert={alert} />);
    for (const words of ["318/2026", "M-1", "S-1001", "S-9999", "Auditor", "main server", atIST]) expect(out).toContain(words);
    expect(out).toContain("#/incident");
  });

  it("has an empty state", () => {
    expect(html(<AlertsView alerts={[]} />)).toMatch(/No alerts|Nothing/);
  });
});

describe("notices and older alerts (FR-DASH-03)", () => {
  const notice = { id: 3, time: at, account: "superadmin", address: "10.0.0.9", program: "psql", command: "SELECT 1" };

  it("lists the notices of the database with who ran what", () => {
    const out = html(<NoticesView notices={[notice]} />);
    for (const words of ["Database notices", atIST, "superadmin", "10.0.0.9", "psql", "SELECT 1"]) expect(out).toContain(words);
    expect(out).not.toContain("Show older");
    expect(html(<NoticesView notices={[]} />)).toContain("No notices.");
    expect(html(<NoticesView notices={[notice]} onOlder={() => {}} />)).toContain("Show older notices");
  });

  it("offers the alerts before those shown", () => {
    expect(html(<AlertsView alerts={[alert]} onOlder={() => {}} />)).toContain("Show older alerts");
    expect(html(<AlertsView alerts={[alert]} />)).not.toContain("Show older alerts");
  });
});

describe("incident and release (FR-DASH-03)", () => {
  it("does not demand an account or a session when there was none", () => {
    const out = html(<IncidentView incident={incident} />);
    const inputs = out.match(/<input[^>]*name="(account|session)"[^>]*>/g) ?? [];
    expect(inputs).toHaveLength(2);
    for (const input of inputs) expect(input).not.toContain("required");
    const areas = out.match(/<textarea[^>]*>/g) ?? [];
    expect(areas).toHaveLength(2);
    for (const area of areas) expect(area).toContain("required");
    expect(out).toContain("leave empty when there was none");
    const saved = html(<IncidentView incident={{ ...incident, record: { ...record, account: "", session: "" } }} />);
    expect(saved).toMatch(/<dt>Account<\/dt><dd>None<\/dd><dt>Session<\/dt><dd>None<\/dd>/);
  });

  const release = "Sign with DSC and release the hold";

  it("asks for what changed, the cause, the account and the restoration before anything is signed", () => {
    const out = html(<IncidentView incident={incident} />);
    for (const words of ["Cause", "Restor", "Account", "Session", "S-1001", "S-9999"]) expect(out).toContain(words);
    expect(out).toContain("<textarea");
  });

  it("shows the written record, that both signatures are needed and who has signed", () => {
    const out = html(<IncidentView incident={{ ...incident, record, signatures: [{ action: "hold.released", user_id: "u-au", role: "auditor" }] }} />);
    for (const words of [record.cause, record.restoration, "Both are needed", "u-au", "Lab Manager"]) expect(out).toContain(words);
    // The Auditor has signed: it is not asked of him again.
    expect(out).not.toContain(release);
  });

  it("offers the signature while the Auditor has not signed, after the statement is ticked", () => {
    const out = html(<IncidentView incident={{ ...incident, record }} />);
    expect(out).toContain(release);
    expect(out).toContain('type="checkbox"');
    expect(out).toMatch(/<button[^>]*disabled/);
  });

  it("asks for a signature of the second case by name after the first was released", () => {
    const second = { ...difference, case: "9/2026" };
    const out = html(<IncidentView incident={{ ...incident, record, case_ref: "9/2026", differences: [difference, second] }} />);
    expect(out).toContain("Both are needed for case 9/2026");
    expect(out).toContain(release);
    expect(html(<IncidentView incident={{ ...incident, record, case_ref: "" }} />)).toContain("Both are needed for the whole ledger");
  });

  it("offers nothing to sign once released", () => {
    const out = html(<IncidentView incident={{ ...incident, record, released: true }} />);
    expect(out).not.toContain(release);
    expect(out).toContain("released");
  });

  function server(...answers: [status: number, body?: unknown][]) {
    const sent: { method: string; path: string; body: unknown }[] = [];
    vi.stubGlobal("fetch", async (path: string, init: RequestInit) => {
      sent.push({ method: init.method ?? "GET", path, body: init.body ? JSON.parse(init.body as string) : undefined });
      const [status, body] = answers[sent.length - 1] ?? [500];
      return new Response(status === 204 ? null : JSON.stringify(body ?? {}), { status, headers: { "Content-Type": "application/json" } });
    });
    return sent;
  }

  it("takes the content from the server, has the token sign it and sends it back unchanged", async () => {
    const sent = server([200, { content: "Q09OVEVOVA==" }], [204]);
    const outcome = await signIncident(7, "hold.released", signal());
    expect(outcome.ok).toBe(true);
    expect(vi.mocked(sign).mock.calls[0]?.[0]).toEqual(["Q09OVEVOVA=="]);
    expect(sent).toEqual([
      { method: "POST", path: "/api/incidents/7/prepare", body: { action: "hold.released" } },
      { method: "POST", path: "/api/incidents/7/sign", body: { content: "Q09OVEVOVA==", chain: ["CERT"], signature: "SIG" } },
    ]);
  });

  it("asks nothing of the token when the server cannot prepare", async () => {
    server([409]);
    const outcome = await signIncident(7, "hold.released", signal());
    expect(outcome.ok).toBe(false);
    expect(vi.mocked(sign)).not.toHaveBeenCalled();
  });
});

describe("Audit log (FR-DASH-03)", () => {
  it("shows each entry with its user, address, action, result and time in IST, with the filters", () => {
    const out = html(<AuditLogView entries={[entry]} />);
    for (const words of ["Audit log", atIST, "u-an", "10.0.0.5", "318/2026", "Refused", "Role", "Result", "Date", "Read only"]) {
      expect(out).toContain(words);
    }
  });

  it("has an empty state", () => {
    expect(html(<AuditLogView entries={[]} />)).toMatch(/No entries|Nothing/);
  });
});

describe("every page", () => {
  it("loads nothing from outside and claims no more than tamper-evident", () => {
    const out = [
      <ChecksView state={state} checks={[check]} />, <LedgerView state={state} blocks={[block]} />,
      <AlertsView alerts={[alert]} />, <AlertView alert={alert} />, <IncidentView incident={incident} />,
      <AuditLogView entries={[entry]} />,
    ].map(html).join("");
    expect(out).not.toMatch(/(src|href)="(https?:)?\/\//);
    expect(out).not.toMatch(/tamper-?proof/i);
  });
});

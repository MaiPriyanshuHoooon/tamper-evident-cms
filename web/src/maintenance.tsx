// The maintenance window (FR-AUD-10, FR-ADM-06): the strip that the pages of
// both servers show, the Lab Manager's signature on the main server and the
// Auditor's page. The window and its texts are the Auditor server's
// (server/internal/auditor/window.go).
import { t } from "./text";
import { useState } from "react";
import { request, type Role } from "./api";
import { formatDateTime, istLocal } from "./format";
import { AuditorKeysCard } from "./keys";
import { ActionButton, type Outcome } from "./motion";
import type { Screen } from "./pages";
import { ensureSitting, failureText, outcomeUnknown, useLeaveSignal } from "./sign";
import { sign } from "./signer";
import { Banner, Card, Loaded, Note, PageHead, Table } from "./ui";
import { useRefreshed } from "./waiting";

export interface WindowNow {
  what?: string;
  workers?: string;
  versions?: string;
  from: string;
  until: string;
  open: boolean;
  /** Where the pause ended. The window stays until a full check matches. */
  ended?: string;
  /** The text that waits for the Lab Manager is the end of the window, not its start. */
  closing?: boolean;
  signers?: string[];
  /** The text to sign. It is there once the Auditor has signed it. */
  content?: string;
}

const EVERY_MS = 30_000;

function outcomeOfFailure(e: unknown, sent: boolean): Outcome {
  const saved = outcomeUnknown(e, sent) ? t("It is not known whether this was saved. Open the page again.") : t("Nothing was signed.");
  return { ok: false, message: `${saved} ${failureText(e)}` };
}

/** The content goes to the token as the server gave it, and back unchanged. A window has no alert: the number is 0. */
export async function signWindow(content: string, signal: AbortSignal): Promise<Outcome> {
  let sent = false;
  try {
    await ensureSitting(signal);
    const { chain, signatures } = await sign([content], signal);
    sent = true;
    await request("POST", "/api/incidents/0/release", { content, chain, signature: signatures[0] ?? "" });
    return { ok: true, message: t("Signed.") };
  } catch (e) {
    return outcomeOfFailure(e, sent);
  }
}

export type WindowRequest =
  | { end: true }
  | { what: string; workers: string; versions: string; from: string; until: string };

export async function signAtAuditor(body: WindowRequest, signal: AbortSignal): Promise<Outcome> {
  let sent = false;
  try {
    await ensureSitting(signal);
    const { content } = await request<{ content: string }>("POST", "/api/maintenance/prepare", body);
    const { chain, signatures } = await sign([content], signal);
    sent = true;
    await request("POST", "/api/maintenance/sign", { content, chain, signature: signatures[0] ?? "" });
    return { ok: true, message: t("Signed. The Lab Manager signs next, on the main server.") };
  } catch (e) {
    return outcomeOfFailure(e, sent);
  }
}

function title(w: WindowNow): string {
  if (w.ended) return t("Maintenance window has ended. A full check must match before it is closed.");
  if (w.open) return t("Maintenance window is open");
  if ((w.signers?.length ?? 2) < 2) return t("Maintenance window waits for the Lab Manager's signature");
  return t("Maintenance window is announced");
}

type ToSign = WindowNow & { content: string };

/** The window whose text the card shows: the one that waits, or else the one just signed, so that the answer stays. */
export const cardToSign = (w: WindowNow | null, signed: ToSign | undefined): ToSign | undefined =>
  w?.content ? { ...w, content: w.content } : signed;

function LabSignature({ window: w, onSigned, onRefresh }: { window: ToSign; onSigned: () => void; onRefresh?: () => void }) {
  // The text the tick was set for: the strip can put another window in this card (M5 S3).
  const [readFor, setReadFor] = useState("");
  const read = readFor === w.content;
  const leave = useLeaveSignal();
  return (
    <section className="card">
      <div className="card-foot receipt">
        <label className="confirm">
          <input type="checkbox" checked={read} onChange={(e) => setReadFor(e.target.checked ? w.content : "")} />
          {w.closing
            ? t("I agree that the maintenance work is finished and the window is closed now.")
            : t("I agree to this maintenance window. No case action can be saved inside it.")}
        </label>
        <ActionButton
          className="primary"
          icon="usb"
          signs
          once
          disabled={!read}
          resetKey={w.content}
          // Nothing is read again here: the answer stays on the screen until the officer selects "Refresh".
          act={async () => {
            const outcome = await signWindow(w.content, leave());
            if (outcome.ok) onSigned();
            return outcome;
          }}
        >
          {t("Sign with DSC")}
        </ActionButton>
        {onRefresh && <button type="button" className="btn" onClick={onRefresh}>{t("Refresh")}</button>}
      </div>
    </section>
  );
}

export function MaintenanceView({ window: w, role, onChanged }: { window: WindowNow | null; role: Role; onChanged?: () => void }) {
  const [signed, setSigned] = useState<ToSign>();
  const toSign = cardToSign(w, signed);
  if (!w && !toSign) return null;
  return (
    <>
      {w && (
        <Banner icon="server" title={title(w)}>
          {t("From {from} until {until} at the latest (IST).", { from: formatDateTime(w.from), until: formatDateTime(w.until) })}
          {w.workers ? ` ${t("Who works: {names}.", { names: w.workers })}` : ""}
          {w.what ? ` ${t("For: {work}.", { work: w.what })}` : ""}
          {w.versions ? ` ${t("Versions or migrations: {versions}.", { versions: w.versions })}` : ""}
          {w.open ? ` ${t("No case action can be saved until it ends.")}` : ""}
        </Banner>
      )}
      {role === "lab_manager" && toSign && (
        <LabSignature window={toSign} onSigned={() => setSigned(toSign)}
          onRefresh={onChanged && (() => { setSigned(undefined); onChanged(); })} />
      )}
    </>
  );
}

/** Shown on every signed-in page of both servers. */
export function MaintenanceStrip({ role }: { role: Role }) {
  const { load, again, failed } = useRefreshed<{ window: WindowNow | null }>("/api/maintenance", EVERY_MS);
  if (load.state === "loading") return null;
  if (load.state === "error" || failed) {
    return <Note icon="warning">{t("It could not be read whether a maintenance window is announced.")}</Note>;
  }
  return <MaintenanceView window={load.data.window} role={role} onChanged={again} />;
}

export interface WindowRecord {
  what: string;
  workers: string;
  versions: string;
  from: string;
  until: string;
  ended: string | null;
  ended_by: "" | "signature" | "time" | "clock" | "hold";
  matched: string | null;
  signers: string[];
  entries: { time: string; what: string }[];
  /** The commands of the emergency account that the window excused: those of no migration of this release first. */
  commands?: WindowCommand[];
  /** How many of them are not in `commands`. */
  more?: number;
}

export interface WindowCommand {
  time: string;
  command: string;
  /** Byte for byte a migration of this release. */
  migration?: boolean;
  /** A DO block of a command that is not a migration. */
  unreadable?: boolean;
  /** The record does not show all that the command does (window.go). */
  not_full?: boolean;
  /** Kept before the marks were: it is not known what the command is, and `migration` says nothing. */
  not_recorded?: boolean;
  /** The tables and accounts of the main database that the command names. */
  touches?: string[];
}

export const NOT_RECORDED = "Not recorded whether this is a statement of a migration.";

export const NOT_FULL = "Not fully readable: the record does not show all that this command does.";

/** Those that are not fully readable first; else the order of the server. */
export const notFullFirst = (commands: WindowCommand[]) => [...commands].sort((a, b) => Number(!!b.not_full) - Number(!!a.not_full));

const ENDED_BY = { "": "", signature: "both signatures", time: "the planned end", clock: "the clock being put back", hold: "a hold that stood at its start" };

const FIELDS = [
  ["what", "What the work is for", "text", true],
  ["workers", "Who does the work", "text", true],
  ["versions", "Versions or migrations (for an update)", "text", false],
  ["from", "Planned start (IST)", "datetime-local", true],
  ["until", "Planned end (IST), at most 4 hours later", "datetime-local", true],
] as const;

function Commands({ window: w }: { window: WindowRecord }) {
  if (!w.commands?.length) return "–";
  return (
    <>
      {notFullFirst(w.commands).map((c, i) => (
        <div key={i}>
          {formatDateTime(c.time)}: {c.command}
          {c.not_full && <strong> {t(NOT_FULL)}</strong>}
          {c.not_recorded
            ? ` ${t(NOT_RECORDED)}`
            : !c.migration && <strong> {t("Not a statement of a migration of this release.")}</strong>}
          {c.unreadable && ` ${t("A DO block that cannot be read.")}`}
          {!!c.touches?.length && ` ${t("Names: {names}.", { names: c.touches.join(", ") })}`}
        </div>
      ))}
      {!!w.more && <div><strong>{t("{n} more commands not shown", { n: w.more })}</strong></div>}
    </>
  );
}

const MINUTE_MS = 60_000;
/** The window starts in a quarter of an hour, because the Lab Manager signs before the start, and lasts one hour. */
const proposed = (now = Date.now()) => ({
  what: "", workers: "", versions: "",
  from: istLocal(new Date(now + 15 * MINUTE_MS)).slice(0, 16), until: istLocal(new Date(now + 75 * MINUTE_MS)).slice(0, 16),
});

/** A `datetime-local` value is a time in IST. */
const ist = (local: string) => (local ? `${local}:00+05:30` : "");

function NewWindow() {
  const [f, setF] = useState(() => proposed());
  const leave = useLeaveSignal();
  const complete = FIELDS.every(([name, , , required]) => !required || f[name].trim() !== "");
  return (
    <Card title={t("Open a maintenance window")} note={t("The Auditor signs first, then the Lab Manager, before the planned start")}>
      <form className="form" onSubmit={(e) => e.preventDefault()}>
        {FIELDS.map(([name, label, type, required]) => (
          <label key={name} className={required ? "field must" : "field"}>
            <span>{t(label)}</span>
            <input type={type} value={f[name]} required={required} onChange={(e) => setF({ ...f, [name]: e.target.value })} />
          </label>
        ))}
      </form>
      <Note icon="shield">
        {t("Inside the window the main server is not compared with the Auditor's copy. Records, receipts, file checks and the audit log go on. At its end a full check runs, and only a match closes the window.")}
      </Note>
      <ActionButton
        className="primary"
        icon="usb"
        signs
        once
        disabled={!complete}
        resetKey={JSON.stringify(f)}
        act={() => signAtAuditor({ ...f, from: ist(f.from), until: ist(f.until) }, leave())}
      >
        {t("Sign with DSC")}
      </ActionButton>
    </Card>
  );
}

export function MaintenancePageView({ window: w, windows, onChanged }: {
  window: WindowNow | null;
  windows: WindowRecord[];
  onChanged?: () => void;
}) {
  const leave = useLeaveSignal();
  const agreed = !!w && (w.signers?.length ?? 0) >= 2;
  // The end has been signed here: its card stays, with the answer, until "Refresh".
  const [ending, setEnding] = useState(false);
  return (
    <>
      <PageHead title={t("Maintenance window")}>
        {onChanged && <button type="button" className="btn" onClick={() => { setEnding(false); onChanged(); }}>{t("Refresh")}</button>}
      </PageHead>
      <div className="stack">
        {((agreed && !w.ended) || ending) && (
          <Card title={t("End the window")} note={t("Both sign. Without it the window ends at its planned end.")}>
            <ActionButton
              icon="usb"
              signs
              once
              act={async () => {
                const outcome = await signAtAuditor({ end: true }, leave());
                if (outcome.ok) setEnding(true);
                return outcome;
              }}
            >
              {t("Sign the end of the window with DSC")}
            </ActionButton>
          </Card>
        )}
        {w && !agreed && (
          <Note icon="clock">
            {t("A window from {time} is signed by the Auditor and waits for the Lab Manager, on the main server. A new proposal takes its place.", { time: formatDateTime(w.from) })}
          </Note>
        )}
        {!agreed && <NewWindow />}
        <Card title={t("Windows, the newest first")}>
          <Table
            label={t("Maintenance windows")}
            rows={windows}
            rowKey={(r) => r.from}
            empty={t("No maintenance window yet.")}
            columns={[
              { head: t("Planned (IST)"), cell: (r) => <span className="mono">{formatDateTime(r.from)} – {formatDateTime(r.until)}</span> },
              { head: t("Work"), cell: (r) => [r.what, r.versions].filter(Boolean).join(" · ") },
              { head: t("Who works"), cell: (r) => r.workers },
              { head: t("Ended"), cell: (r) => (r.ended ? t("{time} by {cause}", { time: formatDateTime(r.ended), cause: ENDED_BY[r.ended_by] && t(ENDED_BY[r.ended_by]) }) : t("Not ended")) },
              { head: t("Full check matched"), cell: (r) => (r.matched ? formatDateTime(r.matched) : t("Not yet")) },
              { head: t("Kept as entries"), cell: (r) => r.entries.map((e) => `${formatDateTime(e.time)}: ${e.what}`).join("; ") || "–" },
              { head: t("Commands of the emergency account"), cell: (r) => <Commands window={r} /> },
            ]}
          />
        </Card>
      </div>
    </>
  );
}

export const MaintenancePage: Screen = () => {
  const { load, again } = useRefreshed<{ window: WindowNow | null; windows: WindowRecord[] }>("/api/maintenance", EVERY_MS);
  return (
    <>
      <Loaded load={load} retry={again}>
        {(d) => <MaintenancePageView window={d.window} windows={d.windows} onChanged={again} />}
      </Loaded>
      <div className="stack"><AuditorKeysCard /></div>
    </>
  );
};

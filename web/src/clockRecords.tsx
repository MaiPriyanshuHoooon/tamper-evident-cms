// The monthly comparison of the server clock with Indian Standard Time
// (FR-AUD-08). A person reads the time at a source and writes it down here; the
// Auditor signs it (server/internal/auditor/clockrecord.go).
import { useState } from "react";
import { asApiError, request } from "./api";
import { formatDateTime } from "./format";
import { ActionButton, type Outcome } from "./motion";
import type { Screen } from "./pages";
import { ensureSitting, failureText, outcomeUnknown, useLeaveSignal } from "./sign";
import { sign } from "./signer";
import { Banner, Card, Loaded, Note, PageHead, Table } from "./ui";
import { useRefreshed } from "./waiting";

export interface ClockRecord {
  month: string;
  source: string;
  read_at: string;
  server_time: string;
  difference_ms: number;
  by: string;
  time: string;
}

export interface Reading {
  source: string;
  read_at: string;
  server_time: string;
}

const MONTHS = ["January", "February", "March", "April", "May", "June", "July", "August", "September", "October", "November", "December"];

/** `2026-12` as `December 2026`. */
export const monthWords = (month: string) => `${MONTHS[Number(month.slice(5)) - 1] ?? ""} ${month.slice(0, 4)}`;

export const differenceWords = (ms: number) => (ms === 0 ? "None" : `${Math.abs(ms) / 1000} s ${ms > 0 ? "ahead" : "behind"}`);

export function ComparisonReminder({ month }: { month: string }) {
  if (!month) return null;
  return (
    <Banner icon="clock" title={`The server clock has not been compared for ${monthWords(month)}`}>
      Compare it with Indian Standard Time and record it under Time comparison by the 7th. After that an alert is raised.
    </Banner>
  );
}

export async function signComparison(reading: Reading, signal: AbortSignal): Promise<Outcome> {
  let sent = false;
  try {
    await ensureSitting(signal);
    const { content } = await request<{ content: string }>("POST", "/api/clock-records/prepare", reading);
    const { chain, signatures } = await sign([content], signal);
    sent = true;
    await request("POST", "/api/clock-records/sign", { content, chain, signature: signatures[0] ?? "" });
    return { ok: true, message: "Signed and recorded." };
  } catch (e) {
    const saved = outcomeUnknown(e, sent) ? "It is not known whether this was saved. Open the page again." : "Nothing was recorded.";
    return { ok: false, message: `${saved} ${failureText(e)}` };
  }
}

function NewComparison() {
  const [source, setSource] = useState("");
  const [readAt, setReadAt] = useState("");
  const [serverTime, setServerTime] = useState("");
  const [message, setMessage] = useState("");
  const leave = useLeaveSignal();
  const noteServerTime = () =>
    request<{ now: string }>("GET", "/api/clock-records").then(
      (d) => {
        setServerTime(d.now);
        setMessage("");
      },
      (e) => setMessage(asApiError(e).message),
    );
  return (
    <Card title="Record a comparison" note="Once a month">
      <form className="form one" onSubmit={(e) => e.preventDefault()}>
        <label className="field">
          <span>Where the time was read</span>
          <input value={source} maxLength={200} required onChange={(e) => setSource(e.target.value)} />
        </label>
        <label className="field">
          <span>Time read there (IST)</span>
          <input type="datetime-local" step={1} value={readAt} required onChange={(e) => setReadAt(e.target.value)} />
        </label>
        <div className="field">
          <span>Time of the server at that moment: {serverTime ? formatDateTime(serverTime) : "not yet noted"}</span>
          <button type="button" className="btn" onClick={noteServerTime}>Note the server time now</button>
          {message && <p role="status">{message}</p>}
        </div>
      </form>
      <Note icon="shield">A difference of more than 60 seconds raises the alert of the clock.</Note>
      <ActionButton
        className="primary"
        icon="usb"
        signs
        once
        disabled={!source.trim() || !readAt || !serverTime}
        resetKey={`${source} ${readAt} ${serverTime}`}
        // Nothing is read again here: the answer stays on the screen until the person selects "Refresh".
        // A datetime-local value leaves the seconds out when they are zero.
        act={() => signComparison({ source, read_at: `${readAt.length === 16 ? `${readAt}:00` : readAt}+05:30`, server_time: serverTime }, leave())}
      >
        Sign with DSC and record
      </ActionButton>
    </Card>
  );
}

export function ClockRecordsView({ missing, records, onChanged }: { missing: string; records: ClockRecord[]; onChanged?: () => void }) {
  return (
    <>
      <PageHead trail="Oversight › Time comparison" title="Comparison with Indian Standard Time">
        {onChanged && <button type="button" className="btn" onClick={onChanged}>Refresh</button>}
      </PageHead>
      <div className="stack">
        <ComparisonReminder month={missing} />
        <NewComparison />
        <Card title="Comparisons, the newest first">
          <Table
            label="Comparisons of the server clock"
            rows={records}
            rowKey={(r) => `${r.time} ${r.read_at}`}
            alert={(r) => Math.abs(r.difference_ms) > 60_000}
            empty="No comparison has been recorded."
            columns={[
              { head: "Month", cell: (r) => monthWords(r.month) },
              { head: "Source", cell: (r) => r.source },
              { head: "Time read there", cell: (r) => <span className="mono">{formatDateTime(r.read_at)}</span> },
              { head: "Time of the server", cell: (r) => <span className="mono">{formatDateTime(r.server_time)}</span> },
              { head: "Server was", cell: (r) => differenceWords(r.difference_ms) },
              { head: "Signed by", cell: (r) => r.by },
            ]}
          />
        </Card>
      </div>
    </>
  );
}

export const ClockRecordsPage: Screen = () => {
  const { load, again } = useRefreshed<{ missing: string; records: ClockRecord[] }>("/api/clock-records", 30_000);
  return (
    <Loaded load={load} retry={again}>
      {(d) => <ClockRecordsView missing={d.missing} records={d.records} onChanged={again} />}
    </Loaded>
  );
};

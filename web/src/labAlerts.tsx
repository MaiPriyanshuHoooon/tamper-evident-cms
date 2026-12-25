// The Lab Manager's page "Alerts": what is on hold, what differs, and the second
// signature of the release (FR-ALR-01, FR-ALR-04). The Auditor server places
// and ends every hold; the main server passes on what it says.
import { useState } from "react";
import { alertTitle, caseName, DifferenceTable, type Difference } from "./alerts";
import { request } from "./api";
import { formatDateTime } from "./format";
import { Icon } from "./icons";
import { ActionButton, type Outcome } from "./motion";
import type { Screen } from "./pages";
import { ensureSitting, failureText, outcomeUnknown, useLeaveSignal } from "./sign";
import { sign } from "./signer";
import { Card, Loaded, PageHead, Table, useLoad } from "./ui";
import { decode } from "./waiting";

export interface LabIncident {
  alert: number;
  case_ref: string;
  since: string;
  differences: Difference[];
  more_differences?: number;
  /** The release to sign. It is there once the Auditor has signed it. */
  content?: string;
  /** When the hold ended by itself: work goes on and the signatures are missing. */
  ended?: string;
}

export interface LabAlerts {
  alerts: { no: number; time: string; kind: string; case_ref: string; differences: Difference[] }[];
  incidents: LabIncident[];
}

/** The content goes to the token as the server gave it, and back unchanged. */
export async function signRelease(incident: LabIncident, signal: AbortSignal): Promise<Outcome> {
  let sent = false;
  try {
    const content = incident.content ?? "";
    await ensureSitting(signal);
    const { chain, signatures } = await sign([content], signal);
    sent = true;
    await request("POST", `/api/incidents/${incident.alert}/release`, { content, chain, signature: signatures[0] ?? "" });
    const next = incident.ended ? "The incident is closed" : "The hold ends";
    return { ok: true, message: `Signed. ${next} when the block is saved, within a few seconds.` };
  } catch (e) {
    const saved = outcomeUnknown(e, sent) ? "It is not known whether this was saved. Open the page again."
      : incident.ended ? "The signature is still missing." : "The hold stays.";
    return { ok: false, message: `${saved} ${failureText(e)}` };
  }
}

/** The record of the incident, read from the very bytes that the token signs (FR-ALR-04, M5 S7). */
function SignedRecord({ content }: { content: string }) {
  let record: Partial<Record<"account" | "session" | "cause" | "restoration", string>> | undefined;
  try {
    record = decode(content).data as typeof record;
  } catch (e) {
    console.warn("the incident record could not be read", e);
  }
  if (!record?.cause || !record.restoration) {
    return <p className="field-error">The record could not be shown here. Read it in the signing program before you sign.</p>;
  }
  return (
    <dl className="pairs">
      <dt>Account</dt><dd>{record.account || "None"}</dd>
      <dt>Session</dt><dd>{record.session || "None"}</dd>
      <dt>Cause</dt><dd>{record.cause}</dd>
      <dt>Restored</dt><dd>{record.restoration}</dd>
    </dl>
  );
}

function Incident({ incident }: { incident: LabIncident }) {
  const [read, setRead] = useState(false);
  const leave = useLeaveSignal();
  const scope = incident.case_ref ? `Case ${incident.case_ref}` : "Whole ledger";
  return (
    <Card
      title={`Alert ${incident.alert} · ${scope} ${incident.ended ? "· work goes on, signatures missing" : "on hold"}`}
      note={`Since ${formatDateTime(incident.since)}${incident.ended ? `. The hold ended by itself on ${formatDateTime(incident.ended)}` : ""}`}
    >
      <DifferenceTable differences={incident.differences} />
      {incident.more_differences ? (
        <p className="empty">{incident.more_differences} more differences are on the Auditor's pages.</p>
      ) : null}
      {incident.content ? (
        <div className="card-foot receipt">
          <p>The Auditor has written the incident record and signed the release. Your token shows the record before it signs.</p>
          <SignedRecord content={incident.content} />
          <label className="confirm">
            <input type="checkbox" checked={read} onChange={(e) => setRead(e.target.checked)} />
            I agree that the original is restored and that work may continue.
          </label>
          <ActionButton
            className="primary"
            icon="usb"
            signs
            once
            disabled={!read}
            resetKey={incident.content}
            // Nothing is read again here: the answer stays on the screen until the officer selects "Refresh".
            act={() => signRelease(incident, leave())}
          >
            {incident.ended ? "Sign with DSC" : "Sign with DSC and release the hold"}
          </ActionButton>
        </div>
      ) : (
        <p className="empty">
          <Icon name="clock" size={15} /> Waiting for the Auditor to record the cause and sign the release. You sign after
          the Auditor.
        </p>
      )}
    </Card>
  );
}

export function LabAlertsView({ data, onChanged }: { data: LabAlerts; onChanged?: () => void }) {
  return (
    <>
      <PageHead trail="Home › Alerts" title="Alerts">
        {onChanged && <button type="button" className="btn" onClick={onChanged}>Refresh</button>}
      </PageHead>
      <div className="stack">
        {data.incidents.map((i) => (
          <Incident key={`${i.alert} ${i.case_ref}`} incident={i} />
        ))}
        <Card title="Alerts, the newest first">
          <Table
            label="Alerts"
            rows={data.alerts}
            rowKey={(a) => String(a.no)}
            alert={() => true}
            empty="No alerts."
            columns={[
              { head: "Alert", cell: (a) => `Alert ${a.no}` },
              { head: "Time", cell: (a) => <span className="mono">{formatDateTime(a.time)}</span> },
              { head: "What happened", cell: (a) => <span className="status problem"><Icon name="warning" size={16} />{alertTitle(a.kind)}</span> },
              { head: "Case", cell: (a) => <span className="mono">{a.case_ref ? caseName(a.case_ref) : "–"}</span> },
            ]}
          />
        </Card>
      </div>
    </>
  );
}

export const LabAlertsPage: Screen = () => {
  const [load, retry] = useLoad<LabAlerts>("/api/alerts");
  return <Loaded load={load} retry={retry}>{(data) => <LabAlertsView data={data} onChanged={retry} />}</Loaded>;
};

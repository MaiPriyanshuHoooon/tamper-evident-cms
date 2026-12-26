// The Lab Manager's page "Alerts": what is on hold, what differs, and the second
// signature of the release (FR-ALR-01, FR-ALR-04). The Auditor server places
// and ends every hold; the main server passes on what it says.
import { SignedInEnglish, t } from "./i18n";
import { useState } from "react";
import { alertTitle, caseName, DifferenceTable, type Difference } from "./alerts";
import { request } from "./api";
import { formatDateTime } from "./format";
import { Icon } from "./icons";
import { LabKeysView, type LabKeys } from "./keys";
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
  auditor_key?: LabKeys;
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
    return { ok: true, message: incident.ended ? t("Signed. The incident is closed when the block is saved, within a few seconds.") : t("Signed. The hold ends when the block is saved, within a few seconds.") };
  } catch (e) {
    const saved = outcomeUnknown(e, sent) ? t("It is not known whether this was saved. Open the page again.")
      : incident.ended ? t("The signature is still missing.") : t("The hold stays.");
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
    return <p className="field-error">{t("The record could not be shown here. Read it in the signing program before you sign.")}</p>;
  }
  return (
    <>
      <SignedInEnglish />
      <dl className="pairs" lang="en">
      <dt>Account</dt><dd>{record.account || "None"}</dd>
      <dt>Session</dt><dd>{record.session || "None"}</dd>
      <dt>Cause</dt><dd>{record.cause}</dd>
      <dt>Restored</dt><dd>{record.restoration}</dd>
      </dl>
    </>
  );
}

function Incident({ incident }: { incident: LabIncident }) {
  const [read, setRead] = useState(false);
  const leave = useLeaveSignal();
  const scope = incident.case_ref ? t("Case {ref}", { ref: incident.case_ref }) : t("Whole ledger");
  return (
    <Card
      title={t(incident.ended ? "Alert {n} · {scope} · work goes on, signatures missing" : "Alert {n} · {scope} on hold", { n: incident.alert, scope })}
      note={incident.ended
        ? t("Since {since}. The hold ended by itself on {end}", { since: formatDateTime(incident.since), end: formatDateTime(incident.ended) })
        : t("Since {since}", { since: formatDateTime(incident.since) })}
    >
      <DifferenceTable differences={incident.differences} />
      {incident.more_differences ? (
        <p className="empty">{t("{n} more differences are on the Auditor's pages.", { n: incident.more_differences })}</p>
      ) : null}
      {incident.content ? (
        <div className="card-foot receipt">
          <p>{t("The Auditor has written the incident record and signed the release. Your token shows the record before it signs.")}</p>
          <SignedRecord content={incident.content} />
          <label className="confirm">
            <input type="checkbox" checked={read} onChange={(e) => setRead(e.target.checked)} />
            {t("I agree that the original is restored and that work may continue.")}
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
            {incident.ended ? t("Sign with DSC") : t("Sign with DSC and release the hold")}
          </ActionButton>
        </div>
      ) : (
        <p className="empty">
          <Icon name="clock" size={15} /> {" "}{t("Waiting for the Auditor to record the cause and sign the release. You sign after the Auditor.")}
        </p>
      )}
    </Card>
  );
}

export function LabAlertsView({ data, onChanged }: { data: LabAlerts; onChanged?: () => void }) {
  return (
    <>
      <PageHead trail={t("Home › Alerts")} title={t("Alerts")}>
        {onChanged && <button type="button" className="btn" onClick={onChanged}>{t("Refresh")}</button>}
      </PageHead>
      <div className="stack">
        {data.incidents.map((i) => (
          <Incident key={`${i.alert} ${i.case_ref}`} incident={i} />
        ))}
        {data.auditor_key && <LabKeysView data={data.auditor_key} />}
        <Card title={t("Alerts, the newest first")}>
          <Table
            label={t("Alerts")}
            rows={data.alerts}
            rowKey={(a) => String(a.no)}
            alert={() => true}
            empty={t("No alerts.")}
            columns={[
              { head: t("Alert"), cell: (a) => `Alert ${a.no}` },
              { head: t("Time"), cell: (a) => <span className="mono">{formatDateTime(a.time)}</span> },
              { head: t("What happened"), cell: (a) => <span className="status problem"><Icon name="warning" size={16} />{alertTitle(a.kind)}</span> },
              { head: t("Case"), cell: (a) => <span className="mono">{a.case_ref ? caseName(a.case_ref) : "–"}</span> },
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

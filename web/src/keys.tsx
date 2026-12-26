// The Auditor server's signing keys and the change of them (F6.21, ADR-049): the Auditor proposes and signs on
// the Auditor's page "Maintenance", the Lab Manager signs on the main server's page "Alerts". Which key counts for
// which record is read from the signed blocks of the changes (server/internal/ledger/keys.go).
import { useState } from "react";
import { request } from "./api";
import { formatDateTime } from "./format";
import { m, t } from "./i18n";
import { signWindow } from "./maintenance";
import { ActionButton, type Outcome } from "./motion";
import { ensureSitting, failureText, outcomeUnknown, useLeaveSignal } from "./sign";
import { sign } from "./signer";
import { Card, Loaded, Note, Table, useLoad } from "./ui";

export interface KeyRange {
  fingerprint: string;
  from: number;
  until?: number;
  reason?: "planned" | "lost" | "stolen";
  since?: string;
}

export interface KeyChange {
  reason: "planned" | "lost" | "stolen";
  old_fingerprint: string;
  new_fingerprint: string;
  signers: string[];
  /** The text to sign. It is there once the Auditor has signed it. */
  content?: string;
}

const REASONS = { planned: m("Planned change"), lost: m("The old key was lost"), stolen: m("The old key was stolen") };

function KeyTable({ keys }: { keys: KeyRange[] }) {
  return (
    <Table
      label={t("Signing keys of the Auditor server")}
      rows={keys}
      rowKey={(k) => k.fingerprint}
      empty={t("No key.")}
      columns={[
        { head: t("Fingerprint (SHA-256)"), cell: (k) => <span className="mono">{k.fingerprint}</span> },
        { head: t("Records"), cell: (k) => (k.until === undefined ? t("{from} onwards", { from: k.from }) : t("{from} to {until}", { from: k.from, until: k.until })) },
        { head: t("Brought in"), cell: (k) => (k.since && k.reason ? `${formatDateTime(k.since)}: ${t(REASONS[k.reason])}` : t("At installation")) },
      ]}
    />
  );
}

/** The Auditor's signature: prepare for that reason, sign, send. */
export async function proposeKeyChange(reason: KeyChange["reason"], signal: AbortSignal): Promise<Outcome> {
  let sent = false;
  try {
    await ensureSitting(signal);
    const { content } = await request<{ content: string }>("POST", "/api/keys/prepare", { reason });
    const { chain, signatures } = await sign([content], signal);
    sent = true;
    await request("POST", "/api/keys/sign", { content, chain, signature: signatures[0] ?? "" });
    return { ok: true, message: t("Signed. The Lab Manager signs next, on the main server.") };
  } catch (e) {
    const saved = outcomeUnknown(e, sent) ? t("It is not known whether this was saved. Open the page again.") : t("Nothing was signed.");
    return { ok: false, message: `${saved} ${failureText(e)}` };
  }
}

export interface AuditorKeys {
  keys: KeyRange[];
  /** The fingerprint of a new key that the configuration names and no change has brought in. */
  new_key: string;
  old_key_here: boolean;
  /** The newest change was planned and is recorded, and the key it replaced is still in the configuration. */
  old_key_can_go?: boolean;
  change: KeyChange | null;
}

export function AuditorKeysView({ data }: { data: AuditorKeys }) {
  const leave = useLeaveSignal();
  // With the old key here the change is planned; without it, the reason is chosen.
  const [chosen, setChosen] = useState<"lost" | "stolen">("lost");
  const reason = data.old_key_here ? "planned" : chosen;
  return (
    <Card title={t("Signing keys")} note={t("A change is signed by the Auditor, then by the Lab Manager")}>
      <KeyTable keys={data.keys} />
      {!data.old_key_here && (
        <Note icon="warning">
          {t("The key that counts is not on this server. No receipt and no statement is signed until the change to a new key is signed. Records are stored meanwhile.")}
        </Note>
      )}
      {data.old_key_can_go && (
        <Note icon="clock">
          {t("The planned change is recorded. Put the public half of the old key in the configuration in its place, then destroy or seal the old private key.")}
        </Note>
      )}
      {data.new_key && (
        <>
          <p>{t("A new key is ready on this server. Write its fingerprint on the installation paper and check it there before you sign.")}</p>
          <p className="mono">{data.new_key}</p>
          {!data.old_key_here && (
            <label className="field">
              <span>{t("Reason")}</span>
              <select value={chosen} onChange={(e) => setChosen(e.target.value as "lost" | "stolen")}>
                <option value="lost">{t(REASONS.lost)}</option>
                <option value="stolen">{t(REASONS.stolen)}</option>
              </select>
            </label>
          )}
          <ActionButton className="primary" icon="usb" signs once resetKey={reason} act={() => proposeKeyChange(reason, leave())}>
            {t("Sign the change of key with DSC")}
          </ActionButton>
        </>
      )}
      {data.change && (
        <Note icon="clock">
          {data.change.content
            ? t("The change is signed by the Auditor and waits for the Lab Manager, on the main server.")
            : t("The change is signed by both. The main server saves it.")}
        </Note>
      )}
    </Card>
  );
}

export interface LabKeys {
  keys: KeyRange[];
  change: KeyChange | null;
}

export function LabKeysView({ data }: { data: LabKeys }) {
  const [readFor, setReadFor] = useState("");
  const leave = useLeaveSignal();
  const change = data.change;
  const content = change?.content;
  return (
    <Card title={t("Signing keys of the Auditor server")}>
      <KeyTable keys={data.keys} />
      {change && content && (
        <>
          <p><strong>{t(REASONS[change.reason])}</strong></p>
          <p>{t("This is the fingerprint of the new key.")}</p>
          <p className="mono">{change.new_fingerprint}</p>
          <label className="confirm">
            <input type="checkbox" checked={readFor === content} onChange={(e) => setReadFor(e.target.checked ? content : "")} />
            {t("I have compared this fingerprint with the one on the installation paper and agree to the change.")}
          </label>
          <ActionButton
            className="primary"
            icon="usb"
            signs
            once
            disabled={readFor !== content}
            resetKey={content}
            act={() => signWindow(content, leave())}
          >
            {t("Sign with DSC")}
          </ActionButton>
        </>
      )}
    </Card>
  );
}

export function AuditorKeysCard() {
  const [load, retry] = useLoad<AuditorKeys>("/api/keys");
  return <Loaded load={load} retry={retry}>{(data) => <AuditorKeysView data={data} />}</Loaded>;
}

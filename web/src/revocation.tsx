// The lists of cancelled certificates (ui-spec §4.5, FR-SIG-03). A new list comes on removable media: the Super
// Admin brings it and signs, a Lab Manager signs the same record, and only then is the list stored and used.
import { t } from "./text";
import { useState } from "react";
import { commitList, ME_CHANGED, prepareList, type RevocationLists, type Role } from "./api";
import { formatDateTime } from "./format";
import { ActionButton, type Outcome } from "./motion";
import { ensureSitting, failureText, outcomeUnknown, useLeaveSignal } from "./sign";
import { awaitingAuditor } from "./status";
import { sign } from "./signer";
import { certChain } from "./userChange";
import { Card, Loaded, Note, PageHead, useLoad } from "./ui";

type Waiting = RevocationLists["waiting"][number];

const ist = (iso: string) => (iso ? `${formatDateTime(iso)} IST` : "");

/** In pieces: a list can be large. */
function base64(bytes: Uint8Array): string {
  let text = "";
  for (let i = 0; i < bytes.length; i += 0x8000) text += String.fromCharCode(...bytes.subarray(i, i + 0x8000));
  return btoa(text);
}

const numbered = (number?: string) =>
  number ? <>{t("Number")}{" "} <span className="mono">{number}</span></> : t("A list without a number");

/** What the officers sign about the list. */
function signedData(content: string): Record<string, string> {
  const c = JSON.parse(new TextDecoder().decode(Uint8Array.from(atob(content), (x) => x.charCodeAt(0)))) as { data?: Record<string, string> };
  return c.data ?? {};
}

const failed = (e: unknown, sent: boolean): Outcome => {
  const saved = outcomeUnknown(e, sent) ? t("It is not known whether this was saved. Open the page again before you sign.") : t("Nothing was saved.");
  return { ok: false, message: `${saved} ${failureText(e)}` };
};

/** The Super Admin's part: the server judges the list, then he or she signs. */
async function bring(list: string, issuer: string, signal: AbortSignal): Promise<Outcome> {
  let sent = false;
  try {
    await ensureSitting(signal);
    const prepared = await prepareList(list, issuer);
    const { chain, signatures } = await sign([prepared.content], signal);
    sent = true;
    await commitList({ id: prepared.id, chain, signature: signatures[0] ?? "" });
    return { ok: true, message: t("Signed. Tell a Lab Manager to confirm it within 10 minutes. The list is not used until then.") };
  } catch (e) {
    return failed(e, sent);
  }
}

/** The Lab Manager's part: the same bytes are signed, and the list is stored with the record. */
async function confirm(item: Waiting, signal: AbortSignal): Promise<Outcome> {
  let sent = false;
  try {
    await ensureSitting(signal);
    const { chain, signatures } = await sign([item.content], signal);
    sent = true;
    const { block } = await commitList({ id: item.id, chain, signature: signatures[0] ?? "" });
    window.dispatchEvent(new Event(ME_CHANGED)); // the warning of an old list goes
    return { ok: true, message: awaitingAuditor(t("Saved as block {n}. The new list is now in use.", { n: String(block) })) };
  } catch (e) {
    return failed(e, sent);
  }
}

function BringForm() {
  const leave = useLeaveSignal();
  const [list, setList] = useState("");
  const [issuer, setIssuer] = useState("");
  const [problem, setProblem] = useState("");
  const bytesOf = async (file?: File) => new Uint8Array(file ? await file.arrayBuffer() : new ArrayBuffer(0));
  return (
    <Card title={t("Bring in a new list")} note={t("A Lab Manager confirms it")}>
      <div className="form">
        <label className="field must">
          {t("The new list (.crl file) from the removable media")}
          <input type="file" required accept=".crl" onChange={(ev) => void bytesOf(ev.target.files?.[0]).then((b) => setList(base64(b)))} />
        </label>
        <label className="field must">
          {t("Certificate of the authority that signed the list")}
          <input
            type="file"
            required
            accept=".cer,.crt,.der,.pem"
            onChange={(ev) => void bytesOf(ev.target.files?.[0]).then((b) => {
              // One DER certificate after another, the signer of the list first.
              const chain = certChain(b);
              setProblem(b.length && chain.length === 0 ? t("This file is not a certificate.") : "");
              setIssuer(btoa(chain.map((c) => atob(c)).join("")));
            })}
          />
        </label>
      </div>
      {problem && <p className="sub" role="alert">{problem}</p>}
      <Note icon="usb">{t("Your signing program shows what you sign, with the fingerprint of the list.")}</Note>
      <div className="card-foot">
        <ActionButton className="primary" icon="usb" signs once disabled={!list || !issuer} resetKey={`${list.length}:${list.slice(-64)}:${issuer.slice(-64)}`} act={() => bring(list, issuer, leave())}>
          {t("Sign")}
        </ActionButton>
      </div>
    </Card>
  );
}

function ConfirmCard({ item }: { item: Waiting }) {
  const leave = useLeaveSignal();
  const d = signedData(item.content);
  return (
    <Card title={t("Confirm a new list")} note={t("Sign before {time}", { time: ist(item.expires_at) })}>
      <dl className="pairs">
        <dt>{t("Brought by")}</dt><dd>{item.started_by}</dd>
        <dt>{t("Authority")}</dt><dd>{d.issuer}</dd>
        <dt>{t("Number of the list")}</dt><dd className="mono">{d.number ?? t("The list has no number")}</dd>
        <dt>{t("Issued")}</dt><dd className="mono">{ist(d.this_update ?? "")}</dd>
        <dt>{t("Next list due")}</dt><dd className="mono">{ist(d.next_update ?? "")}</dd>
        <dt>{t("Fingerprint of the list (SHA-256)")}</dt><dd className="mono">{d.sha256}</dd>
      </dl>
      <Note>{t("Check the authority, the number and the dates before you sign. If anything is wrong, do not sign.")}</Note>
      <div className="card-foot">
        <ActionButton className="primary" icon="usb" signs once act={() => confirm(item, leave())}>{t("Sign")}</ActionButton>
      </div>
    </Card>
  );
}

export function RevocationListsView({ role, data, onRefresh }: { role: Role; data: RevocationLists; onRefresh?: () => void }) {
  return (
    <>
      <PageHead title={t("Cancelled certificates")}>
        <span>{t("Lists of cancelled DSCs, as the certifying authorities publish them")}</span>
      </PageHead>
      <div className="stack">
        <Card title={t("Lists in use")} action={onRefresh && <button type="button" className="btn" onClick={onRefresh}>{t("Refresh")}</button>}>
          {data.lists.length === 0 && <p className="empty">{t("No list is stored.")}</p>}
          <ul>
            {data.lists.map((l) => (
              <li className="row" key={l.sha256}>
                <span className="grow">
                  {l.issuer} · {l.number ? <>{t("number")}{" "} <span className="mono">{l.number}</span></> : t("no number")}
                  <span className="sub">{t("Issued {issued} · next list due {next}", { issued: ist(l.this_update), next: ist(l.next_update) })}</span>
                  <span className="sub mono">SHA-256 {l.sha256}</span>
                </span>
              </li>
            ))}
          </ul>
        </Card>
        {role === "lab_manager" && data.waiting.map((i) => <ConfirmCard key={i.id} item={i} />)}
        {role === "lab_manager" && data.waiting.length === 0 && (
          <Card title={t("Confirm a new list")}><p className="empty">{t("No list is waiting for your signature.")}</p></Card>
        )}
        {role === "super_admin" && data.waiting.length > 0 && (
          <Card title={t("Waiting for a Lab Manager")}>
            <ul>
              {data.waiting.map((i) => (
                <li className="row" key={i.id}>
                  <span className="grow">
                    {numbered(signedData(i.content).number)} · {t("brought by {name}", { name: i.started_by })}
                    <span className="sub">{t("Sign before {time}. Nothing is stored until then.", { time: ist(i.expires_at) })}</span>
                  </span>
                </li>
              ))}
            </ul>
          </Card>
        )}
        {role === "super_admin" && <BringForm />}
      </div>
    </>
  );
}

export function RevocationListsScreen({ role }: { role: Role }) {
  const [load, retry] = useLoad<RevocationLists>("/api/revocation-lists");
  return <Loaded load={load} retry={retry}>{(d) => <RevocationListsView role={role} data={d} onRefresh={retry} />}</Loaded>;
}

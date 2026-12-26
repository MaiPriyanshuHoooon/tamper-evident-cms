// "Verify a case" (F6.19): the Auditor asks the Auditor server to check one case and sees the result of each part.
// The page holds results only, never evidence (server/internal/auditor/verify.go).
import { m, t } from "../i18n";
import { serverSentence } from "../serverWords";
import { useState, type FormEvent } from "react";
import { DifferenceTable, type Difference } from "../alerts";
import { asApiError, request } from "../api";
import { formatDateTime } from "../format";
import { Icon, type IconName } from "../icons";
import { markSaved } from "../leave";
import type { Screen } from "../pages";
import { Banner, Card, Loaded, PageHead } from "../ui";
import { useRefreshed } from "../waiting";

export interface Verification {
  case: string;
  by: string;
  asked: string;
  finished: string | null;
  failed: boolean;
  parts: { key: string; result: string; time: string | null; notes: string[]; done: number; total: number }[];
  differences: Difference[];
}

const PARTS: Record<string, [name: string, what: string]> = {
  records: [m("Blocks of the case"), m("Chain and codes, in the Auditor's own copy")],
  signatures: [m("Signatures and receipts"), m("Every signature of the case, the receipts here and on the main server")],
  checkpoint: [m("Proof against the last checkpoint"), m("Each block is in the last signed checkpoint")],
  tables: [m("Case tables of the main server"), m("The rows of the case against the blocks")],
  files: [m("Files of the case"), m("Read again from the storage and compared by fingerprint")],
};

const RESULTS: Record<string, [IconName, string]> = {
  waiting: ["clock", m("Waiting")],
  running: ["progress", m("Checking")],
  match: ["check", m("Match")],
  mismatch: ["warning", m("Mismatch")],
  not_checked: ["info", m("Not checked")],
};

/** What the whole check says. "No difference" speaks only of what was checked. */
function summary(c: Verification): string {
  if (!c.finished) return t("The check is running on the Auditor server. You may leave this page and come back.");
  if (c.failed) return t("The check could not be finished. See the log of the Auditor server, then check the case again.");
  if (c.differences.length > 0) return t("A difference was found. See what differs below, and the alerts.");
  return c.parts.some((p) => p.result === "not_checked")
    ? t("No difference was found, but not every part was checked.")
    : t("No difference was found.");
}

export function VerifyView({ check, onStart }: { check: Verification | null; onStart?: () => void }) {
  const [message, setMessage] = useState("");
  const running = !!check && !check.finished;
  const start = (ev: FormEvent<HTMLFormElement>) => {
    ev.preventDefault();
    const form = ev.currentTarget;
    setMessage("");
    request("POST", "/api/verify", { case: String(new FormData(form).get("case")).trim() }).then(
      () => {
        markSaved(form);
        onStart?.();
      },
      (e) => setMessage(asApiError(e).message),
    );
  };
  return (
    <>
      <PageHead trail={t("Oversight › Verify a case")} title={t("Verify a case")}>
        <span>{t("A full check of one case, from the Auditor's own copy. One case at a time.")}</span>
      </PageHead>
      <div className="stack">
        <Card title={t("Case to check")}>
          <form className="find" onSubmit={start}>
            <label>{t("Case reference")}<input name="case" required autoComplete="off" /></label>
            <button className="btn primary" disabled={running}>{t("Check this case")}</button>
            <p className="action-message" role="status">{message}</p>
          </form>
        </Card>
        {!check ? (
          <Card title={t("Result")}><p className="empty">{t("No case has been checked since the Auditor server was started.")}</p></Card>
        ) : (
          <div className="stack">
            {check.failed && <Banner icon="warning" title={t("The check could not be finished")} />}
            <Card title={t("Case {ref}", { ref: check.case })} note={t("Asked {time} by {name}", { time: formatDateTime(check.asked), name: check.by })}>
              <p className="note" role="status">
                <Icon name={check.differences.length > 0 ? "warning" : running ? "progress" : "info"} size={16} />
                <span>{summary(check)}</span>
              </p>
              {check.parts.map((p) => {
                const [name, what] = PARTS[p.key] ?? [p.key, ""];
                const [icon, result] = RESULTS[p.result] ?? RESULTS.not_checked!;
                return (
                  <div className="row" key={p.key}>
                    <span className="grow">
                      <strong>{t(name)}</strong>
                      <span className="sub">{what && t(what)}</span>
                      {p.total > 0 && <span className="sub">{t("{done} of {total} files read", { done: p.done, total: p.total })}</span>}
                      {p.notes.map((n) => <span className="sub" key={n}>{serverSentence(n)}</span>)}
                      {p.time && <span className="sub mono">{formatDateTime(p.time)}</span>}
                    </span>
                    <span className={p.result === "mismatch" ? "status problem" : "status"}>
                      <Icon name={icon} size={16} />{t(result)}
                    </span>
                  </div>
                );
              })}
            </Card>
            {check.differences.length > 0 && (
              <Card title={t("What differs")} action={<a className="btn" href="#/alerts">{t("Alerts and holds")}</a>}>
                <DifferenceTable differences={check.differences} />
              </Card>
            )}
          </div>
        )}
      </div>
    </>
  );
}

/** Read again while the page is open, so that a running check shows how far it is. */
const EVERY_MS = 3_000;

export const VerifyPage: Screen = () => {
  const state = useRefreshed<{ check: Verification | null }>("/api/verify", EVERY_MS);
  return (
    <>
      {state.failed && <p className="sub" role="status">{t("This page could not be read again. What it shows may be out of date.")}</p>}
      <Loaded load={state.load} retry={state.again}>{(d) => <VerifyView check={d.check} onStart={state.again} />}</Loaded>
    </>
  );
};

// A device's lock PIN, password or pattern (FR-ITEM-05, SDS §9): a signed
// reveal, then the value once. It is held only in the state of RevealPin, and
// never put in an address, a store, a log or an error text.
import { t } from "./i18n";
import { useEffect, useState } from "react";
import { flushSync } from "react-dom";
import { prepareAction, revealAction } from "./api";
import { Icon } from "./icons";
import { ActionButton } from "./motion";
import { ensureSitting, failureText, outcomeUnknown, useLeaveSignal } from "./sign";
import { sign } from "./signer";

export const HIDE_AFTER_MS = 60_000;

export type Revealed = { ok: true; secret: string } | { ok: false; message: string };

/** The bytes, sent as standard base64, as text; "" when there are none or they cannot be read. */
function decode(base64: string | null | undefined): string {
  try {
    return new TextDecoder("utf-8", { fatal: true }).decode(Uint8Array.from(atob(base64 ?? ""), (c) => c.charCodeAt(0)));
  } catch {
    return ""; // the caller says that the value could not be read
  }
}

export async function revealPin(caseRef: string, mark: string, signal: AbortSignal): Promise<Revealed> {
  let sent = false;
  try {
    await ensureSitting(signal);
    const prepared = await prepareAction("secret.revealed", caseRef, { items: [mark] });
    const { chain, signatures } = await sign([prepared.content], signal);
    sent = true;
    const answer = await revealAction(prepared.id, chain, signatures[0] ?? "");
    const secret = decode(answer.secret);
    if (secret) return { ok: true, secret };
    return { ok: false, message: t("The reveal was saved as block {n}, but the lock PIN could not be read. Tell your administrator.", { n: answer.block }) };
  } catch (e) {
    const saved = outcomeUnknown(e, sent) ? t("It is not known whether the reveal was saved. Check the custody history before you try again.") : t("Nothing was saved.");
    return { ok: false, message: `${saved} ${failureText(e)}` };
  }
}

/** Hides after 60 seconds, or when the page is left. Returns how to stop waiting for either. */
export function hideAfter(hide: () => void, page: EventTarget = window): () => void {
  // At once: a page that is left may be kept by the browser as it is drawn.
  const now = () => flushSync(hide);
  const timer = setTimeout(hide, HIDE_AFTER_MS);
  const events = ["pagehide", "hashchange"];
  for (const e of events) page.addEventListener(e, now);
  return () => {
    clearTimeout(timer);
    for (const e of events) page.removeEventListener(e, now);
  };
}

export function PinShown({ secret, onHide }: { secret: string; onHide: () => void }) {
  return (
    <div className="row">
      <span className="grow">
        <strong className="secret mono">{secret}</strong>
        <span className="sub">{t("Shown once, for 60 seconds at most.")}</span>
        <span className="sub">{t("A pattern is shown as its dot numbers in the order drawn. The dots are numbered 1 to 9, row by row from the top left.")}</span>
      </span>
      <button type="button" className="btn" onClick={onHide} autoFocus>{t("Hide")}</button>
    </div>
  );
}

/** A held secret that cannot be revealed now. */
export function HeldPin() {
  return (
    <div className="row">
      <span className="grow">
        <strong className="held"><Icon name="lock" size={16} />{t("Held, hidden")}</strong>
        <span className="sub">{t("It can be revealed after you receive the item, until your report is signed, and not while the case is on hold.")}</span>
      </span>
    </div>
  );
}

export function RevealPin({ caseRef, mark }: { caseRef: string; mark: string }) {
  const [secret, setSecret] = useState("");
  const leave = useLeaveSignal();
  useEffect(() => (secret ? hideAfter(() => setSecret("")) : undefined), [secret]);
  if (secret) return <PinShown secret={secret} onHide={() => setSecret("")} />;
  return (
    <div className="row">
      <span className="grow">
        <strong className="held"><Icon name="lock" size={16} />{t("Held, hidden")}</strong>
        <span className="sub">{t("You can reveal it because this item is assigned to you. Each reveal is signed and recorded.")}</span>
      </span>
      <ActionButton
        icon="lock"
        signs
        act={async () => {
          const result = await revealPin(caseRef, mark, leave());
          if (!result.ok) return result;
          setSecret(result.secret);
          return { ok: true, message: "" };
        }}
      >
        {t("Reveal lock PIN · Sign")}
      </ActionButton>
    </div>
  );
}

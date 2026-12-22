// A "Sign" button. The content to be signed is made by the server (prepare);
// the signing program on the officer's computer shows it, signs it and sends it
// back (commit). The PIN is typed only there.
import { useState } from "react";
import { asApiError, prepareAction } from "./api";
import { Icon, type IconName } from "./icons";

export interface Signable {
  action: string;
  case_ref: string;
  data: unknown;
}

// limit: how the page hands a prepared action to the signing program is not
// decided yet (SDS §11, helper ADR). Until it is, say that nothing was signed.
export const NOT_HANDED_OVER = "Nothing is signed yet. This page cannot pass the action to the signing program.";

export async function prepareAll(actions: Signable[]): Promise<string> {
  try {
    for (const a of actions) await prepareAction(a.action, a.case_ref, a.data);
  } catch (e) {
    return `Nothing was signed. ${asApiError(e).message}`;
  }
  return NOT_HANDED_OVER;
}

export function SignButton({ label = "Sign", icon = "usb", actions, disabled, primary = true, wide }: {
  label?: string;
  icon?: IconName;
  actions: Signable[];
  disabled?: boolean;
  primary?: boolean;
  wide?: boolean;
}) {
  const [busy, setBusy] = useState(false);
  const [message, setMessage] = useState("");
  const sign = () => {
    setBusy(true);
    setMessage("");
    prepareAll(actions).then((m) => {
      setMessage(m);
      setBusy(false);
    });
  };
  return (
    <div className={wide ? "sign wide" : "sign"}>
      <button type="button" className={`btn${primary ? " primary" : ""}${wide ? " wide" : ""}`} onClick={sign} disabled={disabled || busy}>
        <Icon name={icon} size={16} />
        {label}
      </button>
      <p className="sign-message" role="status">{message}</p>
    </div>
  );
}

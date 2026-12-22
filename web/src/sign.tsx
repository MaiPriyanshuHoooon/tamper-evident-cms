// A "Sign" button. The content to be signed is made by the server (prepare);
// the signing program on the officer's computer shows it, signs it and sends it
// back (commit). The PIN is typed only there.
import { asApiError, prepareAction } from "./api";
import type { IconName } from "./icons";
import { ActionButton } from "./motion";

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
  return (
    <ActionButton
      className={`${primary ? "primary" : ""}${wide ? " wide" : ""}`}
      icon={icon}
      disabled={disabled}
      resetKey={JSON.stringify(actions)}
      // Preparing is not signing, so this never reports success.
      act={async () => ({ ok: false, message: await prepareAll(actions) })}
    >
      {label}
    </ActionButton>
  );
}

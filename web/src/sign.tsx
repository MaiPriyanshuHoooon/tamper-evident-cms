// Signing: the server makes the content (prepare), the signing program shows
// and signs it, the page sends the signature back (commit). The PIN is typed
// only in the program.
import { useEffect, useRef } from "react";
import { ApiError, asApiError, commitAction, getChallenge, prepareAction, signIn } from "./api";
import type { IconName } from "./icons";
import { ActionButton, type Outcome } from "./motion";
import { endSitting, hasSitting, pair, sign, SignerError } from "./signer";

export interface Signable {
  action: string;
  case_ref: string;
  data: unknown;
}

/** The words to show for a failure of either the server or the signing program. */
export const failureText = (e: unknown) => (e instanceof SignerError || e instanceof ApiError ? e.message : asApiError(e).message);

/** After a reload the bearer is gone: pair again, with a fresh challenge. */
export async function ensureSitting(signal: AbortSignal) {
  if (!hasSitting()) await pair((await getChallenge()).challenge, signal);
}

/** `ok` only when the server has saved every block. */
export async function signActions(actions: Signable[], signal: AbortSignal): Promise<Outcome> {
  const blocks: number[] = [];
  try {
    await ensureSitting(signal);
    const prepared = [];
    for (const a of actions) prepared.push(await prepareAction(a.action, a.case_ref, a.data));
    const { chain, signatures } = await sign(prepared.map((p) => p.content), signal);
    for (const [i, p] of prepared.entries()) blocks.push((await commitAction(p.id, chain, signatures[i] ?? "")).block);
  } catch (e) {
    const saved = blocks.length ? `Saved: block ${blocks.join(", ")}. The rest was not saved.` : "Nothing was saved.";
    return { ok: false, message: `${saved} ${failureText(e)}` };
  }
  return { ok: true, message: `Signed and saved as block ${blocks.join(", ")}.` };
}

export async function signInWithToken(
  c: { userId: string; password: string; otp: string },
  signal: AbortSignal,
  onPaired: () => void,
) {
  const { id, challenge } = await getChallenge();
  const { chain, signature } = await pair(challenge, signal);
  onPaired();
  try {
    await signIn({ id, user_id: c.userId, password: c.password, otp: c.otp, chain, signature });
  } catch (e) {
    // Not signed in, so lock the token again.
    try {
      await endSitting();
    } catch (end) {
      throw new SignerError("failed", `${failureText(e)} ${failureText(end)} Remove your DSC token.`);
    }
    throw e;
  }
}

/** A signal that fires when the officer leaves the page or screen, so that polling stops. */
export function useLeaveSignal(): () => AbortSignal {
  const controller = useRef(new AbortController());
  useEffect(() => {
    if (controller.current.signal.aborted) controller.current = new AbortController();
    return () => controller.current.abort();
  }, []);
  return () => controller.current.signal;
}

export function SignButton({ label = "Sign", icon = "usb", actions, disabled, primary = true, wide }: {
  label?: string;
  icon?: IconName;
  actions: Signable[];
  disabled?: boolean;
  primary?: boolean;
  wide?: boolean;
}) {
  const leave = useLeaveSignal();
  return (
    <ActionButton
      className={`${primary ? "primary" : ""}${wide ? " wide" : ""}`}
      icon={icon}
      disabled={disabled}
      resetKey={JSON.stringify(actions)}
      once
      act={() => signActions(actions, leave())}
    >
      {label}
    </ActionButton>
  );
}

// Signing: the server makes the content (prepare), the signing program shows
// and signs it, the page sends the signature back (commit). The PIN is typed
// only in the program.
import { useEffect, useRef } from "react";
import { ApiError, asApiError, commitActions, getChallenge, prepareAction, signIn, type Signer } from "./api";
import { formatDateTime } from "./format";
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

/** True when the request may have been saved: it was sent, and no clear refusal came back. */
export const outcomeUnknown = (e: unknown, sent: boolean) =>
  sent && !(e instanceof ApiError && ["rejected", "refused", "signed_out", "not_found"].includes(e.kind));

/** What an officer reads after a signature that is not the last one. */
export function waitingWords(w: { expires_at: string; signers: Signer[] }) {
  const next = w.signers.find((s) => !s.signed)?.name ?? "the next officer";
  return `Signed. Waiting for ${next}. Nothing is saved until then. Tell ${next}: the signature is needed before ${formatDateTime(w.expires_at)} IST.`;
}

/** `ok` only when the server has saved every block, or has kept a signature that is not the last one. One request, so all are saved or none (D-19). */
export async function signActions(actions: Signable[], signal: AbortSignal): Promise<Outcome> {
  let sent = false;
  try {
    await ensureSitting(signal);
    const prepared = [];
    for (const a of actions) prepared.push(await prepareAction(a.action, a.case_ref, a.data));
    const { chain, signatures } = await sign(prepared.map((p) => p.content), signal);
    if (signatures.length !== prepared.length) throw new SignerError("failed", "The signing program did not sign every item.");
    sent = true;
    const { blocks, waiting } = await commitActions(prepared.map((p, i) => ({ id: p.id, chain, signature: signatures[i] ?? "" })));
    if (waiting) return { ok: true, message: waitingWords(waiting) };
    if (blocks.length !== prepared.length) throw new ApiError("server", "The server's answer was not complete.");
    return { ok: true, message: `Signed and saved as block ${blocks.map((b) => b.block).join(", ")}.` };
  } catch (e) {
    const saved = outcomeUnknown(e, sent) ? "It is not known whether this was saved. Check the custody history before you sign again." : "Nothing was saved.";
    return { ok: false, message: `${saved} ${failureText(e)}` };
  }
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

export function SignButton({ actions, disabled, wide }: {
  actions: Signable[];
  disabled?: boolean;
  wide?: boolean;
}) {
  const leave = useLeaveSignal();
  return (
    <ActionButton
      className={wide ? "primary wide" : "primary"}
      icon="usb"
      disabled={disabled}
      resetKey={JSON.stringify(actions)}
      once
      act={() => signActions(actions, leave())}
    >
      Sign
    </ActionButton>
  );
}

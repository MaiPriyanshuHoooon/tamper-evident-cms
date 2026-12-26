// Signing: the server makes the content (prepare), the signing program shows
// and signs it, the page sends the signature back (commit). The PIN is typed
// only in the program.
import { m, t } from "./i18n";
import { useEffect, useRef } from "react";
import { ApiError, asApiError, commitActions, getChallenge, getMe, prepareAction, reportBytes, request, setCsrfToken, signIn, signOut, type SignedDraft, type Signer } from "./api";
import { formatDateTime } from "./format";
import { ActionButton, type Outcome } from "./motion";
import { awaitingAuditor } from "./status";
import { abandon, askReport, endSitting, hasSitting, pair, reportState, sendReport, sign, SignerError, type ReportState } from "./signer";

export interface Signable {
  action: string;
  case_ref: string;
  data: unknown;
  /** Only of a registration. */
  draft?: SignedDraft;
}

/** The words to show for a failure of either the server or the signing program. */
export const failureText = (e: unknown) => (e instanceof SignerError || e instanceof ApiError ? e.message : asApiError(e).message);

/** The words for a step without a sign-in that failed. The officer may have stopped it while the program waited. */
export const stepFailure = (e: unknown) =>
  e instanceof SignerError && e.kind === "stopped"
    ? t("Stopped. Nothing was saved. Close the signing program's window if it is still open.")
    : failureText(e);

/** Ends the signing sitting. Returns a warning if the token may still be unlocked. */
export async function lockToken(): Promise<string> {
  try {
    await endSitting();
    return "";
  } catch (e) {
    return `${failureText(e)} ${t("Remove your DSC token.")}`;
  }
}

/**
 * The token proves who is there during installation and account set-up, before anybody has a session. The
 * server's challenge for this is its own, not the one of sign-in.
 */
export async function pairForSetup(signal: AbortSignal) {
  const { id, challenge } = await request<{ id: string; challenge: string }>("POST", "/api/setup/challenge");
  return { id, ...(await pair(challenge, signal)) };
}

/** After a reload the bearer is gone: pair again, with a fresh challenge. */
export async function ensureSitting(signal: AbortSignal) {
  if (!hasSitting()) await pair((await getChallenge()).challenge, signal);
}

/** True when the request may have been saved: it was sent, and no clear refusal came back. */
export const outcomeUnknown = (e: unknown, sent: boolean) =>
  sent && !(e instanceof ApiError && ["rejected", "refused", "signed_out", "not_found"].includes(e.kind));

/** What an officer reads after a signature that is not the last one. */
export function waitingWords(w: { expires_at: string; signers: Signer[] }) {
  const next = w.signers.find((s) => !s.signed)?.name ?? t("the next officer");
  return t("Signed. Waiting for {next}. Nothing is saved until then. Tell {next}: the signature is needed before {time} IST.", { next, time: formatDateTime(w.expires_at) });
}

/** Why the signing program took no report. None of these leaves a file behind. */
const REFUSED: Record<string, string> = {
  no_auditor: m("The Auditor server cannot be reached. Nothing was saved. Try again later."),
  bad_answer: m("The answer of the Auditor server could not be trusted. Nothing was saved. Tell the Auditor."),
  held: m("The case is on hold. Nothing was saved."),
  not_yours: m("This is not your case on the Auditor server, or your certificate is not accepted there. Nothing was saved."),
  not_released: m("The report of this case is not released. Nothing was saved."),
  mismatch: m("A report that reached this computer differs from the released one. It was not saved. The signing program's window says whether the Auditor was told."),
};

function refusal(answer: ReportState): Outcome {
  if (answer.state === "cancelled") return { ok: false, message: t("You cancelled in the signing program. Nothing was saved.") };
  return { ok: false, message: (answer.reason && REFUSED[answer.reason] && t(REFUSED[answer.reason]!)) || t("The signing program refused. Nothing was saved.") };
}

/**
 * Step 10 (FR-AUD-12): the signing program asks the Auditor server what was released, this page carries each
 * report from the server to the program, and the program saves them only when every one matches. Then the
 * download is recorded as a session action with the program's fingerprints, without a signature.
 */
export async function downloadReport(caseRef: string, signal: AbortSignal): Promise<Outcome> {
  // What is known about the disk when something fails.
  let sentAll = false;
  let saved = false;
  let committed = false;
  let asked = "";
  try {
    await ensureSitting(signal);
    const { path, answer } = await askReport(caseRef, signal);
    asked = path;
    if (answer.state !== "ready" && answer.state !== "done") return refusal(answer);
    const files = answer.files ?? [];
    try {
      for (const [i, f] of files.entries()) {
        const bytes = await reportBytes(caseRef, f.mark, signal);
        sentAll = i === files.length - 1;
        await sendReport(path, f.mark, bytes, signal);
      }
    } catch (e) {
      // The program says why it refused the bytes.
      if (!(e instanceof SignerError && e.kind === "refused")) throw e;
      return refusal(await reportState(path, signal));
    }
    const end = await reportState(path, signal);
    if (end.state !== "done") return refusal(end);
    saved = true;
    const items = [
      ...(end.files ?? []).map((f) => ({ mark: f.mark, report: { alg: "SHA-256", sha256: f.sha256 } })),
      ...(end.not_examined ?? []).map((mark) => ({ mark, not_examined: true })),
    ];
    const { id } = await prepareAction("report.downloaded", caseRef, { items });
    committed = true;
    // A session action: the sign-in stands for the officer, so nothing is signed.
    await request("POST", "/api/actions/commit", { actions: [{ id }] });
    return { ok: true, message: t("The report was checked with the Auditor server and saved on this computer. The download is recorded.") };
  } catch (e) {
    // Nothing more will be sent, so the program's window must not go on waiting for files.
    if (asked) abandon(asked);
    const known = saved
      ? outcomeUnknown(e, committed)
        ? t("The report is saved on this computer, but it is not known whether the download was recorded. Check the custody history.")
        : t("The report is saved on this computer, but the download was not recorded. Try the download again.")
      : sentAll
        ? t("The download did not finish. The signing program's window says whether the report was saved.")
        : t("Nothing was saved.");
    return { ok: false, message: `${known} ${failureText(e)}` };
  }
}

/** `ok` only when the server has saved every block, or has kept a signature that is not the last one. One request, so all are saved or none (D-19). */
export async function signActions(actions: Signable[], signal: AbortSignal): Promise<Outcome> {
  let sent = false;
  try {
    await ensureSitting(signal);
    const prepared = [];
    for (const a of actions) prepared.push(await prepareAction(a.action, a.case_ref, a.data));
    const { chain, signatures } = await sign(prepared.map((p) => p.content), signal);
    if (signatures.length !== prepared.length) throw new SignerError("failed", t("The signing program did not sign every item."));
    sent = true;
    const { blocks, waiting, other_drafts } = await commitActions(
      prepared.map((p, i) => ({ id: p.id, chain, signature: signatures[i] ?? "" })), actions[0]?.draft);
    if (waiting) return { ok: true, message: waitingWords(waiting) };
    if (blocks.length !== prepared.length) throw new ApiError("server", t("The server's answer was not complete."));
    const left = other_drafts ? ` ${t("You have another saved draft of this case. It was not signed and is kept: see My cases.")}` : "";
    return { ok: true, message: `${awaitingAuditor(t("Saved as block {n}.", { n: blocks.map((b) => b.block).join(", ") }))}${left}` };
  } catch (e) {
    const saved = outcomeUnknown(e, sent) ? t("It is not known whether this was saved. Check the custody history before you sign again.") : t("Nothing was saved.");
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
  // Cancelled while the server checks: the token is locked at once.
  let locked: Promise<string> | undefined;
  const cancel = () => (locked = lockToken());
  signal.addEventListener("abort", cancel, { once: true });
  try {
    await signIn({ id, user_id: c.userId, password: c.password, otp: c.otp, chain, signature });
    if (signal.aborted) {
      // The server has opened a session all the same: end it. The new session has its own token against forgery.
      setCsrfToken((await getMe()).csrf_token ?? "");
      await signOut();
      setCsrfToken("");
    }
  } catch (e) {
    // Not signed in, so lock the token again.
    if (!signal.aborted) {
      try {
        await endSitting();
      } catch (end) {
        throw new SignerError("failed", `${failureText(e)} ${failureText(end)} ${t("Remove your DSC token.")}`);
      }
      throw e;
    }
    // A refusal after the cancel says nothing; a failed sign-out of an opened session does.
    if (!(e instanceof ApiError && ["signed_out", "refused", "rejected"].includes(e.kind))) throw e;
  } finally {
    signal.removeEventListener("abort", cancel);
  }
  if (!signal.aborted) return;
  const warning = await locked;
  if (warning) throw new SignerError("failed", warning);
  throw new SignerError("stopped", t("Stopped."));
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

export function SignButton({ actions, disabled, wide, onDone }: {
  onDone?: (message: string) => void;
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
      signs
      onDone={onDone}
      act={() => signActions(actions, leave())}
    >
      {t("Sign")}
    </ActionButton>
  );
}

// Files are chosen in the browser's own window, and the page makes their fingerprint (ADR-063). The server makes it
// again of every file it receives.
import { t } from "./text";
import { useRef, useState, type ChangeEvent } from "react";
import { ApiError, request, uploadFile } from "./api";
import { Icon } from "./icons";
import { markTyped } from "./leave";
import { parseHash } from "./nav";
import type { Attached } from "./intakeData";
import { fingerprint } from "./sha256";
import { failureText, useLeaveSignal } from "./sign";
import { DROP, held, PART_SIZE, uploadInParts, type OnProgress, type Progress } from "./upload";

// The question to the server makes the sign-in's idle time count from this choice: reading a large file takes long
// and asks the server nothing.
async function read(file: File, signal: AbortSignal, onProgress?: OnProgress): Promise<Attached> {
  await request("GET", "/api/me");
  try {
    return { name: file.name, size: file.size, sha256: await fingerprint(file, signal, onProgress) };
  } catch (e) {
    if (signal.aborted) throw e;
    throw new ApiError("rejected", t("The file could not be read. It may have been changed, moved or removed. Choose it again."));
  }
}

export type Read = typeof read;

export async function attachFile(file: File, signal: AbortSignal, onProgress?: OnProgress): Promise<Attached> {
  const picked = await read(file, signal, onProgress);
  const bytes = file.slice(0, file.size, "application/octet-stream"); // the server looks at the content, not at a name
  // The case or draft of the page; a case that is not saved yet has none.
  const stored = bytes.size > PART_SIZE
    ? await uploadInParts(parseHash(globalThis.location?.hash ?? "").ref ?? "", picked.name, bytes, picked.sha256, signal, onProgress)
    : await uploadFile(picked.name, await held(bytes), picked.sha256);
  if (stored.sha256 !== picked.sha256) {
    throw new ApiError("rejected", t("The server's fingerprint differs from the one on this computer. The file was not attached."));
  }
  return picked;
}

/** The fingerprint of a file that is not sent to the server: a forensic image, or the officer's copy of an uploaded file. */
export const readFingerprint = read;

export const fileSize = (bytes: number) =>
  bytes < 1024 ? t("{n} bytes", { n: bytes })
  : bytes < 1024 ** 2 ? `${(bytes / 1024).toFixed(1)} KB`
  : bytes < 1024 ** 3 ? `${(bytes / 1024 ** 2).toFixed(1)} MB`
  : `${(bytes / 1024 ** 3).toFixed(1)} GB`;

/** Takes a picked file out of the form again, before anything is signed. */
export function RemoveFile({ name, onRemove }: { name: string; onRemove: () => void }) {
  return (
    <button type="button" className="link" aria-label={t("Remove {name}", { name })} onClick={onRemove}>
      {t("Remove")}
    </button>
  );
}

/** What stands beside the button while a file is read and sent. */
export const readingWords = (p: Progress | null) =>
  !p ? t("Reading the file.")
  : p.waiting ? t("Waiting for the connection. {read} of {of} sent. It goes on by itself.", { read: fileSize(p.read), of: fileSize(p.of) })
  : p.sending && p.read >= p.of ? t("Sent. The server is checking the file.")
  : t(p.sending ? "Sending the file: {read} of {of}." : "Reading the file: {read} of {of}.", { read: fileSize(p.read), of: fileSize(p.of) });

/** `text` is the short visible word; `label` still names the button for screen readers. */
export function PickFile({ label, text, read = attachFile, onPicked }: {
  label: string;
  text?: string;
  /** How the picked file is taken: uploaded, or only read for its fingerprint. */
  read?: Read;
  onPicked: (f: Attached) => void;
}) {
  const leave = useLeaveSignal();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [progress, setProgress] = useState<Progress | null>(null);
  const stop = useRef<AbortController>(null);
  const input = useRef<HTMLInputElement>(null);
  const pick = (ev: ChangeEvent<HTMLInputElement>) => {
    ev.stopPropagation(); // the form is changed only when the file is attached
    const box = ev.currentTarget;
    const file = box.files?.[0];
    if (!file) return;
    box.value = ""; // so that the same file can be chosen again
    setBusy(true);
    setError("");
    setProgress(null);
    const controller = new AbortController();
    stop.current = controller;
    const left = leave();
    left.addEventListener("abort", () => controller.abort(), { once: true });
    read(file, controller.signal, setProgress).then(
      (f) => {
        // The form that asked for the file is gone, so the file is not put anywhere.
        if (left.aborted) return;
        setBusy(false);
        // An attached file is lost like typed text when the page is left.
        markTyped(box);
        onPicked(f);
      },
      (e) => {
        // Left the screen: nothing to show. Cancelled on the page: the button works again.
        if (left.aborted) return;
        setBusy(false);
        // A stop while the file is sent says what became of the half-sent file.
        setError(controller.signal.aborted && !(e instanceof ApiError) ? t("Stopped. No file was taken.") : failureText(e));
      },
    );
  };
  // Only a large file says how far it is. Of a small one the words are for screen readers, so that the page does not move.
  const long = !!progress && progress.of > PART_SIZE;
  return (
    <span className="pick">
      <button type="button" className="btn" onClick={() => input.current?.click()} disabled={busy} aria-label={text ? label : undefined}>
        <Icon name="upload" size={16} />
        {text ?? label}
      </button>
      <input ref={input} type="file" hidden onChange={pick} />
      <span className={busy && !long ? "sr-only" : "action-message"} role="status">{busy ? readingWords(progress) : error}</span>
      {busy && long && (
        <>
          <progress value={progress.read} max={progress.of || 1} aria-label={progress.sending ? t("Sending the file") : t("Reading the file")} />
          <button type="button" className="btn" onClick={() => stop.current?.abort(DROP)}>{progress.sending ? t("Stop sending") : t("Cancel reading")}</button>
        </>
      )}
    </span>
  );
}

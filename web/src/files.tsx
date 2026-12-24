// Files are picked in the signing program's own window (never a file input on
// the page), so that it fingerprints what the officer chose.
import { useRef, useState, type MouseEvent } from "react";
import { ApiError, request, uploadFile } from "./api";
import { Icon } from "./icons";
import { markTyped } from "./leave";
import type { Attached } from "./intakeData";
import { ensureSitting, failureText, useLeaveSignal } from "./sign";
import { fileBytes, pickFile, type OnProgress, type Progress } from "./signer";

/**
 * Opens the pick in the signing program. The question to the server first makes the sign-in's idle time count
 * from this click: reading a large file takes long and asks the server nothing.
 */
async function pickInProgram(signal: AbortSignal, onProgress?: OnProgress) {
  await ensureSitting(signal);
  await request("GET", "/api/me");
  return pickFile(signal, onProgress);
}

export async function attachFile(signal: AbortSignal, onProgress?: OnProgress): Promise<Attached> {
  const picked = await pickInProgram(signal, onProgress);
  const stored = await uploadFile(picked.name, await fileBytes(picked, signal), picked.sha256);
  if (stored.sha256 !== picked.sha256) {
    throw new ApiError("rejected", "The server's fingerprint differs from the one on this computer. The file was not attached.");
  }
  return { name: picked.name, size: picked.size, sha256: picked.sha256 };
}

/** The fingerprint of a file that is not sent to the server: a forensic image, or the officer's copy of an uploaded file. */
export async function readFingerprint(signal: AbortSignal, onProgress?: OnProgress): Promise<Attached> {
  const { name, size, sha256 } = await pickInProgram(signal, onProgress);
  return { name, size, sha256 };
}

export const fileSize = (bytes: number) =>
  bytes < 1024 ? `${bytes} bytes`
  : bytes < 1024 ** 2 ? `${(bytes / 1024).toFixed(1)} KB`
  : bytes < 1024 ** 3 ? `${(bytes / 1024 ** 2).toFixed(1)} MB`
  : `${(bytes / 1024 ** 3).toFixed(1)} GB`;

/** Takes a picked file out of the form again, before anything is signed. */
export function RemoveFile({ name, onRemove }: { name: string; onRemove: () => void }) {
  return (
    <button type="button" className="link" aria-label={`Remove ${name}`} onClick={onRemove}>
      Remove
    </button>
  );
}

/** What stands beside the button while a file is picked and read. */
export const readingWords = (p: Progress | null) =>
  p ? `Reading the file: ${fileSize(p.read)} of ${fileSize(p.of)}.` : "Pick the file in the signing program's window.";

/** `text` is the short visible word; `label` still names the button for screen readers. */
export function PickFile({ label, text, read = attachFile, onPicked }: {
  label: string;
  text?: string;
  /** How the picked file is taken: uploaded, or only read for its fingerprint. */
  read?: (signal: AbortSignal, onProgress?: OnProgress) => Promise<Attached>;
  onPicked: (f: Attached) => void;
}) {
  const leave = useLeaveSignal();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [progress, setProgress] = useState<Progress | null>(null);
  const stop = useRef<AbortController>(null);
  const pick = (ev: MouseEvent<HTMLButtonElement>) => {
    const button = ev.currentTarget;
    setBusy(true);
    setError("");
    setProgress(null);
    const controller = new AbortController();
    stop.current = controller;
    const left = leave();
    left.addEventListener("abort", () => controller.abort(), { once: true });
    read(controller.signal, setProgress).then(
      (f) => {
        // The form that asked for the file is gone, so the file is not put anywhere.
        if (left.aborted) return;
        setBusy(false);
        // An attached file is lost like typed text when the page is left.
        markTyped(button);
        onPicked(f);
      },
      (e) => {
        // Left the screen: nothing to show. Cancelled on the page: the button works again.
        if (left.aborted) return;
        setBusy(false);
        setError(controller.signal.aborted ? "Stopped. No file was taken." : failureText(e));
      },
    );
  };
  return (
    <span className="pick">
      <button type="button" className="btn" onClick={pick} disabled={busy} aria-label={text ? label : undefined}>
        <Icon name="upload" size={16} />
        {text ?? label}
      </button>
      <span className="action-message" role="status">{busy ? readingWords(progress) : error}</span>
      {busy && progress && (
        <>
          <progress value={progress.read} max={progress.of || 1} aria-label="Reading the file" />
          <button type="button" className="btn" onClick={() => stop.current?.abort()}>Cancel reading</button>
        </>
      )}
    </span>
  );
}

// Files are picked in the signing program's own window (never a file input on
// the page), so that it fingerprints what the officer chose.
import { useState } from "react";
import { ApiError, uploadFile } from "./api";
import { Icon } from "./icons";
import type { Attached } from "./intakeData";
import { ensureSitting, failureText, useLeaveSignal } from "./sign";
import { fileBytes, pickFile, SignerError } from "./signer";

export async function attachFile(signal: AbortSignal): Promise<Attached> {
  await ensureSitting(signal);
  const picked = await pickFile(signal);
  const stored = await uploadFile(picked.name, await fileBytes(picked, signal), picked.sha256);
  if (stored.sha256 !== picked.sha256) {
    throw new ApiError("rejected", "The server's fingerprint differs from the one on this computer. The file was not attached.");
  }
  return { name: picked.name, size: picked.size, sha256: picked.sha256 };
}

/** The fingerprint of a file that is not sent to the server: a forensic image, or the officer's copy of an uploaded file. */
export async function readFingerprint(signal: AbortSignal): Promise<Attached> {
  await ensureSitting(signal);
  const { name, size, sha256 } = await pickFile(signal);
  return { name, size, sha256 };
}

export const fileSize = (bytes: number) =>
  bytes < 1024 ? `${bytes} bytes` : bytes < 1024 ** 2 ? `${(bytes / 1024).toFixed(1)} KB` : `${(bytes / 1024 ** 2).toFixed(1)} MB`;

/** `text` is the short visible word; `label` still names the button for screen readers. */
export function PickFile({ label, text, read = attachFile, onPicked }: {
  label: string;
  text?: string;
  /** How the picked file is taken: uploaded, or only read for its fingerprint. */
  read?: (signal: AbortSignal) => Promise<Attached>;
  onPicked: (f: Attached) => void;
}) {
  const leave = useLeaveSignal();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const pick = () => {
    setBusy(true);
    setError("");
    read(leave()).then(
      (f) => {
        setBusy(false);
        onPicked(f);
      },
      (e) => {
        if (e instanceof SignerError && e.kind === "stopped") return;
        setBusy(false);
        setError(failureText(e));
      },
    );
  };
  return (
    <span className="pick">
      <button type="button" className="btn" onClick={pick} disabled={busy} aria-label={text ? label : undefined}>
        <Icon name="upload" size={16} />
        {text ?? label}
      </button>
      <span className="action-message" role="status">{busy ? "Pick the file in the signing program's window." : error}</span>
    </span>
  );
}

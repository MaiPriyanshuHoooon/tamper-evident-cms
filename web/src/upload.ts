// A large file goes up in parts (F5.20, ADR-050). When the connection breaks, the page waits and goes on by itself.
// After the page is loaded again, picking the same file goes on too: the server says what it already has. The
// officer's Stop drops the half-sent file.
import { t } from "./text";
import { ApiError, finishUpload, sendUploadPart, startUpload, stopUpload } from "./api";

/** How far the page is with reading a file, or with sending it, in bytes. */
export interface Progress {
  read: number;
  of: number;
  /** The file is being sent to the server, not read. */
  sending?: boolean;
  /** Sending waits for the connection and goes on by itself. */
  waiting?: boolean;
}
export type OnProgress = (p: Progress) => void;

/** A file of this size or less is sent in one request. It is the size of one part (server/internal/partial). */
export const PART_SIZE = 8 << 20;

// How long one part, and the last step, may take before the connection is taken to be dead.
const PART_MS = 5 * 60 * 1000;
const FINISH_MS = 60 * 60 * 1000;
// A fault of the server with no words of its own is tried this often: a restart is over long before.
const FAULTS = 20;

/** The reason of the signal when the officer presses Stop. Any other end leaves the half-sent file to go on with. */
export const DROP = "drop";

const stopped = () => new ApiError("rejected", t("Stopped. No file was taken. Pick the same file again to go on."));

/** The bytes themselves, out of the file on the disk. A file that is gone or changed is then not taken for a lost connection. */
export async function held(piece: Blob): Promise<Blob> {
  try {
    return new Blob([await piece.arrayBuffer()], { type: piece.type });
  } catch {
    throw new ApiError("rejected", t("The file could not be read. It may have been changed, moved or removed. Choose it again."));
  }
}

function pause(ms: number, signal: AbortSignal): Promise<void> {
  return new Promise((resolve) => {
    const done = () => {
      clearTimeout(timer);
      signal.removeEventListener("abort", done);
      globalThis.removeEventListener?.("online", done);
      resolve();
    };
    const timer = setTimeout(done, ms);
    signal.addEventListener("abort", done);
    globalThis.addEventListener?.("online", done);
  });
}

// Whether the server no longer holds the upload. A part that was just cut off may hold it for a moment.
async function drop(id: string): Promise<boolean> {
  for (let tries = 1; ; tries++) {
    try {
      await stopUpload(id);
      return true;
    } catch (e) {
      if (!(e instanceof ApiError)) throw e;
      if (e.code === "upload_gone") return true;
      if (e.code !== "upload_busy" || tries === 5) return false;
      await pause(1000, new AbortController().signal);
    }
  }
}

export async function uploadInParts(ref: string, name: string, bytes: Blob, sha256: string, signal: AbortSignal, onProgress?: OnProgress) {
  const file = { name, size: bytes.size, sha256, type: bytes.type || "application/octet-stream" };
  const within = (ms: number) => AbortSignal.any([signal, AbortSignal.timeout(ms)]);
  const at = (sent: number, waiting?: boolean) => onProgress?.({ read: sent, of: bytes.size, sending: true, waiting });
  let sent = 0;
  let failed = 0;
  let faults = 0;
  let id = "";
  // What to say at the end by the signal. If the file could not be dropped, it can still go on.
  const end = async () =>
    signal.reason === DROP && id && (await drop(id)) ? new ApiError("rejected", t("Stopped. No file was taken.")) : stopped();
  for (;;) {
    if (signal.aborted) throw await end();
    try {
      const upload = await startUpload(ref, file, within(FINISH_MS));
      if (upload.sha256) return { sha256: upload.sha256 };
      id = upload.id;
      for (sent = upload.received; sent < bytes.size; ) {
        at(sent);
        const part = await held(bytes.slice(sent, sent + upload.part_size));
        sent = (await sendUploadPart(upload.id, sent, part, within(PART_MS))).received;
        failed = faults = 0;
      }
      at(sent);
      return await finishUpload(upload.id, within(FINISH_MS));
    } catch (e) {
      if (signal.aborted) throw await end();
      if (!(e instanceof ApiError)) throw e;
      // Another window, or an upload that was removed or finished meanwhile: ask again what the server has.
      const elsewhere = e.code === "upload_busy" || e.code === "upload_offset" || e.code === "upload_gone";
      // A fault before the server took anything is told at once: waiting does not mend a folder that does not work.
      const lost = e.kind === "unreachable" || (e.kind === "server" && !e.code && id !== "" && ++faults <= FAULTS);
      if (!elsewhere && !lost) throw e;
      if (lost) at(sent, true);
      await pause(lost ? Math.min(2000 * 2 ** failed++, 15000) : 1000, signal);
    }
  }
}

// Status style (ui-spec §3): plain text with a small grey icon. Red only for
// refused, mismatch, on hold and alerts.
import { Icon, type IconName } from "./icons";

export type StatusKind = "done" | "progress" | "waiting" | "review" | "refused" | "mismatch" | "hold" | "alert";

const ICON: Record<StatusKind, IconName> = {
  done: "check",
  progress: "progress",
  waiting: "clock",
  review: "eye",
  refused: "ban",
  mismatch: "warning",
  hold: "pause",
  alert: "warning",
};

const PROBLEMS: ReadonlySet<StatusKind> = new Set(["refused", "mismatch", "hold", "alert"]);
export const isProblem = (kind: StatusKind) => PROBLEMS.has(kind);

export interface StatusValue {
  kind: StatusKind;
  label: string;
}

export function Status({ kind, label }: StatusValue) {
  return (
    <span className={isProblem(kind) ? "status problem" : "status"}>
      <Icon name={ICON[kind]} size={16} />
      {label}
    </span>
  );
}

const CASE: Record<string, StatusValue> = {
  submitted: { kind: "waiting", label: "Awaiting acceptance" },
  rejected: { kind: "review", label: "Returned to the unit" },
  accepted: { kind: "waiting", label: "Awaiting assignment" },
  assigned: { kind: "waiting", label: "Awaiting receipt" },
  in_examination: { kind: "progress", label: "Examination" },
  tech_review: { kind: "review", label: "Technical review" },
  final_review: { kind: "review", label: "Final review" },
  released: { kind: "done", label: "Report released" },
  resealed: { kind: "waiting", label: "Items to collect" },
  closed: { kind: "done", label: "Closed" },
  erased: { kind: "done", label: "Erasure ordered" },
};

const ITEM: Record<string, StatusValue> = {
  registered: { kind: "waiting", label: "To be deposited" },
  assigned: { kind: "waiting", label: "Awaiting receipt" },
  received: { kind: "waiting", label: "Image to be taken" },
  verified: { kind: "progress", label: "Examination" },
  reported: { kind: "review", label: "Report signed" },
  resealed: { kind: "waiting", label: "Awaiting collection" },
  returned: { kind: "done", label: "Returned" },
  kept: { kind: "done", label: "Kept" },
  not_examined: { kind: "done", label: "Not examined" },
  mismatch: { kind: "mismatch", label: "Mismatch" },
  seal_broken: { kind: "mismatch", label: "Seal broken, waiting" },
};

// A code this page does not know is shown as sent, never as a finished state.
const lookup = (table: Record<string, StatusValue>, code: string, onHold: boolean): StatusValue =>
  onHold ? { kind: "hold", label: "On hold" } : (table[code] ?? { kind: "waiting", label: code });

export const caseStatus = (code: string, onHold = false) => lookup(CASE, code, onHold);
export const itemStatus = (code: string, onHold = false) => lookup(ITEM, code, onHold);

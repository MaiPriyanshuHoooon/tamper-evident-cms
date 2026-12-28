// Status style (ui-spec §3): plain text with a small grey icon. Red only for
// refused, mismatch, on hold and alerts.
import { t } from "./text";
import { Icon, type IconName } from "./icons";

/** What is said of a signed step until the Auditor's receipt for its block is there (FR-AUD-06). */
export const AWAITING_AUDITOR = "Signed, awaiting Auditor";
/** The same for a step recorded without a DSC signature (a session action, ADR-014). */
export const RECORDED_AWAITING_AUDITOR = "Recorded, awaiting Auditor";
/** The words after a signature that has just been saved: no receipt is there yet. */
export const awaitingAuditor = (saved: string) => `${saved} ${t(AWAITING_AUDITOR)}`;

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
  // A label with a reason in it may take several lines; the others stay on one.
  return (
    <span className={isProblem(kind) ? "status problem" : "status"} data-long={label.length > 34 || undefined}>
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
const lookup = (table: Record<string, StatusValue>, code: string, onHold: boolean): StatusValue => {
  if (onHold) return { kind: "hold", label: t("On hold") };
  const known = table[code];
  return known ? { kind: known.kind, label: t(known.label) } : { kind: "waiting", label: code };
};

export const caseStatus = (code: string, onHold = false) => lookup(CASE, code, onHold);
export const itemStatus = (code: string, onHold = false) => lookup(ITEM, code, onHold);

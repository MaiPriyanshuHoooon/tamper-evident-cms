// A registration form that does not start empty (F5.3): a saved draft that is
// opened again, or a returned case that is sent again. The signing program signs
// only the fingerprints of files picked in this sitting, so every file is
// attached again, and a device lock the server does not hold is typed again.
import { m, t } from "./i18n";
import type { Doc } from "./intake";
import { itemProblems, type DetailsForm, type ItemForm } from "./intakeData";
import { detailsForm, itemForm, type CaseRecord, type SignedCase, type SignedDocument, type SignedItem } from "./record";

export interface Draft {
  id: string;
  case_ref: string;
  case?: SignedCase;
  documents?: (Omit<SignedDocument, "name"> & { name?: string })[];
  items?: (Partial<SignedItem> & Pick<SignedItem, "mark" | "type">)[];
  /** The marks whose lock secret the server holds. The secrets are never sent. */
  locked: string[];
  /** The name of each held secret, by item mark. */
  lock_ids?: Record<string, string>;
}

/** A file that was part of the form before and is not yet part of it now. */
export interface Again {
  /** The item the file belongs to; a file of the case itself has none. */
  mark?: string;
  what: string;
  name: string;
  sha256: string;
}

export interface Start {
  action: "case.registered" | "case.resubmitted";
  details: DetailsForm;
  items: ItemForm[];
  docs: Doc[];
  draftId: string;
  lockIds?: Record<string, string>;
  again: Again[];
  /** The marks whose lock secret must be typed before the form is signed. */
  locksToType: string[];
  /** Why the laboratory returned the case. */
  returned: { mark: string; reason: string }[];
}

const DOC_NAMES: Record<SignedDocument["kind"], string> = {
  request_letter: m("Request letter"), seizure_list: m("Seizure list"), seal_impression: m("Seal impression"),
  source_part_a: m("Part A certificate"), other: m("Other document"),
};

/** What a document is, and of which item. */
export function documentName(d: { kind: SignedDocument["kind"]; mark?: string }) {
  const what = t(d.kind === "other" && d.mark ? m("Uploaded file") : DOC_NAMES[d.kind]);
  return d.mark ? t("{what} of item {mark}", { what, mark: d.mark }) : what;
}

function filesOf(documents: Draft["documents"] = [], items: Draft["items"] = []): Again[] {
  return [
    ...documents.map((d) => ({ mark: d.mark, what: documentName(d), name: d.name ?? "", sha256: d.sha256 })),
    ...items.flatMap((i) => (i.condition_seized?.photographs ?? []).map((p) => ({ mark: i.mark, what: t("Photograph of item {mark}", { mark: i.mark }), name: "", sha256: p.sha256 }))),
  ];
}

const blankItem = (i: NonNullable<Draft["items"]>[number]): ItemForm => ({ ...itemForm(i), photographs: [] });

export function fromRecord(r: CaseRecord): Start {
  const { case: details, documents, items = [] } = r.registration.data;
  return {
    action: "case.resubmitted",
    details: detailsForm(r.case_ref, details),
    items: items.map((i) => ({ ...blankItem(i), lock_held: false })),
    docs: [],
    draftId: "",
    again: filesOf(documents, items),
    locksToType: items.filter((i) => i.lock_held).map((i) => i.mark),
    returned: r.returned,
  };
}

export function fromDraft(d: Draft): Start {
  const items = d.items ?? [];
  return {
    action: "case.registered",
    details: detailsForm(d.case_ref, d.case ?? {}),
    items: items.map((i) => ({ ...blankItem(i), lock_held: i.lock_held === true && d.locked.includes(i.mark) })),
    docs: [],
    draftId: d.id,
    lockIds: d.lock_ids,
    again: filesOf(d.documents, items),
    locksToType: items.filter((i) => i.lock_held && !d.locked.includes(i.mark)).map((i) => i.mark),
    returned: [],
  };
}

/** The form without one item: the item, the files attached to it and the files asked for only because of it. */
export function removeItem({ items, docs, again }: { items: ItemForm[]; docs: Doc[]; again: Again[] }, mark: string) {
  return {
    items: items.filter((i) => i.mark !== mark),
    docs: docs.filter((d) => d.mark !== mark),
    again: again.filter((f) => f.mark !== mark),
  };
}

/** What stops one item from being signed. */
export function incomplete(item: ItemForm, docs: Doc[], locksToType: string[]): string[] {
  const out = itemProblems(item);
  if (item.type === "digital_files" && !docs.some((d) => d.kind === "other" && d.mark === item.mark)) out.push(t("Attach the uploaded file."));
  if (locksToType.includes(item.mark) && !item.lock_held) out.push(t("Type the device lock PIN or pattern again."));
  return out;
}

/** The earlier files that are neither attached nor left out. */
export function stillToAttach(again: Again[], docs: Doc[], items: ItemForm[], leftOut: string[]): Again[] {
  const here = new Set([...docs, ...items.flatMap((i) => i.photographs)].map((f) => f.sha256));
  return again.filter((f) => !here.has(f.sha256) && !leftOut.includes(f.sha256));
}

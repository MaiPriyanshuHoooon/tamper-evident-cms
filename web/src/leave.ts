import { t } from "./text";
// What the officer would lose by leaving the page (finding C12 of M5): the cards or forms in which something was
// typed, chosen or attached and not yet signed or saved. A field that only looks something up (class "find", and the filter of a column)
// holds nothing to lose, and neither does a choice that is kept at once (data-kept, in Settings).
const typed = new Set<Element>();

/** A card, or a form of several cards marked data-unit: what one signature or one save takes. */
const unit = (el: Element) => el.closest("[data-unit]") ?? el.closest(".card") ?? el;

export function markTyped(el: Element) {
  if (![".find", ".filter-panel", "[data-kept]"].some((kept) => el.closest(kept))) typed.add(unit(el));
}

/** The unit of `el` is saved; with no element, the page is. */
export function markSaved(el?: Element) {
  if (el) typed.delete(unit(el));
  else typed.clear();
}

export const hasUnsaved = () => [...typed].some((u) => u.isConnected);

export const mayLeave = (ask: (question: string) => boolean) =>
  !hasUnsaved() || ask(t("What you typed on this page is not saved and will be lost. Leave the page?"));

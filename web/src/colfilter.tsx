// The filter in the heading of a column (F5.32). The table reads what its cells show, so every column has one without
// more code: from–to for dates and numbers, "contains" for text, and words to tick where they repeat.
import { t } from "./text";
import { isValidElement, type MouseEvent, type ReactNode } from "react";
import { fits } from "./fits";
import { shownTime } from "./format";
import { Icon } from "./icons";

export interface Rule {
  text?: string;
  picked?: string[];
  from?: string;
  fromTime?: string;
  to?: string;
  toTime?: string;
  /** What the column was when the rule was made: it stays so while the rule is in use, whatever rows come. */
  kind?: Kind;
}
export type Kind = "date" | "time" | "number" | "text";
export interface Filterable {
  kind: Kind;
  /** The words to tick; empty where each row has its own. */
  words: string[];
}

export const active = (rule?: Rule) => !!rule && !!(rule.text?.trim() || rule.picked?.length || rule.from || rule.to);

/** The words that an officer sees in a cell. A part made by a component is read from its `label`, `text` or `value`. */
export function textOf(node: ReactNode): string {
  if (typeof node === "string" || typeof node === "number") return String(node);
  if (Array.isArray(node)) return node.map(textOf).join("");
  if (!isValidElement<{ children?: ReactNode; className?: string; onChange?: unknown; label?: unknown; text?: unknown; value?: unknown }>(node)) return "";
  const { children, className = "", onChange, label, text, value } = node.props;
  // A field to fill in is no text of the record.
  if (className.includes("sr-only") || onChange || node.type === "input" || node.type === "select") return "";
  if (children === undefined && typeof node.type !== "string") return [label, text, value].find((w) => typeof w === "string") as string ?? "";
  return (className.includes("sub") ? " " : "") + textOf(children);
}

const MOST_WORDS = 12;
const isEmpty = (text: string) => /^[\s–—-]*$/.test(text);

/** Whether a cell is only something to press, such as "Open". */
export const isPress = (node: ReactNode) => isValidElement(node) && (node.type === "a" || node.type === "button");

/** What a column can be filtered by, or null where it holds nothing or the same button in each row. `named` are the words that the page gave itself. */
export function filterable(texts: string[], press: boolean, named?: string[]): Filterable | null {
  const full = texts.filter((w) => !isEmpty(w));
  const words = [...new Set(named ?? texts.map((w) => (isEmpty(w) ? "—" : w)))];
  if (texts.length < 2 || (named ? words.length === 0 : full.length === 0) || (press && new Set(texts).size < 2)) return null;
  if (!named && full.length > 0) {
    if (full.every(shownTime)) return { kind: full.some((w) => shownTime(w)!.length > 10) ? "time" : "date", words: [] };
    if (full.every((w) => /^#?\d+$/.test(w))) return { kind: "number", words: [] };
  }
  return { kind: "text", words: words.length > 1 && words.length <= MOST_WORDS && (named || words.length < texts.length) ? words.sort() : [] };
}

/** Whether a row stays. `to` counts in full: to 12:30 includes 12:30:59, and a day its whole day. */
export function keeps(rule: Rule, kind: Kind, text: string, words: string[]): boolean {
  if (rule.text?.trim() && !fits(text, rule.text)) return false;
  if (rule.picked?.length && !words.some((w) => rule.picked!.includes(w))) return false;
  if (!rule.from && !rule.to) return true;
  if (kind === "number") {
    const n = Number(text.replace("#", "") || NaN);
    return n >= Number(rule.from || -Infinity) && n <= Number(rule.to || Infinity);
  }
  const at = shownTime(text);
  if (!at) return false;
  const from = rule.from && rule.from + (rule.fromTime ? `T${rule.fromTime}` : "");
  const to = rule.to && rule.to + (rule.toTime ? `T${rule.toTime}` : "");
  return (!from || at.slice(0, from.length) >= from) && (!to || at.slice(0, to.length) <= to);
}

export const wordsIn = (text: string, named?: string | string[]) => (named === undefined ? [isEmpty(text) ? "—" : text] : [named].flat().filter(Boolean));

/** `id` is one per page: it ties the symbol to its panel. */
export function ColumnFilter({ id, name, can, rule = {}, onRule }: { id: string; name: string; can: Filterable; rule?: Rule; onRule: (rule: Rule) => void }) {
  const on = active(rule);
  const label = t("Filter by {name}", { name });
  const set = (change: Rule) => onRule({ ...rule, ...change, kind: can.kind });
  // The panel lies over the page, so that the edge of a wide table cannot cut it off.
  const place = (ev: MouseEvent<HTMLButtonElement>) => {
    const at = ev.currentTarget.getBoundingClientRect();
    const panel = document.getElementById(id);
    if (!panel) return;
    const below = window.innerHeight - at.bottom;
    panel.style.left = `${Math.max(12, Math.min(at.left - 12, window.innerWidth - 312))}px`;
    panel.style.top = below > 340 || below > at.top ? `${at.bottom + 6}px` : "auto";
    panel.style.bottom = panel.style.top === "auto" ? `${window.innerHeight - at.top + 6}px` : "auto";
  };
  const range = can.kind !== "text";
  return (
    <>
      <button type="button" className={on ? "col-filter on no-print" : "col-filter no-print"} popoverTarget={id} onClick={place} aria-label={on ? t("{label}, in use", { label }) : label} title={label}>
        <Icon name="filter" size={14} />
      </button>
      <div id={id} popover="auto" className="filter-panel no-print" role="group" aria-label={label}>
        <strong>{label}</strong>
        {range ? (["from", "to"] as const).map((end) => (
          <div className="filter-range" key={end}>
            <label>{t(end === "from" ? "From" : "To")}
              <input type={can.kind === "number" ? "number" : "date"} value={rule[end] ?? ""} onChange={(ev) => set({ [end]: ev.target.value })} />
            </label>
            {can.kind === "time" && <label>{t("Time (optional)")}
              <input type="time" value={rule[`${end}Time`] ?? ""} disabled={!rule[end]} onChange={(ev) => set({ [`${end}Time`]: ev.target.value })} />
            </label>}
          </div>
        )) : (
          <label>{t("Contains")}
            <input type="search" value={rule.text ?? ""} maxLength={100} autoComplete="off" onChange={(ev) => set({ text: ev.target.value })} />
          </label>
        )}
        {can.words.length > 0 && (
          <fieldset>
            <legend>{t("Show only")}</legend>
            {can.words.map((w) => (
              <label key={w}>
                <input type="checkbox" checked={rule.picked?.includes(w) ?? false} onChange={(ev) => set({ picked: ev.target.checked ? [...(rule.picked ?? []), w] : rule.picked?.filter((p) => p !== w) })} />
                {w === "—" ? t("Nothing entered") : w}
              </label>
            ))}
          </fieldset>
        )}
        <div className="filter-foot">
          <button type="button" className="btn" disabled={!on} onClick={() => onRule({})}>{t("Clear")}</button>
          <button type="button" className="btn primary" popoverTarget={id} popoverTargetAction="hide">{t("Done")}</button>
        </div>
      </div>
    </>
  );
}

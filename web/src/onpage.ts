// The words on the open page, for the search from anywhere (F5.30). Nothing is sent or kept: it reads what is on the screen.
import { fits } from "./fits";
import { reducedMotion } from "./motion";

export interface Place { text: string; under?: string; at: Element }

/** What is read as one piece: a row of a table, a line, a heading, a figure with its label. */
const PIECE = "tr, .kpis > div, .pair, li, h1, h2, h3, p, dt, dd, legend, label, button, a";
const MOST_LETTERS = 140;

/** The pieces of the open page that hold every word, in the order of the page. A revealed PIN is not read. */
export function placesOn(words: string): Place[] {
  if (!words.trim()) return [];
  const root = document.getElementById("content");
  if (!root) return [];
  const pieces = new Map<Element, string[]>();
  const walk = document.createTreeWalker(root, NodeFilter.SHOW_TEXT);
  while (walk.nextNode()) {
    const text = walk.currentNode.nodeValue!.trim(), parent = walk.currentNode.parentElement!;
    if (!text || parent.closest("dialog, select, .sr-only, .secret")) continue;
    const piece = parent.closest("tr, .kpis > div") ?? parent.closest(PIECE) ?? parent;
    pieces.set(piece, [...(pieces.get(piece) ?? []), text]);
  }
  return [...pieces].flatMap(([at, texts]) => {
    const text = texts.join(" ");
    if (!fits(text, words) || !at.checkVisibility()) return [];
    const under = at.closest(".card")?.querySelector("h2, h3")?.textContent ?? undefined;
    return [{ at, text: text.length > MOST_LETTERS ? `${text.slice(0, MOST_LETTERS)}…` : text, under: under === text ? undefined : under }];
  });
}

const SHOWN_MS = 6000;
let clearing = 0;

/** Brings a piece into view and marks the words in it for some seconds. */
export function show(at: Element, words: string) {
  at.scrollIntoView({ block: "center", behavior: reducedMotion() ? "auto" : "smooth" });
  const found = new Highlight(), walk = document.createTreeWalker(at, NodeFilter.SHOW_TEXT);
  while (walk.nextNode()) {
    const text = walk.currentNode.nodeValue!.toLowerCase();
    for (const word of words.trim().toLowerCase().split(/\s+/)) {
      for (let i = text.indexOf(word); word && i >= 0; i = text.indexOf(word, i + word.length)) {
        found.add(new StaticRange({ startContainer: walk.currentNode, startOffset: i, endContainer: walk.currentNode, endOffset: i + word.length }));
      }
    }
  }
  CSS.highlights.set("found", found);
  clearTimeout(clearing);
  clearing = window.setTimeout(() => CSS.highlights.delete("found"), SHOWN_MS);
}

const TRY_MS = 120, GIVE_UP_MS = 4000;

/** After a change of page: waits until the new page is there and holds the text, then shows it. `same`: another place of the open page. */
export function showOnNextPage(text: string, words: string, same: boolean) {
  const before = document.querySelector("#content h1"), hash = window.location.hash, end = Date.now() + GIVE_UP_MS;
  const timer = setInterval(() => {
    const left = same || !before?.isConnected || document.querySelector("#content h1")?.textContent !== before.textContent;
    const place = left ? placesOn(text)[0] : undefined;
    if (place) show(place.at, words);
    if (place || Date.now() > end || window.location.hash !== hash) clearInterval(timer);
  }, TRY_MS);
}

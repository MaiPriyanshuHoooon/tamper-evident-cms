// How the pages look: the theme and the motion. The choices stay in this browser; paper is always light (styles.css).
import { t } from "./text";
import { useSyncExternalStore } from "react";
import { Icon } from "./icons";
import { reducedMotion } from "./motion";

export type Theme = "light" | "dark";
/** Each setting with its values, the usual one first. */
const SETTINGS = { theme: ["light", "dark", "system"], motion: ["system", "less"] } as const;
type Settings = { [K in keyof typeof SETTINGS]: (typeof SETTINGS)[K][number] };
const NAMES = Object.keys(SETTINGS) as (keyof Settings)[];

export const themeOf = (kept: string | null, dark = false): Theme => (kept === "dark" || (kept === "system" && dark) ? "dark" : "light");
/** A value that this version does not know counts as the usual one. */
export const settingOf = <K extends keyof Settings>(name: K, kept: string | null) => (SETTINGS[name].find((v) => v === kept) ?? SETTINGS[name][0]) as Settings[K];

function read<K extends keyof Settings>(name: K): Settings[K] {
  try {
    return settingOf(name, localStorage.getItem(`cms-${name}`));
  } catch {
    return settingOf(name, null); // This browser keeps nothing: a choice then lasts until the page is loaded again.
  }
}

const inBrowser = typeof document !== "undefined" && !!document.documentElement;
const now = Object.fromEntries(NAMES.map((n) => [n, inBrowser ? read(n) : SETTINGS[n][0]])) as Settings;
const watchers = new Set<() => void>();
const watch = (changed: () => void) => {
  watchers.add(changed);
  return () => void watchers.delete(changed);
};
export const useSetting = <K extends keyof Settings>(name: K): Settings[K] => useSyncExternalStore(watch, () => now[name], () => now[name]);

const computer = typeof matchMedia === "function" ? matchMedia("(prefers-color-scheme: dark)") : null;
const shownTheme = () => themeOf(now.theme, !!computer?.matches);

function apply() {
  const { dataset } = document.documentElement;
  dataset.theme = shownTheme();
  dataset.motion = now.motion;
  watchers.forEach((changed) => changed());
}

export function keepSetting<K extends keyof Settings>(name: K, value: Settings[K]) {
  now[name] = value;
  apply();
  try {
    localStorage.setItem(`cms-${name}`, value);
  } catch {
    // As above: only the memory of the choice is lost.
  }
}

// At load, before the first page is drawn.
if (inBrowser) {
  apply();
  computer?.addEventListener?.("change", apply);
}

const REVEAL_MS = 560;

/** The new theme opens as a circle from the button; at once where motion is not wanted or the page is long. */
function reveal(change: () => void, x: number, y: number) {
  const root = document.documentElement;
  if (reducedMotion() || !document.startViewTransition || root.classList.contains("long-page")) return change();
  root.classList.add("theme-vt");
  const moving = document.startViewTransition(change);
  const far = Math.hypot(Math.max(x, innerWidth - x), Math.max(y, innerHeight - y));
  moving.ready.then(
    () => root.animate(
      { clipPath: [`circle(0px at ${x}px ${y}px)`, `circle(${far}px at ${x}px ${y}px)`] },
      { duration: REVEAL_MS, easing: "cubic-bezier(.4, 0, .2, 1)", pseudoElement: "::view-transition-new(root)" },
    ),
    (e: Error) => {
      // The browser skipped the picture; the theme has still changed.
      if (e.name !== "AbortError" && e.name !== "InvalidStateError") throw e;
    },
  );
  moving.finished.finally(() => root.classList.remove("theme-vt"));
}

/** Changes the theme as a circle that opens from the sun or the moon in the top bar. */
export function switchTheme() {
  const at = document.querySelector(".top .theme[aria-pressed]")?.getBoundingClientRect();
  reveal(() => keepSetting("theme", shownTheme() === "dark" ? "light" : "dark"), at ? at.left + at.width / 2 : 0, at ? at.top + at.height / 2 : 0);
}

export function ThemeButton() {
  const theme = useSyncExternalStore(watch, shownTheme, shownTheme);
  const next: Theme = theme === "dark" ? "light" : "dark";
  return (
    <button type="button" className="theme" onClick={switchTheme} aria-label={t("Dark theme")} aria-pressed={theme === "dark"} title={next === "dark" ? t("Dark theme") : t("Light theme")}>
      <Icon name="sun" size={18} className={theme === "dark" ? undefined : "away"} />
      <Icon name="moon" size={18} className={theme === "dark" ? "away" : undefined} />
    </button>
  );
}

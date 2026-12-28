// The light and the dark theme. The choice stays in this browser; paper is always light (styles.css).
import { t } from "./text";
import { useState, type MouseEvent } from "react";
import { Icon } from "./icons";
import { reducedMotion } from "./motion";

export type Theme = "light" | "dark";
const KEY = "cms-theme";

export const themeOf = (kept: string | null): Theme => (kept === "dark" ? "dark" : "light");

function kept(): Theme {
  try {
    return themeOf(localStorage.getItem(KEY));
  } catch {
    return "light"; // This browser keeps nothing: the theme then lasts until the page is loaded again.
  }
}

function apply(theme: Theme) {
  document.documentElement.dataset.theme = theme;
  try {
    localStorage.setItem(KEY, theme);
  } catch {
    // As above: only the memory of the choice is lost.
  }
}

// At load, before the first page is drawn.
if (typeof document !== "undefined" && document.documentElement) document.documentElement.dataset.theme = kept();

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

export function ThemeButton() {
  const [theme, setTheme] = useState<Theme>(() => (typeof document === "undefined" ? "light" : kept()));
  const next: Theme = theme === "dark" ? "light" : "dark";
  const change = (ev: MouseEvent<HTMLButtonElement>) => {
    const at = ev.currentTarget.getBoundingClientRect();
    reveal(() => apply(next), at.left + at.width / 2, at.top + at.height / 2);
    setTheme(next);
  };
  return (
    <button type="button" className="theme" onClick={change} aria-label={t("Dark theme")} aria-pressed={theme === "dark"} title={next === "dark" ? t("Dark theme") : t("Light theme")}>
      <Icon name="sun" size={18} className={theme === "dark" ? undefined : "away"} />
      <Icon name="moon" size={18} className={theme === "dark" ? "away" : undefined} />
    </button>
  );
}

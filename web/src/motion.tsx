// Motion, from the owner's SANGRAH design: CSS and small browser APIs, no
// library. Only transform, opacity and stroke-dashoffset move. Every helper
// does nothing when the officer asks for less motion.
import { t } from "./text";
import { useEffect, useLayoutEffect, useRef, useState, type MouseEvent, type ReactNode, type RefObject } from "react";
import { flushSync } from "react-dom";
import { whileSigning } from "./busy";
import { Icon, type IconName } from "./icons";
import { markSaved } from "./leave";

export function reducedMotion(): boolean {
  // With no browser to ask, show the finished state.
  return typeof window === "undefined" || !window.matchMedia || window.document?.documentElement?.dataset?.motion === "less" || window.matchMedia("(prefers-reduced-motion: reduce)").matches;
}

const COUNT_MS = 500;
/** On the first page after the sign-in things arrive with motion. A change of page only cross-fades: more than that flickers. */
const FIRST = "first-page";
export const firstPage = (on: boolean) => document.documentElement.classList.toggle(FIRST, on);
const laterPage = () => typeof document !== "undefined" && !document.documentElement?.classList.contains(FIRST);

/** The visible number may count up; screen readers get the true value from the start. */
export function Count({ to }: { to: number }) {
  const [shown, setShown] = useState(() => (reducedMotion() || laterPage() ? to : 0));
  useEffect(() => {
    // The table's layout effect has run by now, so a long page is already marked.
    if (reducedMotion() || longPage() || laterPage()) return setShown(to);
    const start = performance.now();
    let frame = 0;
    const step = (now: number) => {
      const p = Math.min(1, (now - start) / COUNT_MS);
      setShown(p >= 1 ? to : Math.round(to * (1 - 2 ** (-10 * p))));
      if (p < 1) frame = requestAnimationFrame(step);
    };
    frame = requestAnimationFrame(step);
    return () => cancelAnimationFrame(frame);
  }, [to]);
  return (
    <>
      <span aria-hidden="true">{shown}</span>
      <span className="sr-only">{to}</span>
    </>
  );
}

/**
 * Puts a highlight box behind the selected child. Its size is set at once; only
 * its transform is animated, so it slides without moving anything else.
 */
export function useSlidingHighlight(container: RefObject<HTMLElement | null>, selected: string) {
  useLayoutEffect(() => {
    const box = container.current;
    if (!box) return;
    const place = () => {
      const on = box.querySelector<HTMLElement>(".on");
      const hl = box.querySelector<HTMLElement>(":scope > .highlight");
      box.classList.toggle("has-highlight", !!on && !!hl);
      if (!on || !hl) return;
      hl.style.width = `${on.offsetWidth}px`;
      hl.style.height = `${on.offsetHeight}px`;
      hl.style.transform = `translate(${on.offsetLeft}px, ${on.offsetTop}px)`;
    };
    place();
    window.addEventListener("resize", place);
    return () => window.removeEventListener("resize", place);
  }, [container, selected]);
}

// Entrance motion over a long table costs frames, so a page with one takes none
// (measured at 200 rows with the processor slowed four times).
export const MAX_ROWS = 50;
const LONG = "long-page";
let running: ViewTransition | undefined;

/** Ends a running cross-fade, for when a long table arrives during it. */
export function endTransition() {
  running?.skipTransition();
  running = undefined;
}

/** Marks the page while it holds a long table. limit: one long table a page. */
export function useLongPage(long: boolean) {
  useLayoutEffect(() => {
    if (!long) return;
    endTransition();
    document.documentElement.classList.add(LONG);
    return () => document.documentElement.classList.remove(LONG);
  }, [long]);
}

const longPage = () => typeof document !== "undefined" && !!document.documentElement?.classList.contains(LONG);

let loads = 0;
/** Counts what a page still reads, so that a change of page can wait for it. */
export function countLoad(read: Promise<unknown>) {
  loads++;
  const done = () => void loads--;
  read.then(done, done);
}

const WAIT_MS = 400;
/** Until nothing is read any more, twice in a row: one answer can ask for the next. The old page stays on the screen meanwhile. */
async function pageRead() {
  const end = performance.now() + WAIT_MS;
  for (let still = 0; still < 2 && performance.now() < end; ) {
    await new Promise((r) => setTimeout(r, 12));
    still = loads === 0 ? still + 1 : 0;
  }
}

/** Changes page with a short cross-fade where the browser can; otherwise at once. */
export function withTransition(update: () => void) {
  document.documentElement?.classList.remove(FIRST);
  if (reducedMotion() || !document.startViewTransition || document.querySelectorAll("tbody tr").length > MAX_ROWS) return update();
  running = document.startViewTransition(() => {
    flushSync(update);
    return pageRead();
  });
  running.ready.catch((e: Error) => {
    // The browser skips a transition when another starts, the tab is hidden or it is ended above. The page has still changed.
    if (e.name !== "AbortError" && e.name !== "InvalidStateError") throw e;
  });
}

export function Skeleton() {
  return (
    <div className="skeleton" role="status">
      <span className="sr-only">{t("Loading…")}</span>
      <div className="sk sk-title" />
      <div className="sk-row">
        <div className="sk" /><div className="sk" /><div className="sk" /><div className="sk" />
      </div>
      <div className="sk sk-body" />
    </div>
  );
}

export type Phase = "idle" | "busy" | "done";
/** `ok` means the server has confirmed the action. */
export interface Outcome {
  ok: boolean;
  message: string;
}

/** "done", and so the tick, only after the server's answer. */
export async function runAction(act: () => Promise<Outcome>, set: (phase: Phase, message: string) => void) {
  set("busy", "");
  const outcome = await act();
  set(outcome.ok ? "done" : "idle", outcome.message);
}

export function ActionButtonView({ phase, message, className = "", icon, disabled, onClick, children }: {
  phase: Phase;
  message: string;
  className?: string;
  icon?: IconName;
  disabled?: boolean;
  onClick?: (ev: MouseEvent<HTMLButtonElement>) => void;
  children: ReactNode;
}) {
  return (
    <div className="action">
      <button type="button" className={`btn ${className} phase-${phase}`} onClick={onClick} disabled={disabled || phase === "busy"} aria-busy={phase === "busy"}>
        <span className="label">
          {phase === "done" ? <span className="draw"><Icon name="check" size={16} /></span> : icon && <Icon name={icon} size={16} />}
          {children}
        </span>
        {phase === "busy" && <span className="spinner" aria-hidden="true" />}
      </button>
      <p className="action-message" role="status">{message}</p>
    </div>
  );
}

export interface ButtonState {
  phase: Phase;
  message: string;
  key: string;
}

/**
 * An act that was started for the form `started` reports while the form is `now`. The tick is only for the form that
 * was signed; the words of the answer are always shown.
 */
export const settled = (phase: Phase, message: string, started: string, now: string): ButtonState =>
  phase === "busy" ? { phase, message, key: started } : { phase: started === now ? phase : "idle", message, key: now };

/** A running act stays busy whatever changes in the form. A change after its answer takes the answer away. */
export const shownState = (state: ButtonState, resetKey: string): ButtonState =>
  state.phase === "busy" || state.key === resetKey ? state : { phase: "idle", message: "", key: resetKey };

/** `resetKey` changes when what was confirmed changes, which takes the tick away. */
/** `once`: after success the same thing cannot be done again. */
/** `signs`: the act signs with the DSC, so the page cannot be changed while it runs. */
export function ActionButton({ act, resetKey = "", once, signs, onDone, ...view }: {
  act: () => Promise<Outcome>;
  /** Called when the server has confirmed the action, with the words of its answer. */
  onDone?: (message: string) => void;
  resetKey?: string;
  once?: boolean;
  signs?: boolean;
  className?: string;
  icon?: IconName;
  disabled?: boolean;
  children: ReactNode;
}) {
  const [state, setState] = useState<ButtonState>({ phase: "idle", message: "", key: resetKey });
  const latest = useRef(resetKey);
  latest.current = resetKey;
  const shown = shownState(state, resetKey);
  return (
    <ActionButtonView
      {...view}
      phase={shown.phase}
      disabled={view.disabled || (once && shown.phase === "done")}
      message={shown.message}
      onClick={(ev) => {
        const started = latest.current;
        const button = ev.currentTarget;
        runAction(signs ? () => whileSigning(act) : act, (phase, message) => {
          // What was typed in the card of a Sign button is in the record now.
          if (signs && phase === "done") markSaved(button);
          if (phase === "done") onDone?.(message);
          setState(settled(phase, message, started, latest.current));
        });
      }}
    />
  );
}

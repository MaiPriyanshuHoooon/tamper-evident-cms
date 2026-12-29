// Search from anywhere, as in SANGRAH (F5.25, F5.30). The box at the top opens Find cases, which answers while the officer
// types; the key / goes to it. Ctrl K or ⌘ K opens the list of everything: the words on the open page, the pages of the role and the words
// on them, the cases that the officer may open, and Help. What is typed is not kept anywhere: it may name a case or a person.
import { t } from "./text";
import { useEffect, useMemo, useRef, useState } from "react";
import { request, type Me, type Role } from "./api";
import { isSigning } from "./busy";
import { hasUnsaved } from "./leave";
import { fits } from "./fits";
import { helpSteps } from "./help";
import { Icon, type IconName } from "./icons";
import { entries, HELP, homePage, href, parseHash, SETTINGS, type PageId } from "./nav";
import { placesOn, show, showOnNextPage } from "./onpage";
import PAGE_WORDS from "./pagewords.json";
import { failureText } from "./sign";
import { Marked, searchPath, setWords as setTopWords, useWords, type Found } from "./search";
import { switchTheme } from "./theme";
import { Card } from "./ui";

export interface Hit {
  group: "On this page" | "Actions" | "Pages" | "Cases" | "On other pages" | "Help";
  icon: IconName;
  title: string;
  sub?: string;
  /** The page to open, or the place on the open one. */
  to?: string;
  at?: Element;
  /** Words to show on the page once it is open. */
  then?: string;
  /** What an action does. */
  run?: () => void;
}

const toCases = () => {
  if (window.location.hash !== href("search")) window.location.hash = href("search");
};

const PAUSE_MS = 180;
const MOST = 6;
/** Of one page, so that one page does not fill the list. */
const EACH = 3;

/** The fixed words of each page, by role: headings, columns, fields, buttons and states. Taken from the real pages by
 * tools/demo-walk.js. A word that stands only on the page of one case is in `inside`. */
type PageWords = Record<string, { on: string[]; inside?: string[] }>;
export const wordsOf = (role: Role): PageWords => (PAGE_WORDS as Record<string, PageWords>)[role] ?? {};

/** What can be told without the server: pages, the words on them, and Help. With nothing typed, the pages. */
export function localHits(me: Me, words: string): Hit[] {
  const pages = [...entries(me.role, me.acting?.role), HELP, SETTINGS]
    .map((e): Hit => ({ group: "Pages", icon: e.icon, title: t(e.label), to: href(e.page) }))
    .filter((h, i, all) => fits(h.title, words) && all.findIndex((o) => o.to === h.to) === i);
  if (!words.trim()) return pages;
  const own = [...entries(me.role, me.acting?.role), SETTINGS];
  const others = own.flatMap((e): Hit[] => {
    const { on = [], inside = [] } = wordsOf(me.role)[e.page] ?? {};
    const hit = (text: string, sub: string): Hit => ({ group: "On other pages", icon: e.icon, title: t(text), sub, to: href(e.page), then: t(text) });
    return [
      ...on.map((w) => hit(w, t(e.label))),
      ...inside.map((w) => hit(w, t("{page}, after you open a case", { page: t(e.label) }))),
    ].filter((h) => fits(h.title, words) && h.title !== t(e.label)).slice(0, EACH);
  });
  const help = helpSteps(me.role)
    .map(([title, step]): Hit => ({ group: "Help", icon: "help", title: step ? t(step) : t(title), sub: step ? t(title) : undefined, to: href("help", title), then: step && t(step) }))
    .filter((h) => fits(h.title, words));
  return [...pages.slice(0, MOST), ...others.slice(0, 2 * MOST), ...help.slice(0, MOST)];
}

const follow = (h: Hit, words: string) => {
  if (h.run) return h.run();
  if (h.at) return show(h.at, words);
  const from = parseHash(window.location.hash).page;
  window.location.hash = h.to!;
  if (h.then) showOnNextPage(h.then, words, from === parseHash(h.to!).page);
};

/** On Find cases, under the cases: where the words stand in the program itself. */
export function InTheProgram({ me, words }: { me: Me; words: string }) {
  const hits = words.trim().length < 2 ? [] : localHits(me, words);
  if (hits.length === 0) return null;
  return (
    <Card title={t("Pages and help")} note={t("Where these words stand in the program")}>
      <ul className="hits">
        {hits.map((h, i) => (
          <li key={i}>
            <a className="hit" href={h.to} onClick={(ev) => { ev.preventDefault(); follow(h, words); }}>
              <Icon name={h.icon} />
              <span className="grow"><Marked text={h.title} words={words} />{h.sub && <span className="sub"><Marked text={h.sub} words={words} /></span>}</span>
            </a>
          </li>
        ))}
      </ul>
    </Card>
  );
}

export function Hits({ hits, chosen, words, onGo, onPoint }: { hits: Hit[]; chosen: number; words: string; onGo: (h: Hit) => void; onPoint: (i: number) => void }) {
  return (
    <ul role="listbox" id="palette-list" aria-label={t("Results")}>
      {hits.map((h, i) => (
        <li key={`${h.group} ${i}`} role="presentation">
          {h.group !== hits[i - 1]?.group && <div className="menu-section" role="presentation">{t(h.group)}</div>}
          <div role="option" id={`hit-${i}`} aria-selected={i === chosen} className={i === chosen ? "hit on" : "hit"} onClick={() => onGo(h)} onPointerMove={() => i !== chosen && onPoint(i)}>
            <Icon name={h.icon} />
            <span className="grow"><Marked text={h.title} words={words} />{h.sub && <span className="sub"><Marked text={h.sub} words={words} /></span>}</span>
          </div>
        </li>
      ))}
    </ul>
  );
}

/** The id of the box at the top: typing there keeps the focus while the results open. */
export const TOP_BOX = "top-search";
export const KEYS = typeof navigator !== "undefined" && /Mac/.test(navigator.userAgent) ? "⌘ K" : "Ctrl K";

export function Palette({ me, accountsOnly, onSignOut }: { me: Me; accountsOnly?: boolean; onSignOut?: () => void }) {
  const top = useWords();
  const box = useRef<HTMLDialogElement>(null);
  const [words, setWords] = useState("");
  const [chosen, setChosen] = useState(0);
  const [cases, setCases] = useState<{ words: string; hits: Hit[]; error?: string }>({ words: "", hits: [] });
  const searches = !accountsOnly && entries(me.role, me.acting?.role).some((e) => e.page === "search");
  const open = () => {
    if (isSigning() || box.current?.open) return;
    box.current?.showModal();
  };
  useEffect(() => {
    const key = (ev: KeyboardEvent) => {
      if (ev.key === "/" && !ev.ctrlKey && !ev.metaKey && !ev.altKey && !(ev.target as HTMLElement).closest("input, textarea, select, dialog")) {
        ev.preventDefault();
        const field = document.getElementById(TOP_BOX);
        // On a narrow window, and for a role without cases, the box is not there.
        return field?.checkVisibility() ? field.focus() : open();
      }
      if (ev.key.toLowerCase() !== "k" || !(ev.ctrlKey || ev.metaKey) || ev.altKey || ev.shiftKey) return;
      ev.preventDefault();
      open();
    };
    document.addEventListener("keydown", key);
    return () => document.removeEventListener("keydown", key);
  }, []);
  const asked = words.trim();
  useEffect(() => {
    if (!searches || asked.length < 2) return;
    const stop = new AbortController();
    const timer = setTimeout(() => {
      request<Found>("GET", searchPath({ q: asked, status: "", hold: false, overdue: false }, 1), undefined, stop.signal).then(
        (d) => setCases({ words: asked, hits: d.cases.slice(0, MOST).map((c) => ({ group: "Cases", icon: "folders", title: `${c.case_ref} · ${c.title}`, sub: [c.fir_no, c.police_station, c.officer].filter(Boolean).join(" · "), to: href("custody", c.case_ref) })) }),
        (e) => void (stop.signal.aborted || setCases({ words: asked, hits: [], error: failureText(e) })),
      );
    }, PAUSE_MS);
    return () => {
      clearTimeout(timer);
      stop.abort();
    };
  }, [asked, searches]);

  const waits = searches && asked.length >= 2 && cases.words !== asked;
  // The results of the words before stay until the new ones have arrived.
  const found = asked.length >= 2 ? cases.hits : [];
  const here = parseHash(globalThis.location?.hash ?? "").page || homePage(me.role);
  const local = useMemo(() => localHits(me, words).filter((h) => h.group !== "On other pages" || h.to !== href(here as PageId)), [me, words, here]);
  const places = useMemo(() => placesOn(words).slice(0, MOST).map((p): Hit => ({ group: "On this page", icon: "eye", title: p.text, sub: p.under, at: p.at })), [words]);
  const all: Hit[] = [{ group: "Actions", icon: "moon", title: t("Change between light and dark theme"), run: switchTheme }];
  if (onSignOut) all.push({ group: "Actions", icon: "lock", title: t("Sign out"), run: onSignOut });
  const actions = all.filter((h) => fits(h.title, words));
  const hits = [...places, ...local.filter((h) => h.group === "Pages"), ...actions, ...found, ...local.filter((h) => h.group !== "Pages")];
  const at = Math.min(chosen, Math.max(0, hits.length - 1));
  // Nothing typed or found is kept in the closed window: it may name a case or a person.
  const forget = () => {
    setWords("");
    setCases({ words: "", hits: [] });
    setChosen(0);
  };
  const go = (h?: Hit) => {
    if (!h) return;
    box.current?.close();
    follow(h, words);
  };
  const typeAtTop = (value: string) => {
    setTopWords(value);
    // A page with something typed on it is left only by the officer's own Enter.
    if (value.trim() && !hasUnsaved()) toCases();
  };
  const move = (by: number) => {
    const next = (at + by + hits.length) % hits.length;
    setChosen(next);
    document.getElementById(`hit-${next}`)?.scrollIntoView({ block: "nearest" });
  };
  return (
    <>
      {searches && (
        <label className="find-anywhere box">
          <Icon name="search" size={17} />
          <input id={TOP_BOX} type="search" value={top} maxLength={100} autoComplete="off" spellCheck={false} aria-label={t("Search cases, pages and help")} aria-keyshortcuts="/"
            placeholder={t("Search a case, FIR, station, item, officer or page")} onChange={(ev) => typeAtTop(ev.target.value)}
            onKeyDown={(ev) => {
              if (ev.key === "Enter" && !ev.nativeEvent.isComposing) toCases();
              if (ev.key === "Escape" && !top) ev.currentTarget.blur();
            }} />
          <kbd>/</kbd>
        </label>
      )}
      <button type="button" className={searches ? "find-anywhere short" : "find-anywhere"} onClick={open} aria-label={searches ? t("Search anything") : undefined} title={searches ? t("Search anything") : undefined} aria-keyshortcuts="Control+K Meta+K">
        <Icon name="search" size={17} />{!searches && <span>{t("Search anything")}</span>}<kbd>{KEYS}</kbd>
      </button>
      <dialog ref={box} className="palette" aria-label={t("Search")} onClose={forget}
        onClick={(ev) => ev.target === box.current && box.current?.close()}
        onKeyDown={(ev) => {
          if (ev.key === "ArrowDown" || ev.key === "ArrowUp") {
            ev.preventDefault();
            if (hits.length) move(ev.key === "ArrowDown" ? 1 : -1);
          } else if (ev.key === "Enter" && !ev.nativeEvent.isComposing && !(ev.target as Element).closest("button")) {
            ev.preventDefault();
            // The cases still belong to the words before: Enter would open a case that was not asked for.
            if (!(waits && hits[at]?.group === "Cases")) go(hits[at]);
          } else if (ev.key === "Escape" && words) {
            // The first Escape clears, the second closes.
            ev.preventDefault();
            setWords("");
          }
        }}>
        <div className="palette-box">
          <Icon name="search" />
          <input type="text" autoFocus value={words} maxLength={100} autoComplete="off" spellCheck={false} role="combobox" aria-expanded aria-controls="palette-list"
            aria-activedescendant={hits.length ? `hit-${at}` : undefined} aria-label={searches ? t("Search this page, cases, pages and help") : t("Search this page, pages and help")}
            placeholder={searches ? t("Search this page, cases, pages and help") : t("Search this page, pages and help")}
            onChange={(ev) => { setWords(ev.target.value); setChosen(0); }} />
          {words && <button type="button" className="theme" aria-label={t("Clear")} onClick={(ev) => { setWords(""); ev.currentTarget.parentElement?.querySelector("input")?.focus(); }}><Icon name="close" size={16} /></button>}
        </div>
        <Hits hits={hits} chosen={at} words={words} onGo={go} onPoint={setChosen} />
        {cases.error && asked === cases.words && <p className="empty" role="alert">{t("The cases could not be searched.")} {cases.error}</p>}
        {hits.length === 0 && !cases.error && (
          <p className="empty" role="status">{waits ? t("Searching…") : <>{t("Nothing found. Try fewer words.")} {searches && <a href={href("search")} onClick={() => box.current?.close()}>{t("Open Find cases")}</a>}</>}</p>
        )}
        <p className="palette-foot" aria-hidden="true"><span><kbd>↑</kbd> <kbd>↓</kbd> {t("move")}</span><span><kbd>↵</kbd> {t("open")}</span><span><kbd>Esc</kbd> {t("clear, then close")}</span></p>
      </dialog>
    </>
  );
}

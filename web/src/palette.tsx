// Search from anywhere with Ctrl K or ⌘ K (F5.25): the pages of the role, the cases that the officer may open and the
// topics of Help. What is typed is not kept anywhere: it may name a case or a person.
import { t } from "./text";
import { useEffect, useRef, useState } from "react";
import { request, type Me } from "./api";
import { isSigning } from "./busy";
import { helpTopics } from "./help";
import { Icon, type IconName } from "./icons";
import { entries, HELP, href, SETTINGS } from "./nav";
import { failureText } from "./sign";
import { Marked, searchPath, type Found } from "./search";

export interface Hit {
  group: "Pages" | "Cases" | "Help";
  icon: IconName;
  title: string;
  sub?: string;
  to: string;
}

const PAUSE_MS = 180;
const MOST = 6;

/** Every word must stand in the title. */
export const fits = (title: string, words: string) => words.trim().toLowerCase().split(/\s+/).every((w) => title.toLowerCase().includes(w));

/** What can be told without the server: pages and Help topics. With nothing typed, the pages. */
export function localHits(me: Me, words: string): Hit[] {
  const pages = [...entries(me.role, me.acting?.role), HELP, SETTINGS]
    .map((e): Hit => ({ group: "Pages", icon: e.icon, title: t(e.label), to: href(e.page) }))
    .filter((h, i, all) => fits(h.title, words) && all.findIndex((o) => o.to === h.to) === i);
  if (!words.trim()) return pages;
  const help = helpTopics(me.role)
    .map((title): Hit => ({ group: "Help", icon: "help", title: t(title), to: href("help", title) }))
    .filter((h) => fits(h.title, words));
  return [...pages.slice(0, MOST), ...help.slice(0, MOST)];
}

export function Hits({ hits, chosen, words, onGo, onPoint }: { hits: Hit[]; chosen: number; words: string; onGo: (h: Hit) => void; onPoint: (i: number) => void }) {
  return (
    <ul role="listbox" id="palette-list" aria-label={t("Results")}>
      {hits.map((h, i) => (
        <li key={h.to} role="presentation">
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

export const KEYS = typeof navigator !== "undefined" && /Mac/.test(navigator.userAgent) ? "⌘ K" : "Ctrl K";

export function Palette({ me, accountsOnly }: { me: Me; accountsOnly?: boolean }) {
  const box = useRef<HTMLDialogElement>(null);
  const [words, setWords] = useState("");
  const [chosen, setChosen] = useState(0);
  const [cases, setCases] = useState<{ words: string; hits: Hit[]; error?: string }>({ words: "", hits: [] });
  const searches = !accountsOnly && entries(me.role, me.acting?.role).some((e) => e.page === "search");
  const open = () => {
    if (isSigning() || box.current?.open) return;
    setWords("");
    setCases({ words: "", hits: [] });
    setChosen(0);
    box.current?.showModal();
  };
  useEffect(() => {
    const key = (ev: KeyboardEvent) => {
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
  const hits = [...found, ...localHits(me, words)];
  const at = Math.min(chosen, Math.max(0, hits.length - 1));
  const go = (h?: Hit) => {
    if (!h) return;
    box.current?.close();
    window.location.hash = h.to;
  };
  const move = (by: number) => {
    const next = (at + by + hits.length) % hits.length;
    setChosen(next);
    document.getElementById(`hit-${next}`)?.scrollIntoView({ block: "nearest" });
  };
  return (
    <>
      <button type="button" className="find-anywhere" onClick={open} aria-keyshortcuts="Control+K Meta+K">
        <Icon name="search" size={17} /><span>{searches ? t("Search cases, pages and help") : t("Search pages and help")}</span><kbd>{KEYS}</kbd>
      </button>
      <dialog ref={box} className="palette" aria-label={t("Search")}
        onClick={(ev) => ev.target === box.current && box.current?.close()}
        onKeyDown={(ev) => {
          if (ev.key === "ArrowDown" || ev.key === "ArrowUp") {
            ev.preventDefault();
            if (hits.length) move(ev.key === "ArrowDown" ? 1 : -1);
          } else if (ev.key === "Enter" && !ev.nativeEvent.isComposing && !(ev.target as Element).closest("button")) {
            ev.preventDefault();
            go(hits[at]);
          } else if (ev.key === "Escape" && words) {
            // The first Escape clears, the second closes.
            ev.preventDefault();
            setWords("");
          }
        }}>
        <div className="palette-box">
          <Icon name="search" />
          <input type="text" autoFocus value={words} maxLength={100} autoComplete="off" spellCheck={false} role="combobox" aria-expanded aria-controls="palette-list"
            aria-activedescendant={hits.length ? `hit-${at}` : undefined} aria-label={searches ? t("Search cases, pages and help") : t("Search pages and help")}
            placeholder={searches ? t("Search cases, pages and help") : t("Search pages and help")}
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

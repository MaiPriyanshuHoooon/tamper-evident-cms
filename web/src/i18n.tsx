// The screens in English or in Hindi (F5.19, ADR-055). The English text is the key; hi.ts holds the Hindi. A text
// without a Hindi one is shown in English. The choice is kept in this browser only and is never sent to a server.
// What is signed or recorded does not pass through here.
import { Fragment, useSyncExternalStore, type ReactNode } from "react";
import { HI } from "./hi";

export type Lang = "en" | "hi";
export type Values = Record<string, string | number>;

const KEY = "cms-language";

function stored(): Lang {
  if (typeof window === "undefined") return "en";
  try {
    return window.localStorage.getItem(KEY) === "hi" ? "hi" : "en";
  } catch (e) {
    // A browser that keeps nothing for a page still shows it, in English.
    console.warn("the chosen language could not be read", e);
    return "en";
  }
}

let lang: Lang = stored();
if (typeof document !== "undefined") document.documentElement.lang = lang;
const listeners = new Set<() => void>();

export const getLang = () => lang;

export function setLang(next: Lang) {
  lang = next;
  if (typeof document !== "undefined") document.documentElement.lang = next;
  try {
    if (typeof window !== "undefined") window.localStorage.setItem(KEY, next);
  } catch (e) {
    console.warn("the chosen language could not be kept", e);
  }
  listeners.forEach((changed) => changed());
}

const subscribe = (changed: () => void) => {
  listeners.add(changed);
  return () => void listeners.delete(changed);
};

/** The page's root reads this, so that everything below it is drawn again when the language changes. */
export const useLang = () => useSyncExternalStore(subscribe, getLang, getLang);

const BLANK = /\{(\w+)\}/g;
const said = (english: string) => (lang === "hi" && Object.hasOwn(HI, english) ? HI[english]! : english);

/** The text in English with its blanks filled, whatever language is chosen: for what stays English. */
export const en = (english: string, values: Values = {}) => english.replace(BLANK, (blank, name: string) => String(values[name] ?? blank));

/** The text in the chosen language. `values` fill the blanks, as {n}. */
export const t = (english: string, values: Values = {}) => en(said(english), values);

/** As `t`, for blanks that are filled with parts of the page. */
export function tx(english: string, values: Record<string, ReactNode>): ReactNode {
  // Split at the blanks: every second piece is the name of one.
  return said(english)
    .split(BLANK)
    .map((piece, i) => <Fragment key={i}>{i % 2 ? values[piece] : piece}</Fragment>);
}

/** Marks a text of a table, which is translated where it is shown: m() leaves it as it is. */
export const m = <S extends string>(english: S) => english;

/** The options of a choice, with their words translated. The values sent to the server stay as they are. */
export const words = <const V extends string>(options: readonly (readonly [V, string])[]): [V, string][] => options.map(([value, label]) => [value, t(label)]);

/** Said where a page shows, in Hindi too, the English text that is signed word for word. */
export const SignedInEnglish = () =>
  lang === "hi" ? <p className="note">{t("The text below is signed word for word, so it stays in English.")}</p> : null;

/** The switch in the top bar. Each language is named in itself. */
export function LanguageSwitch() {
  const now = useLang();
  return (
    <span className="language" role="group" aria-label="Language / भाषा">
      {([["en", "English"], ["hi", "हिन्दी"]] as const).map(([code, name]) => (
        <button type="button" className="link" key={code} lang={code} aria-pressed={now === code} onClick={() => setLang(code)}>
          {name}
        </button>
      ))}
    </span>
  );
}

# ADR-055: The screens in Hindi as well as in English

**Status:** Proposed 2026-12-26.

## Context
Priyanshu approved screens in Hindi as well as in English (I6, D-80). Signed and recorded text must not change with the language. No new dependency is wanted, and nothing may be fetched from outside.

## Decision
- One small module, `web/src/i18n.tsx`. `t("English text")` gives the text in the chosen language. The English text is the key. Blanks are written `{n}`, so that Hindi can put the words in its own order.
- One file of Hindi texts, `web/src/hi.ts`. A text without Hindi is shown in English.
- A test reads the source of the pages. It fails when a text has no Hindi, when a blank differs, when a Hindi text is used by no page, or when a text is written past `t()`.
- The choice is kept in the browser of that computer (`localStorage`). It is not part of the account and is not sent to a server. The `lang` of the document follows it.
- The server is not changed. Where it sends an English sentence that a page shows, the page translates the sentences it knows (`web/src/serverWords.ts`) and shows any other one as sent.
- English stays for: what is signed word for word (with one Hindi line saying so), the action names of the ledger and the audit log, the Auditor's printed report, dates, and everything the server makes.
- No font is sent with the pages. The font list names Nirmala UI and Noto Sans Devanagari, and the computer's own fonts are used.

## Consequences
- A new text in a page needs its Hindi in the same change, or the test fails.
- A change of the English text changes the key: its Hindi moves with it.
- A sentence that the server changes or adds is shown in English until it is added to `serverWords.ts`.
- A message under a button keeps its language until the page makes it again. A refusal that fills the page follows the switch of language.
- The Hindi of all pages is loaded with them, also for a reader of English.
- A third language would need a list of languages instead of the one file.

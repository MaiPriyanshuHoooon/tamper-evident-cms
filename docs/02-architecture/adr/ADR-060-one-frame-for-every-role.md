# ADR-060: One frame for every role: the bell, the search, Settings and even cards

**Status:** Accepted 2026-12-29 (Priyanshu asked for the changes; the details below are Claude's). The search, the size of the page and the change of page were changed by ADR-061.

## Context
Priyanshu went through the demo as every role. Reminders, waiting signatures and account notices took the top of each first page. The bell did nothing. Cards stood beside long tables and left holes. A drop-down opened over its own box. A change of page flickered.

## Decision
- **The bell holds what is new for the officer:** alerts, "Waiting for your signature", Reminders and changes of the own account. A hold, a mismatch and an announced maintenance window stay on the pages: they must not be missed.
- **Search from anywhere** with Ctrl K or ⌘ K. It uses the present search of cases, so it finds only what the officer may open. Nothing that is typed is kept.
- **Settings** at the end of the menu: account (to read), password and authenticator device, theme, size of the page, motion, keys. The choices of the look stay in the browser, not on the server.
- **Back and Forward** stand beside the heading. The line "Home › page" is gone.
- **Layout:** the main table takes the whole width. Small cards stand below in two equal columns; an odd last one takes the line.
- **Filters** are in the shared table, for a list of five rows or more. When a row on hold or with a problem is filtered away, the table says so.
- **Drop-downs** are the browser's own, with its newer styling (`appearance: base-select`). A browser without it shows the usual list.
- **A signing window that was closed** gives its button back: the officer selects "Window closed? Stop waiting".
- **No new dependency.**

## Consequences
- An officer must look at the bell. It shows the number of new things on every page.
- Filters work on the rows that the page has. In a list that comes in pages from the server, they narrow only what is shown.
- The time in "Time comparison" is filled in from the officer's computer. It is evidence of a reading, so the Auditor must tick that it was read at the source before the signature is possible.

**Changed 2026-12-29 (F5.32):** Priyanshu asked for the filter in the heading of each column. The drop-downs above the tables are gone; see `docs/04-ui/ui-spec.md`, "Filter of a column".

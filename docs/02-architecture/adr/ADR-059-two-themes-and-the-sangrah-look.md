# ADR-059: A light and a dark theme, after SANGRAH

**Status:** Accepted 2026-12-28 (Priyanshu).

## Context
Priyanshu asked for the light and the dark theme of his SANGRAH project, and for its motion, in place of the navy and white look. No new dependency is wanted, and the pages may hold no script or style of their own in the HTML (content security policy).

## Decision
- Every colour is a token at the top of `web/src/styles.css`. The light theme is warm paper with a blue accent. The dark theme is graphite with a light grey accent.
- Red keeps its one meaning in both: refused, mismatch, on hold and alerts.
- The first theme is light. The sun or moon in the top bar changes it. The choice is kept in the browser of that computer (`localStorage`), is not part of the account and is not sent to a server.
- Paper is always printed in the light theme.
- The picture behind the sign-in card is drawn on a canvas by `web/src/backdrop.tsx`. It shows the shape of a Merkle tree. Its letters are made up, and it says nothing about the state of the system.

## Consequences
- A test works out the contrast of the words on every surface of both themes: at least 4.5 to 1.
- A browser that forces dark mode, and the extension Dark Reader, are told to leave the pages as they are (`color-scheme: only …`, `darkreader-lock`). They had turned the cream into brown. Another extension of this kind may still recolour the pages.
- A new colour is a token with a value for each theme, never a fixed colour in a rule.
- The mockups show the old navy look. The layout and the content of each screen in them still count; the colours are those of ui-spec §2.

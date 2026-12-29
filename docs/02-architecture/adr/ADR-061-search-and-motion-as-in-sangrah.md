# ADR-061: Search and motion as in SANGRAH, and no cross-fade

**Status:** Accepted 2026-12-29 (Priyanshu asked for the changes; the details below are Claude's).

## Context
- Priyanshu searched "acceptance" on the Dashboard, where the word stands, and nothing was found. The search knew only the names of pages, the cases and the headings of Help.
- A change of page still flickered. It was recorded frame by frame. For 0.18 seconds the old and the new page were drawn over each other. After that the old page came back in full for one frame: the rule `::view-transition-group(page) { animation: none }` also reset `animation-fill-mode`, which the old picture inherits, so at the end of its fade it was fully visible again.
- He asked for the search and the motion of his SANGRAH project, and for boxes without border lines.

## Decision
- **The box at the top** opens Find cases and answers while the officer types. The key / goes to it. Under the cases stand the pages, the words on them and Help. A page with something typed on it is left only after Enter and the usual question. For a role without cases the box opens the list of Ctrl K.
- **Ctrl K or ⌘ K** lists everything: words on the open page, pages, actions, cases, words on the other pages, Help.
- **The words on the pages** stand in `web/src/pagewords.json`. `tools/demo-walk.js` collects them from the real pages of each role (`WORDS_OUT`). A word counts only when it stands in the program's own text, so no name or number of a case is in the file. A test checks this.
- **No cross-fade.** The old page goes at once. The new one builds from the left to the right and downwards, and its numbers count up in 0.9 seconds, on every page that is opened. Alerts, holds and mismatches only slide: they can be read from the first moment.
- **A list that is read again** after an action keeps its old rows, locked, until the new ones are there.
- **No border lines** around boxes, fields and buttons. Their colour sets them apart. The line around the selected field stays, for officers who work with the keys.
- **The size of the page** is no longer a setting: the browser has its own (Ctrl + and Ctrl −).
- **No new dependency.**

**Changed the same day, on Priyanshu's word (F5.34):**
- The selected field has no line around it. Links and buttons get a soft tint when they are reached with the Tab key.
- The motion is less than half as long: a page stands within about 0.4 seconds instead of up to 0.96.

**Changed on 2026-12-30, on Priyanshu's word (F5.37):**
- The motion has the times of SANGRAH again: 420 ms for a part, 35 ms between two, 900 ms for a number, 560 ms for a sliding highlight. The direction, from the left, stays ours.

## Consequences
- The place of the keyboard is harder to see in a field than before: only the cursor shows it. If the laboratory has officers who need more, the line can come back as a choice in Settings.
- A new text on a page is found only after `pagewords.json` was collected again. Words on the open page are always found.
- A browser without `sibling-index()` shows the parts together, not one after the other.
- SANGRAH's keys 1 to 9 for the pages are left out: one key pressed by accident would change the page.

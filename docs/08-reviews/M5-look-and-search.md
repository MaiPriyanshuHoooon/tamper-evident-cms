# M5, F5.21 to F5.33: review record

The themes, Help with pictures, the bell, search, filters, motion and the picture behind the sign-in. Decisions ADR-058 to ADR-061.

## Code review (code-reviewer): CHANGES REQUIRED (read at 00c8cf9, 2026-12-29) → fixed
"Run" means shown with a small test. "Read" means read in the code.

| ID | Severity | Where | Finding | How | Fixed in |
|---|---|---|---|---|---|
| B1 | **Blocking** | `forms.tsx`, `lists.go` | A filter could hide a case on hold without a word: `CaseList` marked no held case. The orchestrator found more: the server did not say "on hold" at all in three lists of the Team Lead. | Run | `fix(dashboards): every list of waiting cases marks the case on hold, also the Team Lead's` |
| B2 | **Blocking** | `ui.tsx` | A table printed with a filter on did not say that rows are missing. | Read | `fix(web): a filtered table tells of hidden rows with a problem also on paper, and of rows on other pages` |
| B3 | **Blocking** | `search.tsx`, `App.tsx` | Words typed in the search at the top stayed after the sign-out and were shown to the next officer. | Run | `fix(web): words typed in the search are forgotten on another page and at the sign-out` |
| S1 | Should fix | `frame.test.tsx` | No test of the line about a hidden row with a problem. | Read | with B2 |
| S2 | Should fix | `palette.tsx` | Enter in Ctrl K could open a case found for the words before. | Read | `fix(web): Ctrl K reads no revealed PIN, keeps nothing after it is closed, and Enter opens no case of the words before` |
| S3 | Should fix | `onpage.ts` | Ctrl K could copy a revealed lock PIN and keep it after its 60 seconds. | Read | the same |
| S4 | Should fix | `colfilter.tsx` | The filter of "Seal" at receipt showed "yes" and "no", which are not on the page. | Run | `fix(web): a column of fields has no filter, and a filter in use keeps its kind when the rows change` |
| S5, S6 | Should fix | `search.tsx`, `ui.tsx` | Find cases did not say that a filter sees one page only; the advice in the Auditor's lists did not work. | Read | with B2 |
| S7 | Should fix | `waiting.tsx` | After Refresh an old list came back for a moment; a slow older answer could replace a newer one. | Read | `fix(web): an older answer never replaces a newer one in the lists that are read again` |
| M1 to M3 | Minor | `backdrop.tsx` | A lost graphics context, a very slow computer and an error at the start were not handled. | Read | `perf(web): pages settle in under half the time, filters are read once for a list, and the sign-in picture waits for the form` |
| M4 | Minor | `App.tsx` | A page chosen from Ctrl K did not get the focus when the box at the top had it before. | Read | with B3 |
| M5 | Minor | `colfilter.tsx` | A rule in use could disappear from its panel when other rows came. | Run | with S4 |
| M6 | Minor | `forms.tsx` | "Overdue" cannot be chosen in the filter of the due date. Left as it is: Find cases has "Overdue only". | Run | not changed |
| M7, M8 | Minor | `notices.tsx` | The bell said "Nothing new" beside a list, and counted no later change of the account. | Read | `fix(web): the bell counts each new change of the account and says nothing new only when it is empty` |
| M9 | Minor | `onpage.ts` | Another step of the open Help page was not marked. | Read | with S2 |

### Found in order
- No way was found that an action is shown as done when it was not, or is signed twice.
- Filters compare the time in IST that is shown. The pages and words in Ctrl K come from the menu of the role.
- No test was weakened. No new dependency.

### How the fixes were checked
- 635 tests of the pages pass. The tests of the server package `api` pass but for `TestUploadParts_AFullDiskSaysSo`, which needs Linux.
- In a hidden browser on a second demo: the search words are gone for the next officer, a made-up PIN is not found, the closed list holds nothing, a Help step is marked, the chosen page has the focus.
- Not tried: a lost graphics context, and a printout on paper with a filter on (the test reads the page only).

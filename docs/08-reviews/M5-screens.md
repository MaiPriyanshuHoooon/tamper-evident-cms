# M5 Screens: review record

F5.1 to F5.9.

## Code review (code-reviewer, Opus 5.6): CHANGES REQUIRED (read at 75dd715, 2026-12-24)
"Run, server" means a small test on the real server code and database. "Run, browser" means the built pages in a browser with stand-ins for the server and the signing program. "Read" means read in the code.

| ID | Severity | Where | Finding | How | Fixed in |
|---|---|---|---|---|---|
| C1 | **Blocking** | `api/drafts.go` | With two drafts of one case, the device PIN of the wrong draft is stored and shown to the analyst. | Run, server | open |
| C2 | **Blocking** | `api/lists.go`, `web/src/dashboards.tsx` | The PIN of a device can be revealed only for the "next" item. An analyst with more items often cannot reveal it at all, and "next" can be an item with nothing to do. | Run, server | open |
| C3 | **Blocking** | `web/src/motion.tsx`, `forms.tsx` | When the form is changed while the signing program is open, the earlier text is signed and saved, the page says nothing, and "Sign" works again. | Run, browser | open |
| C4 | **Blocking** | `web/src/intake.tsx` | When the kind of an unsaved item is changed, its Part A certificate stays and is signed for the new item. | Run, browser | open |
| C5 | Should fix | `web/src/intake.tsx` | "Draft saved" is shown although the item being typed is not in the draft. | Run, browser | open |
| C6 | Should fix | `api/lists.go`, `timeline.go` | An item taken out of a case is still offered for assignment. | Run, server | open |
| C7 | Should fix | `api/refuse.go`, `web/src/intakeData.ts` | A refused registration does not say which field is wrong. | Run, server | open |
| C8 | Should fix | `web/src/labAlerts.tsx` | The message that a release of a hold was signed is never seen. | Run, browser | open |
| C9 | Should fix | `web/src/App.tsx` | The number of alerts is read only at sign-in. | Run, browser | open |
| C10 | Should fix | `web/src/timeline.tsx` | "Hourly check: Not run yet" is always shown. | Read | open |
| C11 | Should fix | `web/src/dashboards.tsx` | "Latest activity first" is not the order of the list. | Read | open |
| C12 | Should fix | `web/src/intake.tsx` and other forms | Leaving a form loses the typed text without a question. | Run, browser | open |
| C13 | Should fix | `web/src/intake.tsx`, `forms.tsx` | A wrong file cannot be taken out before signing. | Read | open |
| C14 | Should fix | `web/src/userChange.tsx` | The certificate chosen for one user is kept when another user is selected. | Read | open |
| C15 | Should fix | `web/src/screens.tsx`, `nav.ts`, `ui.tsx` | Seven more menu pages say "not built yet", and the Help icon leads nowhere. | Run and read | open |
| C16 | Minor | `web/src/intake.tsx` | "Save draft" still works after the case was signed. | Run, browser | open |
| C17 | Minor | `web/src/intake.tsx` | The review step leaves out some fields and shows raw values. | Run, browser | open |
| C18 | Minor | `web/src/App.tsx` | The title of the tab and the focus do not follow a change of page. | Run, browser | open |
| C19 | Minor | `web/src/intake.tsx` | Problems of an item are not shown at the field. | Read | open |
| C20 | Minor | `web/src/waiting.tsx` | "Refuse" acts at once, also while "Sign" is waiting. | Read | open |
| C21 | Minor | `api/lists.go`, `web/src/admin.tsx` | Only the first waiting change of a user is described. | Read | open |
| C22 | Minor | `api/drafts.go` | Drafts cannot be deleted; after 200 no new one can be saved. | Read | open |
| C23 | Minor | `web/src/ui.tsx`, `api.ts` | Unused code. | Read | open |

### With 10,000 cases
Every dashboard answered in 0.1 to 0.2 seconds and sent 0.6 to 3.1 MB. Real cases have more records and will be slower.

### What is good and must stay
- Every address is closed unless it is opened for a role. An unknown case and the case of another officer get the same answer.
- The server sets the officer, role and time. The records of one click are saved together or not at all.
- "Nothing was saved" and "It is not known whether this was saved" are told apart. The tick comes only after the answer of the server.

### Not checked
The real server, signing program and browser together; real tokens, Windows, Edge; a screen reader; measured contrast; two officers in one browser.

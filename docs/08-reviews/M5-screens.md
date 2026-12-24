# M5 Screens: review record

F5.1 to F5.9.

## Code review (code-reviewer, Opus 5.6): CHANGES REQUIRED (read at 75dd715, 2026-12-24)
"Run, server" means a small test on the real server code and database. "Run, browser" means the built pages in a browser with stand-ins for the server and the signing program. "Read" means read in the code.

| ID | Severity | Where | Finding | How | Fixed in |
|---|---|---|---|---|---|
| C1 | **Blocking** | `api/drafts.go` | With two drafts of one case, the device PIN of the wrong draft is stored and shown to the analyst. | Run, server | `fix(api): a registration takes the lock PINs of the draft that is signed only, and refuses a PIN the form did not save (M5 C1)` |
| C2 | **Blocking** | `api/lists.go`, `web/src/dashboards.tsx` | The PIN of a device can be revealed only for the "next" item. An analyst with more items often cannot reveal it at all, and "next" can be an item with nothing to do. | Run, server | `fix(api): the analyst can reveal the lock PIN on every own item that allows it, and the next step is one that can be taken (M5 C2)` |
| C3 | **Blocking** | `web/src/motion.tsx`, `forms.tsx` | When the form is changed while the signing program is open, the earlier text is signed and saved, the page says nothing, and "Sign" works again. | Run, browser | `fix(web): the page cannot be changed or left while something is signed, and its answer is always shown (C3)` |
| C4 | **Blocking** | `web/src/intake.tsx` | When the kind of an unsaved item is changed, its Part A certificate stays and is signed for the new item. | Run, browser | `fix(web): an unsaved item is dropped only after a question, and takes its files and certificates with it (C4)` |
| C5 | Should fix | `web/src/intake.tsx` | "Draft saved" is shown although the item being typed is not in the draft. | Run, browser | `fix(web): the draft holds the item that is still open in the form (C5)` |
| C6 | Should fix | `api/lists.go`, `timeline.go` | An item taken out of a case is still offered for assignment. | Run, server | `fix(api): an item left out of a resubmitted case is offered for nothing and no step waits for it (M5 C6)` |
| C7 | Should fix | `api/refuse.go`, `web/src/intakeData.ts` | A refused registration does not say which field is wrong. | Run, server | `fix(api): a refused form names the field and the item, and the page checks four of the server's rules before signing (M5 C7)` |
| C8 | Should fix | `web/src/labAlerts.tsx` | The message that a release of a hold was signed is never seen. | Run, browser | `fix(web): the answer of a signed release stays on the screen until the officer reads the page again (C8)` |
| C9 | Should fix | `web/src/App.tsx` | The number of alerts is read only at sign-in. | Run, browser | `fix(web): alerts, old lists and acting are read again on each change of page and with the refresh of the lists (C9)` |
| C10 | Should fix | `web/src/timeline.tsx` | "Hourly check: Not run yet" is always shown. | Read | `fix(web): the custody history no longer says that the hourly check has not run (M5 C10)` |
| C11 | Should fix | `web/src/dashboards.tsx` | "Latest activity first" is not the order of the list. | Read | `fix(web): the IO's list of cases says the order it really has (M5 C11)` |
| C12 | Should fix | `web/src/intake.tsx` and other forms | Leaving a form loses the typed text without a question. | Run, browser | `fix(web): a page with typed text that is not saved is left only after a question (C12)` |
| C13 | Should fix | `web/src/intake.tsx`, `forms.tsx` | A wrong file cannot be taken out before signing. | Read | `fix(web): a picked file can be removed before signing (C13)` |
| C14 | Should fix | `web/src/userChange.tsx` | The certificate chosen for one user is kept when another user is selected. | Read | `fix(web): choosing another user clears the certificate and the file field (C14)` |
| C15 | Should fix | `web/src/screens.tsx`, `nav.ts`, `ui.tsx` | Seven more menu pages say "not built yet", and the Help icon leads nowhere. | Run and read | `fix(web): menu entries and the Help icon that lead to no page are gone until the page is built (C15)` |
| C16 | Minor | `web/src/intake.tsx` | "Save draft" still works after the case was signed. | Run, browser | `fix(web): after the case is signed its draft is not saved and the form is not changed (C16)` |
| C17 | Minor | `web/src/intake.tsx` | The review step leaves out some fields and shows raw values. | Run, browser | `fix(web): the review step shows every field that is signed in words, with dates written out and the kind and item of each document (C17)` |
| C18 | Minor | `web/src/App.tsx` | The title of the tab and the focus do not follow a change of page. | Run, browser | `fix(web): the tab title and the focus follow the change of page (C18)` |
| C19 | Minor | `web/src/intake.tsx` | Problems of an item are not shown at the field. | Read | `fix(web): what is missing in an item is shown at its field (C19)` |
| C20 | Minor | `web/src/waiting.tsx` | "Refuse" acts at once, also while "Sign" is waiting. | Read | `fix(web): Refuse asks first and cannot be selected while Sign is waiting (C20)` |
| C21 | Minor | `api/lists.go`, `web/src/admin.tsx` | Only the first waiting change of a user is described. | Read | `fix(web): every waiting change of a user is described, and the certificate is marked only when it changes (M5 C21)` |
| C22 | Minor | `api/drafts.go` | Drafts cannot be deleted; after 200 no new one can be saved. | Read | `fix(api): an IO can delete a saved draft, with its lock PIN, after a question (M5 C22)` |
| C23 | Minor | `web/src/ui.tsx`, `api.ts` | Unused code. | Read | `fix(web): remove unused code: menu counts that the server never sends, the help icon and exports nobody imports (C23)` |
| C24 | Should fix | Auditor pages: incident, maintenance, time comparison | After a signature the data are read again at once, so the message that it was saved can vanish (as C8). Found while C8 was fixed. | Run, browser | `fix(web): the answer to a signature on the incident, maintenance and time comparison pages stays on the screen (M5 C24)` |

### With 10,000 cases
Every dashboard answered in 0.1 to 0.2 seconds and sent 0.6 to 3.1 MB. Real cases have more records and will be slower.

### What is good and must stay
- Every address is closed unless it is opened for a role. An unknown case and the case of another officer get the same answer.
- The server sets the officer, role and time. The records of one click are saved together or not at all.
- "Nothing was saved" and "It is not known whether this was saved" are told apart. The tick comes only after the answer of the server.

### Not checked
The real server, signing program and browser together; real tokens, Windows, Edge; a screen reader; measured contrast; two officers in one browser.

### After the fixes (2026-12-24)
- C1: a page of an older version that keeps no draft of the case is saved without a lock code, as before. The present page always names its draft.
- C6: files of an item left out of a resubmitted case still show in the custody history. This is meant: the history keeps everything.
- C22: drafts of a returned case are not listed in **My cases**, so they cannot be deleted while the case is returned.

## Security audit (security-auditor, Opus 5.6): PASS (read at 23f8958, 2026-12-24)
No blocking finding. "Run" means shown in a browser with a stand-in server, or against the real API with the test database.

| ID | Severity | Where | Finding | How | Fixed in |
|---|---|---|---|---|---|
| S1 | Should fix | `web/src/App.tsx`, `pages.tsx` | Two tabs on a shared computer: officer A signs out in one and officer B signs in. The other tab takes B's session and keeps A's open form, with a typed device lock PIN. | Run | `fix(web): a page is loaded anew when another officer signs in or signs out, and keeps and sends nothing typed (M5 S1)` |
| S2 | Should fix | `web/src/intake.tsx` | "Save draft" with a typed lock PIN makes the later signature fail, with a wrong reason. Nothing wrong is saved. | Run | `fix(web): Save draft keeps the name of the stored lock secret, so the signature that follows succeeds (M5 S2)` |
| S3 | Minor | `web/src/maintenance.tsx` | The tick "I agree" stays when another window takes the place of the one shown. The signing program shows the right text. | Run | `fix(web): the tick for a maintenance window belongs to the text it was set for (M5 S3)` |
| S4 | Minor | `dashboards.tsx`, `several.tsx` | Two analysts of one name cannot be told apart. | Read | `fix(web): the Team Lead's assignment list shows each analyst's user ID beside the name (M5 S4)`, `fix(web): the change of analyst compares the present analyst by user ID (M5 S4)` |
| S5 | Minor | `api/lists.go`, `dashboards.tsx` | Only the Lab Manager's dashboard says that holds are not known while the Auditor is silent. | Read | `fix(web): every dashboard says that holds are not known while the Auditor server is silent (M5 S5)` |
| S6 | Minor | `api/drafts.go`, `cosign.go` | A zero byte in an address gives an internal error instead of "not found". | Run | `fix(api): a zero byte in an ID of any address is not found, not an internal error (M5 S6)` |
| S7 | Minor | `web/src/labAlerts.tsx` | The Lab Manager's page does not show the cause and the restoration that are signed; only the signing program does. | Read | `fix(web): the Lab Manager's page shows the cause and the restoration that are signed (M5 S7)` |
| S8 | Minor | Installation guide | Case references stay in the history of the browser on a shared computer. | Read | `docs(install): one account for each officer, or browser history cleared on closing, on a shared computer (M5 S8)` |

**What holds:** another officer's draft and one that does not exist give the same answer; the pages contact only the own server and the signing program; text of a case is never read as markup; the signing program checks who asks and shows every field; lock PINs are never sent back or logged.

**Not checked:** the real server, signing program and browser together, real DSC tokens, Windows, Edge.

### After the fixes of the audit (2026-12-24)
- S4: the sample data of one earlier test (`web/src/several.test.tsx`) got the analyst's user ID, which the server now sends. What the test checks is unchanged (D-71).
- S1, a rest: a tab that was never told of the sign-out finds out at its next read of the officer. Until then the server refuses what it sends.
- Tried in Chromium with stand-ins for the server and the signing program, not with the real ones.

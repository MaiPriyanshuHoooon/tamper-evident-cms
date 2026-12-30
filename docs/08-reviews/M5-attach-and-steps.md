# M5 F5.34 to F5.38 and M10 F10.10: review record

Faster pages, the changes from the round as Investigating Officer, the trigram indexes, the server's check at each step of New case, Attach in the browser (ADR-063), and the demo's button that fills a page.

## Code review (code-reviewer): CHANGES REQUIRED (read at ba89947, 2026-12-31) → fixed
"Run" means shown with a small test. "Read" means read in the code.

| ID | Severity | Where | Finding | How | Fixed in |
|---|---|---|---|---|---|
| B1 | **Blocking** | `upload.ts` | A file that was changed or removed while it was sent was taken for a lost connection. The page said "It goes on by itself" and tried without end. The test of the old picker for a changed file had gone without a new one. | Run | `fix(web): a file that is changed or removed while it is sent is said at once, not taken for a lost connection` |
| N1 | Minor | `intake.tsx` | After Next and then Back, or an opened item, the late answer still moved the page to "Review and sign". | Run | `fix(intake): the answer to Next moves the page no more when the officer went back or opened an item` |
| N2 | Minor | `user-guide.md` | The guide said that the signing program signs only files picked in this sitting. Since ADR-063 it checks no file. | Read | `docs: how large a disk image the page can read, and that the program checks no file of a reopened draft` |
| N3 | Minor | `sha256.ts` | An image of more than about 1 TB takes longer than the 2 hours of a sign-in. Not changed: D-90 in `REVIEW.md`. | Measured in Node | documents only, the same commit |

### Found in order
- The page's SHA-256 agrees with another one on 400 random inputs. The rules for text of the page and the server agree on every character.
- The search gives the same cases as before, uses both indexes, and cannot widen the limit of the role.
- The button of the demo is not in a release build. No test was weakened, no dependency was added.

### How the fixes were checked
- Three new tests. Each fails without its fix. All 648 tests of the pages pass.
- Not tried: a changed file in a real browser.

## Security audit (security-auditor): PASS (read at 58dd693, 2026-12-31)
No blocking finding. The fixes of the code review hold.

| ID | Severity | Where | Finding | How | Fixed in |
|---|---|---|---|---|---|
| M1 | Minor, before court use | `courtpkg/certificate.go`, `courtpkg/text.go`, `receipt.tsx` | The court papers and the receipt did not say that only the analyst's computer read the image of an item. | Read | `fix(court): the papers say that this system never received the image of an item` |
| M2 | Minor | technical specification, architecture | Two documents promised that every change by a person who controls the server is detected. A changed web page that gives a wrong fingerprint is not. | Read | `docs: a changed web page can have a wrong fingerprint signed, and old texts on the file picker are corrected` |
| M3 | Minor | ADR-012, glossary, walkthrough F5.3, `window.go` | Old texts still described the file picker of the signing program. | Read | the same |

- **Found in order:** the signing program's checks of origin and secret, and the report check against the Auditor's copy, are unchanged; the check of New case is for the Investigating Officer only and writes nothing; the search is safe against injected text and shows no other officer's case; `pg_trgm` gives no account a new right and comes back from a backup; the demo's button is in no release; no secret and no new dependency.
- **Not checked:** a real browser, Windows, a real DSC token, and the restore drill itself. The fixes were not audited a second time.

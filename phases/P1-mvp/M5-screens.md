# M5 · Screens

**Phase:** [Phase 1 · MVP](README.md) · **Build step:** B3 Workflow

## What it is
Every dashboard and the custody timeline, built to the mockups. Status is plain text with an icon; red only for refused, mismatch, on hold and alerts.

## Where
- **Code:** `web/src/`
- **Read first:** `docs/04-ui/ui-spec.md` and `docs/04-ui/mockups/` (one PNG per screen)
- **Exit test:** UI review by the user (logged in `REVIEW.md` for later).

## Features

Status: ⬜ not started · 🟡 in progress · ✅ done (tests run and passed) · ⛔ blocked (see `REVIEW.md` → Debug notes)

| Status | ID | Feature | SRS | Done when | Commit |
|---|---|---|---|---|---|
| ✅ | F5.1 | Layout, tokens and status style from ui-spec §1–3; sign-in screens | NFR-USE-01 | Matches `login.png`, `login-dsc.png` | `feat(web): layout, tokens, status style and sign-in screens` |
| ✅ | F5.2 | Role dashboards: IO, Lab Manager, Team Lead, Analyst, Super Admin | FR-DASH-01 | Each matches its mockup | `feat(web): dashboards for the IO, Lab Manager, Team Lead, Analyst and Super Admin` |
| ✅ | F5.3 | Intake screens (case form, items, Part A, PIN grid) and signing screens | — | Match `intake-a/b.png`, `sp-*.png` | `feat(screens): report files on the review pages, naming an analyst for re-sealing and removing an item (F5.3)` |
| ✅ | F5.4 | Custody timeline: each step, officer, signature status, ledger block | FR-DASH-02 | Matches `case-timeline.png` | `feat(web): custody timeline with each step, signature, ledger block and checks` |
| ✅ | F5.5 | `cms-server` runs as a service: configuration (key, storage and certificate paths), key files checked, one command for bootstrap, migrations, CCA root and revocation lists; release build | — | Installed from the guide on an empty server | `feat(server): cms-server runs as a service with a checked configuration` |
| ✅ | F5.6 | First-users ceremony, password and authenticator set-up for each officer | — | Three officers finish D-9 on an empty system | `feat(users): the first users and each officer's password and authenticator are set up`, `feat(web): screens for installation and for each officer's first password and authenticator` |
| ✅ | F5.7 | The endpoints behind the screens: sign-in, prepare and commit, upload, lists and timeline, each with its role and own-case check | — | Every endpoint × every role test passes; the screens show real data | `feat(api): the screens get their lists and the history of a case` |
| ✅ | F5.8 | Motion on the screens, after SANGRAH (ui-spec §6), with no animation library | — | Speed measured with and without motion; reduced motion shows everything at once | `feat(web): motion on the screens, off when the officer asks for less motion` |
| ✅ | F5.9 | Actions with two or three signers: each named officer sees the same content in his or her own session and signs it; saved with the last signature | — | A change of IO is made from two computers | `feat(api): each named officer signs in his or her own session and the last signature saves the block` |
| ✅ | F5.10 | The authenticator key is also shown as a QR code at account set-up and after a reset, on both servers (Q24) | — | A phone app reads the code and the set-up succeeds; the key leaves the page to no other place | `feat(web): the authenticator key is also shown as a QR code at account set-up` |
| ✅ | F5.11 | Help: a page for each role in plain words, from the top bar and the menu | — | Each role sees only its own steps | `feat(web): a Help page for each role, from the top bar and the menu` |
| ✅ | F5.12 | Roles: what each role may and may never do, for the Super Admin, read only | — | The list agrees with the roles of the endpoints | `feat(api): the Super Admin sees what each role may and may never do` |
| ✅ | F5.13 | System health for the Super Admin: figures only, no case data | — | No case reference or name is shown | `feat(api): system health figures for the Super Admin, without case data` |
| ✅ | F5.14 | Backups for the Super Admin: when the last backup and nightly file copy ended, and whether one is missing | — | A missed or failed backup is seen on the page | `feat(api): the Super Admin sees when the last backup and file copy ended and how` |
| ✅ | F5.15 | Search and filter of cases by FIR number, police station, item and officer; long lists in pages (I1, D-80) | — | Nobody finds a case that he or she may not see, and a number of hits does not tell of one | `feat(search): the officers find and filter the cases they may open, in pages (F5.15)` |
| ✅ | F5.16 | Reminders: case overdue, signature waiting, DSC certificate about to expire (I5, D-80) | — | Each officer is reminded only of what he or she can act on | `feat(reminders): tell each officer on the first page what waits and can be acted on` |
| ✅ | F5.17 | Charts on the Lab Manager's figures and a monthly report to print (I7, D-80) | — | The charts show the same numbers as the tables; no new dependency | `feat(figures): charts on the figures of a month and a monthly report to print` |
| ✅ | F5.18 | Pages of their own for the priority queue, the items to collect and the analyst's open items (I10, D-80) | — | Same rows as the lists they come from | `feat(web): pages of their own for the priority queue, the items to collect and the analysts' open items (F5.18)` |
| ➖ | F5.19 | Screens in Hindi as well as in English: removed on 2026-12-28 at the wish of Priyanshu (ADR-058) | — | No page shows a language switch | `feat(web): the screens are in English only (ADR-058)` |
| ✅ | F5.20 | An upload goes on after the connection breaks (I8, D-80) | — | The fingerprint of the whole file is checked at the end; a part of another file or officer is refused | `feat(files): an upload of a large file goes on after the connection breaks (F5.20)` |
| ✅ | F5.21 | The light and the dark theme of SANGRAH, and five corrections of the layout (ADR-059) | — | Words can be read on every surface of both themes; paper is light; the bars stay in place | `feat(web): the light and dark themes of SANGRAH, with a button in the top bar (ADR-059)` |
| ✅ | F5.22 | The tree of the ledger behind the sign-in, and more motion | — | Nothing moves when less motion is asked for; only cheap properties move | `feat(web): the tree of the ledger behind the sign-in, sliding steps, found words marked, and passwords that can be shown` |
| ✅ | F5.23 | Pictures in Help, taken by the demo walk, with the numbers of the steps | — | Every task that has a page shows it; a number is never higher than the steps | `feat(web): pictures of the pages in Help, with the numbers of the steps` |
| ✅ | F5.24 | The bell opens alerts, waiting signatures, reminders and changes of the own account (ADR-060) | — | The numbers are right on every page; a list that cannot be read says so | `feat(web): the frame of every page: the bell, search with Ctrl K, Settings, filters and even cards (ADR-060)` |
| ✅ | F5.25 | Search from anywhere with Ctrl K or ⌘ K: pages, cases, Help | — | Only pages of the role and cases that may be opened | the same commit |
| ✅ | F5.26 | Settings: account, password and authenticator, theme, motion, keys (the size was taken out on 2026-12-29) | — | On both servers; the look stays in the browser | the same commit |
| ✅ | F5.27 | Filters in the shared table; Back and Forward; one layout for all roles | — | No page wider than the window; a hidden row with a problem is told | the same commit |
| ✅ | F5.28 | Help: a picture with an arrow under each step, of that role only, with previous and next, and a list of topics | — | No role sees a picture of another role's page | `feat(web): Help with a picture under each step, taken for each role` |
| ✅ | F5.29 | No flicker between pages, a button that is free again after a closed signing window, and "Run check now" | — | Tests of the stop and of an answer without a body | `fix(web): free the button when the officer stops waiting, and take an answer without a body` |
| ✅ | F5.30 | Search as in SANGRAH: the box at the top answers while the officer types; Ctrl K finds the words on the open page and inside every page | — | A word on a page is found; no page that the role cannot open, and no data of a case, stands in the list of words | `feat(web): search as in SANGRAH, pages that build from the left, and no border lines (ADR-061)` |
| ✅ | F5.31 | No cross-fade: a page builds from the left and its numbers count up; no border lines | — | Recorded frame by frame: no frame with two pages in it | the same commit |
| ✅ | F5.32 | A filter in the heading of every column, instead of the drop-downs above the table | — | Opened in the demo: date, words and text; a hidden row with a problem is told | `feat(web): a filter in the heading of every column` |
| ✅ | F5.33 | A fingerprint of points behind the sign-in, with a wave and the codes of its places | — | Seen on both servers, light, dark, narrow and with less motion | `feat(web): a fingerprint of points with a wave behind the sign-in` |
| ✅ | F5.34 | No line around a selected field, Settings at the bottom of the menu, and faster pages | — | No control on six pages gets a line; a page stands within about 0.4 seconds, also with 1,000 cases on a computer four times slower | `feat(web): no line around what is selected, and Settings at the bottom of the menu`, `perf(web): pages settle in under half the time, filters are read once for a list, and the sign-in picture waits for the form` |
| ✅ | F5.35 | New case refuses at each step what the signature would refuse; a red star at mandatory fields; full colour of a chosen button; Sign out as a button above Settings | — | "-" in eight fields stays on Case details with eight messages; seen in the demo | `fix(intake): each step refuses what the signature would refuse, so that "-" does not come up at the end`, `feat(web): a red star at every mandatory field, in all forms`, `feat(web): a chosen button has the full colour of the main button and comes closer under the pointer`, `feat(web): Sign out is a button above Settings in the left panel` |
| ✅ | F5.36 | Trigram indexes for the search of cases (ADR-062) | — | Same hits as before, about 10 ms instead of 0.6 to 0.9 seconds with 20,000 cases; the test names both indexes | `feat(search): trigram indexes, so that a search does not read every case` |
| ✅ | F5.37 | The server judges each step of New case; a wrong field says its format when it is left; Sign out like Settings; sliding blue; plain cursor in the search; times of SANGRAH | — | A used case number is refused at step 1; no question on leaving Settings; seen in the demo | `feat(intake): the server judges each step of New case by the rules of the signature, and a wrong field says its format at once`, `feat(web): Sign out looks like Settings, the blue slides to the chosen button, the search has the plain black cursor, and the motion has the times of SANGRAH`, `fix(web): a theme or motion chosen in Settings is kept at once, so leaving the page asks nothing` |
| ✅ | F5.38 | Attach opens the browser's own file window; the page makes the fingerprint, also of a disk image; the signing program no longer opens for a file | — | A whole case goes through without the program's file list; the fingerprint agrees with another program at every length | `feat(web): Attach opens the browser's own file window, and the page makes the fingerprint` |

## Module review
- Code review: 2026-12-24, all 24 findings fixed ([record](../../docs/08-reviews/M5-screens.md))
- F5.10 to F5.20 were added later and were reviewed and audited together: blocking findings, fixed ([record](../../docs/08-reviews/added-features.md))
- F5.21 to F5.33: code review 2026-12-29, 3 blocking findings, fixed; security audit passed the same day, no blocking finding ([record](../../docs/08-reviews/M5-look-and-search.md))
- Security audit: passed 2026-12-24, no blocking finding; its 8 smaller ones fixed

## Notes
- **F5.5, 2026-12-24:** the released programs were installed from the guide on an empty stand-in: one Linux computer, each machine with its own folders, network and systemd. That meets the row. Real, clean machines are F9.4.
- **Screens, 2026-12-22:** F5.1, F5.2, F5.4 and F5.8 are built and tested with sample answers. F5.3 has the case form, the items, receipt, return and signing screens. Missing in F5.3: "Review and sign" (step 3 of New case, no approved mockup), opening a saved draft again, uploaded-file items at receipt, recording a seal mismatch. No screen shows real data until F5.7.
- F5.5–F5.7 were added on 2026-12-22: the plan had no row for running the server, installing it or its endpoints. They come before the module can be reviewed.
- **From the M4 audit, blocking for M5:** S6, a session action must carry the number of a real, live sign-in of that officer, taken from the server's session and never from the caller; `sessions` needs a permanent record number for this. S12, no release or download screen before the file fingerprints are recalculated (F6.8). The request body has the same 1 MB limit as a block (S11).
- **Agreed calls for F5.7, added 2026-12-22:** `GET /api/me` also gives `csrf_token`. `POST /api/actions/commit` takes a list of `{id, chain, signature}` and saves all or none (D-19). `POST /api/actions/{id}/reveal` saves the signed reveal and answers `{block, code, secret}` once; the general commit refuses a reveal.
- If a reveal is saved but the PIN cannot be read, F5.7 answers 200 with `{block, code}` and no `secret`; the page then says so.
- **F5.5, 2026-12-22:** built, tested and run once with a real browser. Left: a full installation from the guide on an empty server, with F5.6.
- **Browser policy:** Chromium blocks calls to the officer's own computer unless the policy `LoopbackNetworkAllowedForUrls` names the server.
- **F5.9 was added on 2026-12-22 (D-45):** the rules for several signers are built (M4), but no document said how the second officer signs from his or her own computer.
- **F5.6, finished 2026-12-23:** tried on an empty system: three officers did the installation, set up their accounts and signed in; the Auditor also on the Auditor server. **For the module review:** a signing window that still waits when its page is left stays open, and a PIN typed then unlocks the token until the idle lock.
- **F5.5, 2026-12-23:** the guide was followed from section 5 to 11.3 and corrected. Left: sections 2, 3, 7 (two people), 10.1, 10.5, 13 and 14, the systemd units and a clean machine.
- **F5.9 also covers this:** the officer who confirms a user sees only the number of the proposal in the signing program, not the name, role and certificate (D-46).
- **F5.7, 2026-12-22:** the screens were run with the real server, the real signing program and one software token per officer: register, sign, assign, receive, show the PIN. This also finished F5.1, F5.2, F5.4 and F5.8, which had been looked at with sample answers only.
- **Still without a screen (F5.3):** acceptance and rejection, imaging, report, both reviews, re-sealing, corrections, user changes, opening a saved draft again. The server takes these actions, except the ones with a second signer (F5.9) and release and download (F6.8).
- **"Review and sign" has no approved mockup.** A plain page was built from the existing cards, because no case can be submitted without it.
- **Limit:** the lists of the Lab Manager and Team Lead return every case, without pages.
- **F5.9, 2026-12-22:** tried in two separate browser sessions with a software token for each officer: a change of IO, a change of analyst with three officers, a correction, a new user, closing an account, a refusal, and time running out. The screens to **start** these actions belong to F5.3.
- **Small points left:** the list "Waiting for your signature" does not refresh by itself; the signing window and the page use different titles for a change of IO.
- **F5.3, 2026-12-23:** the screens of every other step are built and were gone through by clicking (61 records). **Still open for F5.3:** opening the report files from the two review pages (the reviewers now see only the fingerprint; done with F6.15), naming an analyst for re-sealing, removing an item when a case or a draft is sent again. A broken seal with the right number cannot be recorded at receipt (Q17). None of these screens has an approved picture.
- **F5.3 finished, 2026-12-23:** the three open points above are built. The case with a broken seal and the right number waits for the answer to Q17. **For the module review:** with two drafts of one case, the lock code for a mark is taken from the newest draft that holds one, so an older draft's code for another item could be used; not tested.

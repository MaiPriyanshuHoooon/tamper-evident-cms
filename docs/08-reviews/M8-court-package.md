# M8 Court package: review record
Date: 2026-12-23 · Commits: `git log --grep='courtpkg\|verify\|revocation'` up to b563ba7 · SRS IDs: FR-MRK-03, FR-CRT-01 to FR-CRT-05, FR-ALR-05, FR-VER-01, FR-SIG-03
Scope: F8.1 to F8.7, read at commit b563ba7. Decisions D-57, D-61.

## Code review (code-reviewer, Opus 5.6): CHANGES REQUIRED
No cheating was found in the tests. "Run" means it was seen to happen.

| # | Severity | Where | Finding | Shown by | Fixed in |
|---|---|---|---|---|---|
| B1 | **Blocking** | `api/actions.go`, `api/setup.go`, `auditor/screens.go` | A good package fails when the officers' tokens do not hold the root certificate. The servers check the certificate up to the root but store only what the token sent. Records already saved cannot be repaired, so this must be right before the pilot. | Run | `fix(ledger): a block keeps the verified path from the signer to the root…` |
| B2 | **Blocking** | `cms-verify/package.go` | A ZIP with hidden content passes: a second false file that some programs unpack, a file in front of the first one, a comment on the ZIP. | Run | `fix(verify): a ZIP file is taken only in the layout the export makes…` |
| B3 | **Blocking** | `auditor/fullcheck.go` | An ordinary new list that withdraws a DSC with an earlier date holds the system for good. Same as B3 of M6. | Run | `fix(auditor): a signature that only a later list of cancelled DSCs makes doubtful is alert…` (with M6) |
| S1 | Should fix | `cms-verify/check.go`, `main.go` | "PASSED" does not name the case, the number of records or the time of the Auditor's statement. | Read | `fix(verify): the output names the case, the number of blocks…` |
| S2 | Should fix | `users/partial.go`, `cms-verify/check.go` | A person's older name can be put in place of the newer one and still pass. A changed certificate or role is caught. | Run | `fix(verify): the Auditor's statement names the user records of a package…` |
| S3 | Should fix | `auth/import.go` | When an authority has a new key under the same name, the warning about its old list disappears. | Run | `fix(auth): two keys of one authority name are two lists…` |
| S4 | Should fix | `auditor/checks.go`, `workflow/priority.go` | For each new record the Auditor reads the whole case again. A case with 900 comments took 155 seconds. This is why a very large case was slow. | Run | `fix(auditor): receiving a record does not read every earlier record of its case again…` (with M6; cases worked on in turn are still read again) |
| M1 | Minor | `cms-verify/check.go` | One cause can give several FAIL lines. | Read | left as it is |
| M2 | Minor | ADR-028, ADR-033 | Limits not named. | Read | `docs: the limits of the court package and its check…` |

### Held up
- 65B cases, imported lists, retired analysts, held and released cases pass as they should. Every missing part, removed record, false receipt or changed certificate fails.
- A record saved between the check and the statement is refused. A package cut off halfway cannot be opened as good.

### Open
- The Windows program must be run on a clean Windows computer before a package leaves the laboratory.
- There is no written procedure for replacing the Auditor's key. `cms-verify` takes one key only, and so do the other programs. A replacement needs a list of keys with the first and last record of each, approved by two persons, and its own ADR (REVIEW.md Q25).
- An authority that has taken a new key is warned of for ever for its old one, because the system keeps no certificates of officers to compare with.
- A token that lacks the certificate of the issuing authority cannot sign in and gets the general refusal.

## Security audit (security-auditor, Opus 5.6): BLOCKED (read at 600f4c9); all eleven findings fixed, PASS after the fixes (2026-12-24)
No false or changed package was found that `cms-verify` passes. The blocking finding is in the import of lists of cancelled DSCs. "Run" means it was seen to happen.

| # | Severity | Where | Finding | Shown by | Fixed in |
|---|---|---|---|---|---|
| A1 | **Blocking** | `auth/import.go`, `ParseList` | An authority may publish a list that covers only some of its certificates. Such a list was taken as the newest full list, so a cancelled DSC was good again. An honest mistake is enough. This is the open half of S7 in `M2-identity.md`. | Run | `fix(auth): a list of cancelled certificates that covers only some certificates is refused…` |
| A2 | Should fix | `auth/revocation.go`, `cms-verify/check.go` | Authorities may leave an expired certificate out of later lists. Then `-crl` passes a DSC that was cancelled, without a note. | Run | `fix(verify): a note when a list given with -crl is from after a certificate expired…` |
| A3 | Should fix | `cms-verify/main.go` | With `-crl` given twice only the last list counts, and nothing says so. | Run | `fix(verify): every list given with -crl is judged by itself, and each one not used is named…` |
| A4 | Should fix | `auth/revocation.go`, `auth/import.go` | An issuing authority that the root has cancelled is not noticed. | Run, partly read | `fix(auth): an authority cancelled by the one above it refuses sign-in, signature and import…` |
| A5 | Should fix | `courtpkg/text.go` | A user with the ID `auditor-server` makes every later package with a hold fail, for ever. | Run | `fix(users): no user takes the name of the Auditor server, and its hold carries no user's…` |
| A6 | Should fix | `cms-verify` | A very small file can keep the program busy for minutes and use much memory. It never passes. | Run | `fix(verify): each kind of part has its own size bound, and a refused file is not unpacked…` |
| A7 | Should fix | `auditor/court.go` | The Auditor writes no entry of its own when it signs a statement of a case. | Read | `fix(auditor): the Auditor records each statement of a case that it signs, with the state…` |
| A8 | Minor | `auditor/court.go` | A hold placed while the statement is made can be missing from it. | Read | `fix(auditor): a hold placed while a statement is made is not left out of it (FR-ALR-05)` |
| A9 | Minor | `courtpkg/certificate.go` | After a change of analyst the certificate can name the first analyst as the expert for an item not examined. | Read | `fix(courtpkg): the certificate names no expert for an item that was not examined (FR-CRT-02)` |
| A10 | Minor | `api/court.go` | The entry of an export does not say which state of the case was given out. | Read | `fix(auditor): the Auditor records each statement of a case that it signs, with the state…` (in the log of the Auditor) |
| A11 | Minor | User guide, installation guide | They do not say that the root's fingerprint can come from the CCA itself, or that the paper must not travel with the package. | Read | `docs: where the root fingerprint comes from, and that the paper never travels with a court…` |

### Fixes of the code review
B1, B2, S1, S2 and S3 hold. B3 and S4 are fixed with M6.

### What resisted
- 744 single changes over every file of a package: none passed. All 24 mixtures of packages made before, during and after an amended report failed. A report taken out failed. Files made to crash the program or fill the disk were refused.

### Risks to accept
- An older package stays genuine. Only the time in the line `CHECKED:` shows its age.
- Every reader of a package sees the names of the officers who signed, their DSC certificates and the internal comments of the case.
- If the paper with the fingerprints is false, everything checked with it is worthless.

### Not checked
- The Windows program, a real token, a list of a real authority, the legal wording.

### After the fixes
The orchestrator read the changed rules for the lists and `cms-verify`, and all tests passed. The auditor did not run a second time.
- **Limit:** a list marked "only users" is refused too. No list of a real authority was tried. If the authority of the officers marks its lists so, nobody could sign after the list held runs out (REVIEW.md Q31).
- **Limit:** where no list of the root is held, a cancelled issuing authority is not noticed. The servers warn, and `cms-verify` prints a NOTE.
- **Limit:** the reports of a package are bounded one by one, not together. A small file full of zeros can keep `cms-verify` busy for long. It never passes.
- **Limit:** a list that is refused and lies in the folder of the lists stops the server from starting, with a message that names it.

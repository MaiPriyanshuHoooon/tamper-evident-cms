# M8 Court package: review record
Date: 2026-12-23 · Commits: `git log --grep='courtpkg\|verify\|revocation'` up to b563ba7 · SRS IDs: FR-MRK-03, FR-CRT-01 to FR-CRT-05, FR-ALR-05, FR-VER-01, FR-SIG-03
Scope: F8.1 to F8.7, read at commit b563ba7. Decisions D-57, D-61.

## Code review (code-reviewer, Opus 5.6): CHANGES REQUIRED
No cheating was found in the tests. "Run" means it was seen to happen.

| # | Severity | Where | Finding | Shown by | Fixed in |
|---|---|---|---|---|---|
| B1 | **Blocking** | `api/actions.go`, `api/setup.go`, `auditor/screens.go` | A good package fails when the officers' tokens do not hold the root certificate. The servers check the certificate up to the root but store only what the token sent. Records already saved cannot be repaired, so this must be right before the pilot. | Run | `fix(ledger): a block keeps the verified path from the signer to the root…` |
| B2 | **Blocking** | `cms-verify/package.go` | A ZIP with hidden content passes: a second false file that some programs unpack, a file in front of the first one, a comment on the ZIP. | Run | `fix(verify): a ZIP file is taken only in the layout the export makes…` |
| B3 | **Blocking** | `auditor/fullcheck.go` | An ordinary new list that withdraws a DSC with an earlier date holds the system for good. Same as B3 of M6. | Run | open (D-62, fixed with M6) |
| S1 | Should fix | `cms-verify/check.go`, `main.go` | "PASSED" does not name the case, the number of records or the time of the Auditor's statement. | Read | `fix(verify): the output names the case, the number of blocks…` |
| S2 | Should fix | `users/partial.go`, `cms-verify/check.go` | A person's older name can be put in place of the newer one and still pass. A changed certificate or role is caught. | Run | `fix(verify): the Auditor's statement names the user records of a package…` |
| S3 | Should fix | `auth/import.go` | When an authority has a new key under the same name, the warning about its old list disappears. | Run | `fix(auth): two keys of one authority name are two lists…` |
| S4 | Should fix | `auditor/checks.go`, `workflow/priority.go` | For each new record the Auditor reads the whole case again. A case with 900 comments took 155 seconds. This is why a very large case was slow. | Run | open (fixed with M6) |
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

## Security audit
Not run. It follows the fixes.

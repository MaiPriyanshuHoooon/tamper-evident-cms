# Whole system: code review and security audit (E.3)

Date: 2026-12-26 · Looked at: commit `b50abb4`

## Code review (code-reviewer): PASS, no blocking finding
| # | Severity | Finding | Result |
|---|---|---|---|
| C1 | Should fix | A log line that is sent again after an update raised a false alert | Fixed: only what came from the log is compared |
| C2 | Should fix | `make test` had no time limit of its own, so a long package was cut off after 10 minutes | Fixed: 60 minutes |
| C3 | Minor | A command kept before the marks existed was shown as "no migration" | Fixed: shown as "not recorded" |
| C4, C5 | Minor | Installation guide: tables after a restore from an earlier release, numbering, port 8449, list of tables | Fixed |
| C6 | Minor | `Auditor.Notices` and `workflow.CheckPackage` are used by tests only. No program uses the consistency proofs | Clause 8 says so for the proofs. The two functions stay: they do no harm, and removing them means changing tests |
| C7 | Minor | The main server's drill logged under the name of the Auditor | Fixed |

## Security audit (security-auditor): BLOCKED, then both blocking findings fixed
| # | Severity | Finding | Result |
|---|---|---|---|
| E1 | Blocking, with E2 | In a maintenance window a long or cut command, or one that makes a function, could pass without being noticed | Fixed: such a command is marked "not fully readable" and listed first; a cut one also raises an alert |
| E2 | Blocking, with E1 | The check of the add-only protection did not see rules, other triggers, child tables, row security or functions, so `sign_ins` and `files` could be changed unseen | Fixed: whatever the migrations did not make is reported |
| E3 | Should fix | The certificate said "the Lab Manager" also when an acting officer had accepted | Fixed: "acting for" |
| E4 | Minor | One sentence of the SDS on the live alert was not right | Fixed |

The orchestrator read the fix of E2. The fixes were not audited a second time by the security-auditor.

**Held in the audit:** a block of the ledger or a compared record cannot be changed unseen; the two-person rules; the rights of each role; no secrets in the history of the repository.

## Known limits
- One person with two DSCs can hold two accounts. The laboratory must check this when it gives out accounts.
- What a superuser of PostgreSQL changes inside PostgreSQL itself, and anything changed and undone between two checks, shows only in the command log. The full list is the `limit:` note in `server/internal/db/protect.go`.
- An extra extension, function or trigger in either database, for example one for monitoring, stops the server or holds the ledger. It needs a change of the program.
- A court package of a case that an acting officer accepted, made before E3 was fixed, does not match the certificate text of a newer verifier. No such package was given to a court.

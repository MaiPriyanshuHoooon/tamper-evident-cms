# M2 Identity: review record
Date: 2026-12-15 · Commits: 2b8792a..63f91bb · SRS IDs: FR-AUTH-01…04, FR-ADM-04, FR-SIG-01, FR-SIG-02, FR-LED-04 (users table), NFR-SEC-01
Scope: F2.1–F2.4, F2.7, F2.8 and M1 F1.6. F2.5/F2.6 wait for D-8 (ADR-017).

## Code review (code-reviewer, Opus): FAIL → blocking findings fixed
| # | Severity | file:line | Finding | Fixed in |
|---|---|---|---|---|
| B1 | Blocking | `users/project.go:196` | Two-person rule rested on the `actor` text: signatures only checked to be present, so one person could sign both steps under two names | `fix(users): bind user changes to verified DSC signatures; refuse case-carrying user blocks` |
| B2 | Blocking | `users/project.go`, `users.go:91` | A user block carrying `case` was accepted by Save but skipped by Rebuild → rebuilt table differs | `fix(users): bind user changes to verified DSC signatures; refuse case-carrying user blocks` |
| B3 | Blocking | `auth/revocation.go:119` | `chain[1]` assumed to be the issuer; a decoy intermediate with an empty list let a revoked certificate pass | `fix(auth): bind sign-in to the server challenge; check revocation against the verified issuer's newest list` |
| B4 | Blocking | `auth/revocation.go:128` | Any named stored list accepted, even an older one before the revocation | `fix(auth): bind sign-in to the server challenge; check revocation against the verified issuer's newest list` |
| B5 | Blocking | `auth/signin.go:213` | Sign-in challenge taken from the client: a captured challenge signature could be replayed | `fix(auth): bind sign-in to the server challenge; check revocation against the verified issuer's newest list` |
| N1 | Non-blocking | `auth/secrets.go:195` | Some failed sign-ins (load errors, user made inactive mid-sign-in) not recorded | open |
| N2 | Non-blocking | `api/api_test.go:83` | Role-matrix test repeats each route's own role list | open (before M3 endpoints) |
| N3 | Non-blocking | `api/api.go:369` | Error behind a 500 not logged | open |
| N4 | Non-blocking | `users/project.go:251` | Installation path reopens when no user is active | `fix(users): bind user changes to verified DSC signatures; refuse case-carrying user blocks` (D-9 tightened) |
| N5 | Non-blocking | `users/project.go:271` | The person being changed can sign one of the two steps; same certificate on two users | Decision D-10 |
| N6 | Non-blocking | `ledger/append.go` | Generic `Append` accepts `user.*`, so one bad block blocks all user changes | `fix(users): bind user changes to verified DSC signatures; refuse case-carrying user blocks` |
| N7 | Non-blocking | `users/users_test.go:422` | Rebuild test ignores `sessions`/`user_secrets` foreign keys | open |
| N8 | Non-blocking | `auth/secrets.go:149` | Empty or short TOTP secret accepted | `fix(auth): bind sign-in to the server challenge; check revocation against the verified issuer's newest list` |
| N9 | Non-blocking | `auth/signin.go:227` | Unknown user refused faster; recorded as `refused:password` | open (`limit:`) |
| N10 | Non-blocking | technical specification | FR-SIG-01/02 and FR-ADM-04 marked shipped too early | set back to planned |
| N11 | Non-blocking | `auth/dsc.go`, `auditlog.go` | KeyUsage not checked; zero key accepted; comment wording; proposals never expire | open |

Two test-setup faults found while fixing, corrected by the orchestrator with no assertion changed: the F2.7 expiry test stored its only revocation list after the receipt time (B4 makes such a list unusable), and the users test helper built a case-carrying block without `case_seq`.

## Security audit
Not yet run.

## User module review
Not yet: waiting for Priyanshu.

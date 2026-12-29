# M2 · Identity and signing

**Phase:** [Phase 1 · MVP](README.md) · **Build step:** B1 Ledger and sign-in

## What it is
Who may do what. Sign-in needs password, authenticator code and DSC certificate. Six roles, each allowed only its own actions. The signing program on the officer's computer asks for the PIN once per sitting and shows exactly what is signed.

## Where
- **Code:** `server/internal/auth/`, `server/internal/dsc/`, the signing program (chosen by ADR in F2.5)
- **Read first:** SDS §8 (signatures), §3.7 (sittings), §11, §12; ADR-008, ADR-014; `learn/02`, `learn/12`, `learn/13`, `learn/16`
- **Exit test:** Every endpoint × every role is tested; one person alone changing a certificate is refused.

## Features

Status: ⬜ not started · 🟡 in progress · ✅ done (tests run and passed) · ⛔ blocked (see `REVIEW.md` → Debug notes)

| Status | ID | Feature | SRS | Done when | Commit |
|---|---|---|---|---|---|
| ✅ | F2.1 | Users and the six roles: IO, Lab Manager, Team Lead, Analyst, Auditor, Super Admin | FR-AUTH-02 | Each user has exactly one role | `feat(auth): six roles and the users working-copy table` |
| ✅ | F2.2 | Sign-in: password (memory-hard hash) + authenticator code + DSC certificate check; no secrets in logs, URLs or errors | FR-AUTH-01, NFR-SEC-01 | Each factor missing or wrong is refused; logs hold no secret | `feat(auth): sign-in factor checks: Argon2id password, TOTP, DSC certificate and challenge` |
| ✅ | F2.3 | Deny-by-default role check on every endpoint; IO sees own cases, analyst own items | FR-AUTH-03 | Every endpoint × every role test passes | `feat(api): deny-by-default routes with role lists, database sessions and CSRF check` |
| ✅ | F2.4 | Every sign-in, including failures, in the audit log | FR-AUTH-04 | Failed and successful sign-ins are both recorded | `feat(auth): record every sign-in in the audit queue; encrypted TOTP secrets` |
| ✅ | F2.5 | Signing program (ADR first): shows what is signed, own file picker and fingerprints (taken out again by F5.38, ADR-063), PIN once per sitting, one click on “Sign” | FR-SIG-04, FR-SIG-05 | PIN never reaches the web page; a changed file is refused | `feat(signer): ask the Auditor for the receipt of each signed record, check it and warn after 5 minutes (FR-SIG-04)` |
| ✅ | F2.6 | Token locks after 30 minutes idle with the officer still signed in; sign-out or token removal ends the sign-in | FR-AUTH-05 | Next signature after idle asks for the PIN again | `fix(signer): a left page leaves nothing to unlock, and token removal ends the web sign-in (FR-AUTH-05)` |
| ✅ | F2.7 | Certificate chain and newest revocation list kept with each signature; signature checked as at the time of the Auditor's receipt | FR-SIG-01, FR-SIG-02 | A signature still verifies after its certificate expires (receipt check tested in M6) | `feat(auth): keep chain and revocation list with each signature; check as at receipt` |
| ✅ | F2.8 | Two-person change of users, roles and certificates: Super Admin proposes, Lab Manager confirms | FR-ADM-04 | One person alone is refused; both steps are blocks | `feat(users): two-person user changes as ledger blocks; users table rebuilt from blocks` |
| ✅ | F2.9 | A forgotten password or a lost authenticator is replaced in two steps by two persons; the officer then sets new ones with the DSC | FR-ADM-04, FR-AUTH-01 | One person alone is refused; the old password and code stop working | `feat(auth): a password or authenticator is reset by two persons and set again with the DSC (F2.9, FR-ADM-04, FR-AUTH-01, ADR-042)` |
| ✅ | F2.10 | An officer sets a new password (with DSC and authenticator) or a new authenticator (with DSC and password) alone (D-75) | — | Works with the two other factors; refused with only one | `feat(auth): an officer sets a new password or authenticator alone with the two other factors (F2.10, FR-AUTH-01, D-75)` |

## Module review
- Code review: first parts passed (`docs/08-reviews/M2-identity.md`); the finished module: one blocking finding, fixed; PASS
- Security audit: 2026-12-24, one blocking finding, accepted as a risk with an alert (Q40); the others fixed on 2026-12-25 ([record](../../docs/08-reviews/M2-identity.md)). F2.10 was reviewed and audited with the features added later ([record](../../docs/08-reviews/added-features.md))

## Notes
- The officer is told of a change of the own account at the next sign-in, and the Auditor sees every change of a user (FR-ADM-04).
- **ADR-017 was accepted on 2026-12-22** (D-8, Q1). F2.5 is built in parts: the token layer (`server/internal/token`) and the program (`server/internal/signer`, `cmd/cms-signer`) are done. The sign-in endpoints are built (`feat(auth): sign-in endpoints with limits and a permanent sign-in record`), and the real program signed in to them with a software token. The step 10 check came with F6.15. Receipts, the 5-minute warning and the end of the sign-in when the token is removed came on 2026-12-24. **Never tried with a real token:** how its driver tells of removal and insertion.
- F2.4: sign-ins go to `audit_queue` (sending to the Auditor's `audit_log` is M6). The three parts left open then are built: a sign-out is recorded, the key file is loaded at start, and the newest revocation list is checked at sign-in.
- F2.3 built the route table, role check, sessions and CSRF check. "IO sees own cases, analyst own items" is checked per case and item, so it comes with the case and item endpoints (M3, M4), each with a test. Sessions end after 2 hours idle or 12 hours in all (D-11, Q7).
- F2.2 built the factor checks as pure functions (`auth.SignIn`). The endpoint, the limits and the permanent sign-in number came on 2026-12-22 (D-35).
- Build M1 F1.6 (`project(blocks) → rows`, drop and rebuild gives identical tables) together with F2.8: the user blocks are the first actions it projects (D-6).
- **F2.9 was added on 2026-12-24** (REVIEW.md Q12): without it an officer who forgets the password or loses the phone is locked out for good. Built with the safest rule until the question is answered.

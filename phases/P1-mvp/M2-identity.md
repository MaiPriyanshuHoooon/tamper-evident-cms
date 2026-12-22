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
| 🟡 | F2.5 | Signing program (ADR first): shows what is signed, own file picker and fingerprints, PIN once per sitting, one click on “Sign” | FR-SIG-04, FR-SIG-05 | PIN never reaches the web page; a changed file is refused | `feat(signer): signing program shows the content, asks for the PIN once and signs per click` (first part) |
| 🟡 | F2.6 | Token locks after 30 minutes idle with the officer still signed in; sign-out or token removal ends the sign-in | FR-AUTH-05 | Next signature after idle asks for the PIN again | `feat(signer): signing program shows the content, asks for the PIN once and signs per click` (first part) |
| ✅ | F2.7 | Certificate chain and newest revocation list kept with each signature; signature checked as at the time of the Auditor's receipt | FR-SIG-01, FR-SIG-02 | A signature still verifies after its certificate expires (receipt check tested in M6) | `feat(auth): keep chain and revocation list with each signature; check as at receipt` |
| ✅ | F2.8 | Two-person change of users, roles and certificates: Super Admin proposes, Lab Manager confirms | FR-ADM-04 | One person alone is refused; both steps are blocks | `feat(users): two-person user changes as ledger blocks; users table rebuilt from blocks` |

## Module review
- Code review: not run
- Security audit: not run

## Notes
- Technical specification: FR-SIG-01, FR-SIG-02 and FR-ADM-04 stay *planned* until wired in end to end (code review N10): attaching the chain and list at signing waits for F2.5; the receipt check is wired in M6; telling the officer and the Auditor of a user change comes with notifications.
- **ADR-017 was accepted on 2026-12-22** (D-8, Q1). F2.5 is built in parts: the token layer (`server/internal/token`) and the program (`server/internal/signer`, `cmd/cms-signer`) are done. Left: the sign-in endpoint, which issues the challenge in the fixed form; receipts, the 5-minute warning and the step 10 check (M6); ending the web sign-in when the token is removed (F5.4). The sign-in HTTP endpoint waits with them, because the signing program signs the sign-in challenge.
- F2.4: sign-ins go to `audit_queue` (sending to the Auditor's `audit_log` is M6). Open: an unknown user is refused faster than a wrong password (timing could show which IDs exist) — fix in the M2 review or with brute-force limits; the TOTP key file loading at start is still to build.
- F2.3 built the route table, role check, sessions and CSRF check. "IO sees own cases, analyst own items" is checked per case and item, so it comes with the case and item endpoints (M3, M4), each with a test. Sessions end after 2 hours idle or 12 hours in all (D-11, Q7).
- F2.2 built the factor checks as pure functions (`auth.SignIn`). Still to come: storing `user_secrets` (password hash, TOTP secret encrypted, last TOTP step), the sign-in endpoint and session (F2.3), the audit event (F2.4), how the signing program sends the certificate chain and signed challenge (F2.5), revocation lists (F2.7), and brute-force limits per account and per IP (SDS §12).
- Build M1 F1.6 (`project(blocks) → rows`, drop and rebuild gives identical tables) together with F2.8: the user blocks are the first actions it projects (D-6).

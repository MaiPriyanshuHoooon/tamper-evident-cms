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

## Security audit (security-auditor, Opus): FAIL
Scope: `git diff e706600..HEAD -- server/` (up to 723eb3f). `make test` was run once after the audit: all Go packages and the web test passed. Three attack tests proved S1–S3. They were scratch files, deleted afterwards, and no production code was changed.

| # | Severity | file:line | Finding and attack | Fixed in |
|---|---|---|---|---|
| S1 | Blocking | `users/project.go:107`, `:147` | **Installation proposals get round the two-person rule, both during installation and after it.** (a) Any role may propose its own record during installation, not only the Super Admin and Lab Manager as D-9 says. Proven: X proposes herself as `auditor` and Y proposes himself as `super_admin`; X confirms Y. That makes an active Super Admin with no Lab Manager involved. One person holding two DSCs can do this alone. (b) An installation proposal stays open for ever, and confirming it later does not check its proposer. Proven: during installation `u-ghost` proposes herself as `analyst`. After installation the Lab Manager alone confirms it, and the account is created although no Super Admin ever proposed it (FR-ADM-04). If the ghost is the Lab Manager's second DSC, one person has made an account. Fix: allow self-proposals only for `super_admin` and `lab_manager`. When installation ends, close every installation proposal that is not part of the D-9 bootstrap set. Or, after installation, require the proposer to be an active user who holds the proposer role. | `fix(identity): close security audit S1-S3, S5, S8` (D-9, D-11) |
| S2 | Blocking | `users/users.go:61`, `:82` | **Rebuild projects user blocks without checking their signatures.** `Project` compares only the fingerprint of `Certs[0]`, and the certificates are public. Proven: anyone who can insert into `ledger_blocks` (the `cms_app` INSERT grant, or `ledger.AppendChecked` with a nil check) adds a `user.proposed` and `user.confirmed` pair. The pair names the real Super Admin and Lab Manager certificates but carries junk signatures. After `DELETE FROM users` and `Rebuild`, `u-evil` is an active user. Rebuild is the recovery path for a working copy suspected of tampering, so it puts the forgery back. This breaks "signatures verified on read". Fix: Rebuild runs `auth.CheckSignature` for every user block against the registered certificate, at the block's receipt time (or `saved_at` until M6). | `fix(identity): close security audit S1-S3, S5, S8` (D-9, D-11) |
| S3 | Blocking | `auth/session.go:89-93`, `db/migrations/0004_sessions.sql` | **Sessions never expire.** `Lookup` accepts any stored token whatever its `created` or `last_seen` time. A cookie stolen once works until the user signs out or is made inactive. Ending the session when the token is removed depends on F2.6, which is blocked (D-8), so nothing ends a session on the server side today. Fix: enforce a server-side lifetime (absolute, and idle by application use) in the `Lookup` query, with the values set by the owner. | `fix(identity): close security audit S1-S3, S5, S8` (D-9, D-11) |
| S4 | Non-blocking | `auth/signin.go:65` | Sign-in does not check revocation lists. A DSC that the CA has revoked (lost or stolen token) still passes the certificate factor; password and code are still needed. Saving a user block does check revocation (`users.go:44`). Wire `CheckNotRevoked` with the issuer's newest list into `SignIn`, or record why sign-in is exempt. | open |
| S5 | Non-blocking | `ledger/append.go:52` | `AppendChecked` is exported and writes `user.*` blocks when `check` is nil. The N6 guard is in `Append` only. Refuse `user.*` with a nil check inside `AppendChecked`. | `fix(identity): close security audit S1-S3, S5, S8` (D-9, D-11) |
| S6 | Non-blocking | `auth/revocation.go:155` | Only lists issued by the receipt time are used. A later list that dates a revocation before the receipt (key compromise) is never consulted. A signature made with a compromised key before the CA published the list stays valid for ever. This follows SDS §8 ("newest list the Auditor then held"). Suggest raising an Auditor alert when a later list revokes with a time earlier than a receipt. | open (design) |
| S7 | Non-blocking | `auth/revocation.go:54-57`, `:71` | `NewestAt` treats the newest signed list as complete. A partitioned list (Issuing Distribution Point) or a delta list from the same issuer would hide a revocation that sits in another partition. Lists are also matched by `Subject.String()`, not raw bytes; this fails closed. Refuse lists that carry IDP or delta-CRL extensions until they are supported. | open |
| S8 | Non-blocking | `users/project.go:147` | At confirmation the proposer is checked to be active, but not to still hold the role needed to propose. A demoted Super Admin's open proposals stay confirmable. | `fix(identity): close security audit S1-S3, S5, S8` (D-9, D-11) |
| S9 | Non-blocking | `users/project.go:214-226` | "One person, one account" compares certificate fingerprints only. One officer with two DSCs (a renewal, or a second CA) can hold two accounts and sign both steps. Consider comparing the certificate subject's identity attributes. Related: D-10. | open |
| S10 | Non-blocking | `users/users.go:20` | `savedAt` from the caller becomes the time used for certificate dates and revocation. The caller must use the server clock, never a value from the client. State this where the M3 save pipeline calls it. | open |
| S11 | Non-blocking | `auth/secrets.go:94`, `:137-138` | A refused sign-in records the user ID exactly as typed. If an officer types a password into the ID field, the password goes into the audit queue and then the ledger (NFR-SEC-01). Record an unknown ID as unknown, or record its hash. | open |
| S12 | Non-blocking | `0005_user_secrets_audit_queue.sql:24`, `0003_users.sql:16` | `cms_app` may DELETE queued audit events before they reach the Auditor, and may UPDATE `users` (role, active) without a block. Both are working-copy rights by design. M6 must forward the queue promptly, and must compare `users` with the projection, or these changes go unseen. | open (M6) |
| S13 | Non-blocking | `auth/secrets.go:19-22`, `auth/dsc.go:42` | Still open from earlier: no brute-force limits (each attempt costs 64 MiB of Argon2id); unknown user IDs are refused faster; the leaf KeyUsage is not checked. All must be closed before the sign-in endpoint is opened. | open |

Checked and found sound: content and envelope parsing (canonical form, duplicate keys refused, exact key names, no case folding of keys); the challenge is bound to the server's value; TOTP replay is refused atomically (`totp_last_step` compare-and-set); the TOTP secret is under AES-256-GCM with the user ID as associated data; only token hashes are stored; the CSRF check covers every non-GET route; routes are deny-by-default; the revocation issuer comes from the verified path (B3), with a signature check on each list; `Append` refuses `user.*`; the ledger tables are add-only by trigger and by grants.

**Verdict: FAIL.** S1, S2 and S3 are blocking.

**Fixes (S1, S2, S3, S5, S8), run with `make test`, all Go packages and the web test passing:**
- S1: installation lasts until an active Super Admin, Lab Manager and Auditor exist. A self-proposal is allowed only for `super_admin` and `lab_manager`. After installation, confirming any proposal needs its proposer to be an active user whose current role may still propose that change. The old exemption for installation proposals is removed.
- S2: `users.Rebuild` takes the roots and revocation lists and runs `auth.CheckSignature` on every user block at its `saved_at`. Save and Rebuild share one path (`project` returns the registered certificate of each block). A failure returns `ErrRefused` and nothing is written.
- S3: `auth.SessionMaxAge` (12 h) and `auth.SessionIdle` (2 h) are enforced in the `UPDATE ... WHERE` of `Sessions.Lookup`, so an expired session is refused and not refreshed.
- S5: `ledger.AppendChecked` with no check refuses `user.*` like `Append`.
- S8: covered by the S1 confirmation rule (proposer role is checked again at confirmation).

### Re-audit of dbe1b4b (security-auditor, Opus): FAIL
Scope: `git diff 723eb3f..dbe1b4b -- server/`. The earlier attacks were run again as scratch tests against HEAD, with new attacks on the installation end condition and on the signature check in Rebuild. The scratch tests were deleted afterwards and no production code was changed. `make test` was run once afterwards: all Go packages and the web test passed.

Earlier findings, checked again:
| # | Result |
|---|---|
| S1a | Closed. An `analyst` self-proposal is refused. |
| S1b | Closed. A `lab_manager` self-proposal left open after installation, then confirmed by the Auditor, is refused because its proposer is not active. |
| S2 | Closed. Junk signatures with the real certificates: Rebuild refuses with an ECDSA verification failure and writes nothing. |
| S3 | Closed by reading the code: the absolute and idle limits are in the `WHERE` of the `UPDATE` (`auth/session.go:101`), so an expired row is neither returned nor refreshed. The new session tests cover it. |
| S5 | Closed. `AppendChecked(…, nil)` refuses `user.proposed`. |
| S8 | Closed. A Super Admin demoted to analyst: their open proposal is refused. |

New findings:
| # | Severity | file:line | Finding and attack | Fixed in |
|---|---|---|---|---|
| R1 | Blocking | `users/project.go:170`, `:183`, `:238` | **Installation now stays open across several confirmations. During it, anyone who names themselves can confirm accounts with no proposer check, and the real ceremony then finishes normally, so the extra account is easy to miss.** Proven, while the real officers are partway through the D-9 sequence: outsider X names himself `super_admin`, Y names himself `lab_manager` (two DSCs, one person). X proposes analyst `u-w`, and Y confirms it. The confirmation is accepted because during installation the actor needs only to be named (`:238`) and the proposer is not checked (`:170`). The ceremony then completes (`:183`), and `u-w` stays active although X and Y never became users. One person has made an active account, against FR-ADM-04 and against D-9's own rule that proposals from people who never became active cannot be confirmed. Before dbe1b4b, this confirmation would have ended installation at once and broken the real ceremony, which would have been noticed; the new end condition makes it silent. Fix (one option): during installation accept only proposals whose record role is `super_admin`, `lab_manager` or `auditor`. When installation ends, refuse the block if any account confirmed during installation was proposed or confirmed by a named actor who is not then active. | open |
| R2 | Non-blocking | `users/project.go:183` | The order of confirmations decides who ends installation. Proven: the Auditor confirms an outsider's `lab_manager` self-proposal while installation is open. The Auditor then confirms the real Super Admin, which ends installation, and the real Lab Manager's proposal is refused afterwards because its proposer is not active. This needs the Auditor's signature, so it is a ceremony hazard and not a one-person attack. D-9 should require that the confirmation screen names the proposer. Related accepted risk, confirmed by test: one person with three DSCs can complete installation alone and lock out the real installers (D-9 "Risk"). | open (D-9) |
| R3 | Non-blocking | `users/project.go:62-63` | Rebuild checks each signature at the block's own `saved_at`, and whoever writes the block sets that value. A forger holding a revoked or expired private key could back-date `saved_at` into the certificate's valid period. Rebuild must use the Auditor's receipt time once M6 provides it, as S10 and FR-SIG-02 already say. | open (M6) |
| R4 | Non-blocking | `ledger/append.go:47-55` | The S5 guard applies only to a nil check. Any caller that passes a check which accepts everything still writes `user.*` blocks. It is safe today because only `users.Save` passes a check; keep it that way. | open |

**Re-audit verdict: FAIL.** R1 is blocking: one person can create an active account during the installation window.

### Second re-audit of 7a53c94 (security-auditor, Opus): PASS
Scope: `git diff b88bcbd..7a53c94 -- server/`. I re-ran the R1 attack and tried new attacks on the end condition: interleaving with the real ceremony, and an installer made inactive in the same ceremony. All were scratch tests, deleted afterwards, and no production code was changed. `make test` was run once afterwards: all Go packages and the web test passed.

| # | Result |
|---|---|
| R1 | Closed. During installation an `analyst` record is refused. An outsider pair (X names himself `super_admin`, Y names himself `lab_manager`) can still confirm an `auditor` record W, but the block that would end installation is then refused, because X and Y took part and are not active (`users/project.go:193`). Nothing ends installation silently. |
| Ordering | No silent route found. An outsider with three DSCs who interleaves with the real ceremony leaves two Lab Managers that cannot both become active by one block. The real final block and the outsider's final block are both refused. An outsider set completed before any real confirmation is the hijack D-9 already accepts, and it is loud: the real proposals are then refused. |

New findings:
| # | Severity | file:line | Finding and attack | Fixed in |
|---|---|---|---|---|
| R5 | Non-blocking | `users/project.go:149`, `:193` | **Installation can stall for ever, and it fails closed.** Proven three ways: the R1 outsider pair; the interleaving above; and a Super Admin record confirmed with `active: false` by mistake. Each time, every later block that would end installation is refused. The "one installation proposal per user_id" rule (`:149`) blocks the obvious repair (proposing X or the Super Admin again). The only remedy is a new ledger. Meanwhile, records already confirmed (for example the outsider's Auditor W) are active rows in `users`. Nothing is hidden, because the blocks show who signed. But D-9 should state that a stalled installation means discarding the ledger and installing again before go-live, and that installation runs with only the installers able to reach the server. Optional: refuse sign-in until installation has ended. | open (D-9) |

**Second re-audit verdict: PASS.** No blocking finding remains open. The non-blocking findings S4, S6, S7, S9–S13, R2–R5 stay open as listed.

## User module review
Not yet: waiting for Priyanshu.

## Since then (2026-12-22)
`feat(auth): sign-in endpoints with limits and a permanent sign-in record` addresses N9, S11 and, in S13, the limits and the unknown user. The KeyUsage part of S13 and S4 (revocation lists at sign-in) stay open. The M2 re-audit confirms this.

## Review of the finished module (code-reviewer, Opus 5.6): CHANGES REQUIRED (read at 988e54b, 2026-12-24); all eleven findings fixed, PASS after the fixes
It covers the signing program, the token layer, and what changed since the first review. "Run" means it was seen to happen.

| # | Severity | Where | Finding | Shown by | Fixed in |
|---|---|---|---|---|---|
| C1 | **Blocking** | `signer/program.go`, `web/src/signer.ts`, `api/setup.go` | A file that takes more than 10 minutes to read can be neither picked nor signed. A 500 GB image takes about an hour, so step 6 cannot be finished for an ordinary disk. | Run | `fix(signer): a large file can be picked and signed: no expiry while it is read, one reading…` |
| C2 | Should fix | `web/src/signer.ts` | After a page is loaded again, signing out does not end the sitting of the program. The token stays unlocked until 30 minutes idle. | Run | `fix(signer): signing out tells the program also after a reload and from a second tab (M2 C2)` |
| C3 | Should fix | `signer/program.go`, `api.go`, `web/src/App.tsx` | One error of the token's driver signs the officer out, with the false message that the token was removed. | Run | `fix(signer): a driver error locks the token and ends the sign-in only if it lasts, in its…` |
| C4 | Should fix | `signer/window.go` | On a shared computer one officer can put aside the receipt warning of another. | Run | `fix(signer): only the signer puts a receipt warning aside, a list not saved is tried again,…` |
| C5 | Should fix | Technical specification, FR-ADM-04 | "The officer and the Auditor are told" of a user change is marked shipped but not built. | Read | `feat(users): the officer is told of a change to the account at the next sign-in, the…` |
| C6 | Minor | `signer/receipts.go` | A list of signed records that could not be saved is not tried again. | Run | `fix(signer): only the signer puts a receipt warning aside, a list not saved is tried again,…` |
| C7 | Minor | `token/token.go` | A token exchanged between two looks is not seen as removed. Nothing false can be signed. | Run | `fix(token): another token put in between two looks counts as removal (M2 C7)` |
| C8 | Minor | `cmd/cms-signer/main.go` | The 30 idle minutes stop while the computer sleeps (Linux). | Read | `fix(signer): the idle minutes count the time the computer sleeps, and a clock set back…` |
| C9 | Minor | `web/src/signin.tsx` | "Cancel and start again" while the sign-in is checked does not cancel it. | Read | `fix(web): cancelling a sign-in while the server checks it locks the token and ends the…` |
| C10 | Minor | `signer/receipts.go` | A small entry for each signature is kept until the program stops. | Read | `fix(signer): only the signer puts a receipt warning aside, a list not saved is tried again,…` |
| C11 | Minor | Phase file, this record, SDS §12 | Three statements are out of date. | Read | `docs(signer): large files, sign-out, token faults, account change notice and the SDS…` |

### The findings left open before
- **Closed since:** N1, N2, N9, S4, S6, S7, S10, S11, S12, S13, KeyUsage of N11, R3 (at the Auditor).
- **Open:** N3 (a session look-up that fails is not logged), N7 (`users.Rebuild` on a used system; no program calls it), N11 (a key of zeros is accepted; proposals never expire), S9 (one person with two DSCs), D-10, R2 (the installation page does not show who proposed).
- **Accepted:** R4, R5 (D-9).

### What is good and must stay
- The bytes shown are the bytes signed. A click acts only on the request it was shown with, once. The PIN is in no address, answer or log. Receipts are checked against the exact signed bytes. No old test of the signing program was weakened.

### Not checked
- A real token, real sleep, Windows, `users/acting.go` (it belongs to M10).

### After the fixes
The orchestrator read the changed code, and all tests passed. No existing test was changed. The code reviewer did not run a second time.
- **Also fixed:** N3 and the key of zeros of N11, and R2 (the installation page names the proposer).
- **Tried with a file of 480 GiB:** it was read once in 19 minutes and signed without a second reading. The token and the server were stand-ins, and this was before the last two changes of this work.
- **For the security audit of the finished M2:** `item.mismatch` carries the fingerprint of a file that the officer holds, but is not in the list of actions whose files the signing program must have read itself (`signer/content.go`, `fileActions`; SDS 11).
- **Limits:** a file whose reading took long is checked by size and time of change only (D-66). A reading of more than 2 hours ends the web sign-in, and the file must be picked again. A deactivated officer cannot sign in and so is not told of that change. After a DSC is renewed, a receipt warning of the old one cannot be put aside.

## Security audit of the finished module, F2.1 to F2.9 (security-auditor, Opus 5.6): S1 accepted by Priyanshu (Q40), the others fixed (read at 8e06491, 2026-12-24)
S2 to S9 were fixed on 2026-12-25. Of S1 the alert is built; the rest is an accepted risk (Q40).

| ID | Severity | Where | Finding | How | Fixed in |
|---|---|---|---|---|---|
| S1 | **Blocking** | `users/project.go`, `auditor/accounts.go` | The Super Admin and the Lab Manager together can become the Auditor, also on the Auditor server: by a new certificate and a reset of the present Auditor, or by adding a second one. No alert is raised. FR-ADM-05 asks for a third person, the administrator of the Auditor server. | Run | `feat(auditor): every change to the record of an Auditor is an alert on the Auditor server (M2 audit S1)` (the alert only; the risk is accepted, Q40) |
| S2 | Should fix | `users/changes.go`, Auditor's page, `api/accountchange.go` | A replaced certificate is not named as such in the lists and raises no alert. | Run | `feat(users): a replaced certificate is named with its fingerprint, and with a reset within 7 days is an alert (M2 audit S2)` |
| S3 | Should fix | `users/users.go`, `auditor/accounts.go` | An open session goes on after the certificate was replaced, and works again when a deactivated user is activated within its time. | Run | `fix(auth): a change of certificate, role or activity ends the open sessions on both servers (M2 audit S3)` |
| S4 | Should fix | `signer/content.go` | The signing program does not compare the files of `item.mismatch` with those picked, and signs actions it does not know. | Run | `fix(signer): the files of a fingerprint mismatch are compared with those picked, the registered value is shown as not checked (M2 audit S4)`, `fix(signer): an action the program does not know is not signed (M2 audit S4)` |
| S5 | Should fix | `api/accountchange.go` | The officer is told only of the last change of the account. | Run | `fix(users): the officer is told of every change of the account since the sign-in before, with its block (M2 audit S5)` |
| S6 | Minor | `api/limits.go` | About 200 addresses can fill the store of sign-in challenges and stop all sign-ins. | Read | `fix(api): IPv6 addresses count by /64 and a full store of challenges drops the oldest of the busiest address (M2 audit S6)` |
| S7 | Minor | `api/setup.go` | The owner of the database with the officer's DSC can open a second first set-up by deleting a row, and no alert follows. | Run | `feat(auditor): a second account set-up with no new reset is an alert (M2 audit S7)` |
| S8 | Minor | `signer/view.go` | A blank character (U+2800) looks like a space in the signing window. | Run | `fix(signer): printable characters that look blank are shown as their codes (M2 audit S8)` |
| S9 | Minor | `api/setup.go` | The person who confirms a change does not see the user ID. | Read | `fix(users): a confirmation of a change shows the user ID (M2 audit S9)` |

**Smallest fix for S1, as proposed:** on the Auditor server, a set-up needs a one-time release for that user and certificate, given by its administrator with a command on that machine, for a first set-up, after a reset and after a new certificate. It is written to that server's audit log. Every change of an Auditor's record raises an alert.

**Decision of Priyanshu, 2026-12-25 (Q40):** only the alert is built, not the release. The takeover by two administrators stays possible and is a known, accepted risk. FR-ADM-05 is met in part only.

**For S4:** the registered fingerprint in `item.mismatch` matches no picked file by its nature. It is to be shown as "not checked by this program", not refused.

**What holds:** one person alone cannot reset, and neither can the person concerned; the 24 hours hold; old rows are refused; codes and challenges cannot be used twice; every address has a role, a CSRF and an origin check; administrators reach no case record; certificates are checked in full.

**Not checked:** a real DSC token, Windows, the lists of a real authority, a hold released by a taken-over Auditor from end to end, `put-back` together with a reset.

### After the fixes (2026-12-26)
- F2.10 (an officer resets one factor alone) was built after this audit. It is looked at with the other new parts.
- For that audit: on the Auditor server the officer signs only a challenge, whose text names the server and not the action. The owner of the Auditor's database could put an old row back; only its audit log shows the change (ADR-042).
- S6, a rest: 10,000 addresses with one challenge each still fill the store.

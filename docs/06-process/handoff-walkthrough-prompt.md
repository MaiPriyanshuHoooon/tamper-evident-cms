# Hand-off prompt: build the feature walkthrough (for the MacBook session)

Paste everything below the line into Claude Code on the MacBook, in the root of this repository.

---

You are continuing work on the Tamper-Evident Case Management System in this repository. Until now a cloud session built it on its own while I (Priyanshu, the owner) was away. I am now available. **I want to review, understand and debug every feature myself.** Your first job is to build a walkthrough that lets me do that. After it is done, keep building the remaining features, and keep the walkthrough up to date with every new one.

## 0. Get up to date first
1. `git pull origin main`. All work is on `main` and is pushed.
2. Read `CLAUDE.md` in full. It is the rulebook and it wins over everything else. Then read `REVIEW.md` → *Where we are*, *Decisions to confirm* and *Module reviews*, and `phases/README.md`.
3. The M3 security audit is done and recorded: **FAIL**, with three blocking findings (S1–S3). They are not fixed yet. See §1 and `docs/08-reviews/M3-intake.md` → *Security audit*.
4. **Test setup on the Mac.**
   - `tools/test-db.sh` uses Docker when a Docker daemon is running. Otherwise it uses a local PostgreSQL 16 (`brew install postgresql@16` and put its `bin` folder on `PATH`).
   - Go 1.26 and Node are needed.
   - `make test` runs everything. Run it once and see it pass before you change anything.

## 1. Where the work stands (context from the cloud session)
- **Stack:** a Go server in `server/` (module `github.com/MaiPriyanshuHoooon/tamper-evident-cms/server`), PostgreSQL 16 through `database/sql` with pgx/v5, and React + TypeScript in `web/`, which is only scaffolded so far. Standard library first. The only extra Go dependency is `golang.org/x/crypto/argon2` (D-7, ADR-016).
- **Packages in `server/internal/`:**
  - `ledger`: canonical JSON, the block envelope, block code = SHA-256, `Append`/`AppendChecked` under an advisory lock.
  - `merkle`: RFC 6962 tree, inclusion and consistency proofs.
  - `db`: migrations 0001–0012, database roles (cms_owner, cms_app, cms_auditor_ro, cms_backup, cms_emergency) and add-only triggers.
  - `auth`: Argon2id passwords, TOTP, sign-in bound to a server challenge, sessions (12 h maximum, 2 h idle), certificate chain and revocation lists, `CheckSignature` as at the time of receipt.
  - `auditlog`: sign-in audit log.
  - `users`: six roles, two-person user changes, the installation rule, `VerifiedHistory`.
  - `storage`: write-once file store named by SHA-256.
  - `cases`: case details, documents, the queue, items and conditions, Part A checks, and `Register` (one DSC-signed `case.registered` block) plus `Rebuild`.
  - `secrets`: lock PIN sealed with AES-256-GCM, bound to its item.
  - `netcheck` and `api`.
- **Modules done:**
  - **M0 foundation:** ✅.
  - **M1 ledger:** F1.1–F1.6 ✅. F1.7 (corrections) is not built yet.
  - **M2 identity:** F2.1–F2.4, F2.7 and F2.8 ✅. The code review is fixed and the security audit passed after two re-audits. F2.5 and F2.6 are ⛔ waiting for my decision **D-8** (signing program, ADR-017).
  - **M3 intake:** F3.1–F3.10 ✅. The code review failed with B1 and B2; these and N1–N3, N5 and N7 are fixed in `fix(cases): close M3 review B1, B2, N1–N3, N5, N7`.
  - **The M3 security audit FAILED.** These three blocking findings are **not fixed yet**:
    - **S1** (`storage/storage.go`, migration 0007): a `files` row inserted first can point a fingerprint at another path. `Put` returns that row without comparing it, and `Open` never re-hashes. Proposed fix:
      - a migration adding `CHECK (path = encode(sha256,'hex'))`
      - `Put` returns `ErrMismatch` when the stored row differs from what it wrote
      - `Open`/`Verify` build the path from the fingerprint
      - `Open` hashes while it streams and returns `ErrMismatch` at the end
      - `AllowedTypes` becomes unexported
    - **S2** (`cases/register.go` Rebuild): no chain check, so a row whose `n`, `prev`, `code` (= SHA-256 of the envelope) or `action_id` contradicts its envelope is accepted. Proposed fix: one chain check in `ledger`, called by both `cases.Rebuild` and `users.VerifiedHistory`/`users.Rebuild`.
    - **S3** (`cases/items.go`, `register.go`): condition photographs are fingerprints with no algorithm name. Proposed fix: `{"alg":"SHA-256","sha256":…}` like documents, and any other alg refused. Blocks are permanent, so fix the format before any real registration.
  - Non-blocking: S4–S10 and code review N4 and N10.
    - **S4 must be settled in M4:** `Reveal` must decrypt only inside `AppendChecked`, after its signed block is in the transaction.
- **Next:** fix S1, S2 and S3. For each, the `test-writer` writes failing tests first (the audit record names the test for each), the `executor` makes them pass, and each fix is its own commit. Then re-run the `security-auditor` on M3 and record the result. Then M4 workflow (`phases/P1-mvp/M4-workflow.md`), then M1 F1.7.
- **Decisions D-1 to D-14** are in `REVIEW.md` → *Decisions to confirm*. They are waiting for me; walk me through them when I ask.
- **Known open security items** that must be closed before the sign-in endpoint is built: M2 S4, S6, S7, S9–S13 (brute-force limits, timing, KeyUsage). The 10 GB hashing test is run by hand only.

## 2. The task: a walkthrough of every feature
Do this first, before the S1–S3 fixes, so I can review the code as it is now. Make the S1–S3 fixes after I have read the M3 walkthrough, and update the walkthrough files they touch in the same commits.

Make a new top-level folder `walkthrough/` that mirrors `phases/`. Use one folder per phase, one folder per module and **one file per feature**:

```
walkthrough/
  README.md                          index: every feature, its status, link to its file
  P1-mvp/
    M0-foundation/F0.x-<short-name>.md
    M1-ledger/F1.1-canonical-json.md
    M1-ledger/F1.2-block-code.md
    ...
    M2-identity/F2.7-revocation-lists.md
    M3-intake/F3.10-case-registration.md
```

Write a file for every feature marked ✅ in `phases/`. For a ⛔ or not-yet-built feature, write no file; list it in the README as "not built". Each file has exactly these parts:

**Part 1: The algorithm**
- What problem the feature solves, in two or three plain sentences, with the SRS ID(s).
- The algorithm, step by step, as a numbered list. Follow the order in which the code really runs, not the order in which the spec describes it.
- Short pseudo-code where it helps.
- The rules it enforces and what it refuses, each with the error it returns.
- The data it reads and writes: tables, ledger actions and the envelope fields used.
- Why it is built this way. Link the ADR, the decision (D-n) or the review finding behind it.
- Link the `learn/` file for the concept if there is one; do not repeat it.

**Part 2: Where it lives in the code**
- A table of every function, type, migration and test involved, with `file:line`. Give each entry a one-line note of what it does.
  - Production code first, then migrations, then tests, naming the test functions that prove each rule.
- **Callers:** who calls the feature's main functions, so I can follow the flow in and out.
- **How to debug it:** the exact command to run only this feature's tests (`go test -run '<regex>' ./internal/<pkg>`), with the test database URL. Also where to put a breakpoint or a print to see the algorithm work, and which database query shows its rows.
- **Known limits and open findings:** the `limit:` comments in its code, and any open review or audit finding (from `docs/08-reviews/`) that touches it.
- **Optimisation notes:** anything you see that could be faster or simpler (N+1 queries, whole-file loads, repeated parsing). Mark each one *suggestion*. Do not change code for these; I will decide.

Rules for writing it:
- **Read the code, not your memory or this prompt.** Every `file:line` must be checked against the current code: run `grep -n` and put in the line number it returns. Any line number that was not checked is wrong.
- Save tokens as `CLAUDE.md` §2a says.
  - Use the `reader` agent (Haiku) to find things.
  - Use one Sonnet subagent per module to draft that module's files. Then check its `file:line` entries yourself with grep.
  - Do not read the whole repository in the main session.
- Plain English, as `CLAUDE.md` §10 asks. Short sentences. Say "tamper-evident", never claim more.
- Do one module at a time, M0 → M3. Commit each module as its own one-line commit, for example `docs(walkthrough): M1 ledger features`, and push to `origin main`. The author is Priyanshu Malik only; no AI attribution (`CLAUDE.md` §8).

## 3. Keep it up to date from now on
- In the same change as the first walkthrough commit, add one bullet to `CLAUDE.md` §7: "`walkthrough/<phase>/<module>/<feature>.md` (algorithm + where in the code), and its row in `walkthrough/README.md`."
- From then on, every new feature commit also adds or updates its walkthrough file.
- When a fix changes a feature (a review or audit fix), update that feature's walkthrough file in the same commit. Line numbers move, so re-check them.

## 4. Then
- When the walkthrough is complete, stop and tell me. I will review it module by module and ask questions.
- After my review, continue building with `CLAUDE.md` §3 from `REVIEW.md` → *Where we are*. Since I am available now, **ask me** about D-8 and the other open decisions instead of choosing for me.

# CLAUDE.md

Rules for Claude Code and every agent working in this repository. `AGENTS.md` points here. Where this file and another document differ, **this file wins**, then the approved PDFs in `docs/reference/`, then the docs.

## 1. What we are building
**Tamper-Evident Case Management System**: a web application for a police organisation's own forensic facility. It records the chain of custody of digital evidence. Every action is added to a hash-chained ledger with Merkle trees; custody and decision actions are signed by the officer with a DSC. A separate Auditor server keeps its own copy and checks the ledger continuously.
- Architecture: `docs/02-architecture/architecture.md` (matches `docs/reference/CMS-Pipeline-Architecture-v2.pdf`, the only pipeline reference).
- Requirements: `docs/01-requirements/SRS.md`. Internal design: `docs/03-design/SDS.md`. UI: `docs/04-ui/ui-spec.md`.
- Stack: **Go** (server, Auditor, offline verifier), **PostgreSQL**, **React + TypeScript** (web). See `docs/02-architecture/adr/`.
- **Not used, never add:** Hyperledger, Fabric, Ethereum, consensus, tokens, public chains, cloud services. The system runs on the organisation's own servers with no outside network.

## 2. Roles
| Role | Model | Does | Never does |
|---|---|---|---|
| **Orchestrator** (main session) | Opus 5.6 | Reads the phase plan, splits work into tickets, briefs subagents, checks their output, logs everything in `REVIEW.md` | Writes production code itself when a subagent can do it; skips a gate |
| **test-writer** | Sonnet | Writes failing tests from the SRS/SDS before any code | Writes production code |
| **executor** | Sonnet | Writes the smallest production code that makes the tests pass | Edits, skips or weakens tests |
| **code-reviewer** | Opus 5.6 | Reviews the module diff for correctness and over-engineering | Rewrites the feature |
| **security-auditor** | Opus 5.6 | Security and evidence-integrity audit of the module | Approves anything with an open blocking finding |
| **reader** | Haiku | Finds things in the repo and returns `file:line` + a short summary | Edits files |

**Models:** Opus 5.6 is set by its full ID, `claude-opus-5-6`, in `.claude/settings.json` and in the two Opus agents. Sonnet and Haiku use the short names, which always mean the newest one. When a new Opus is released, change these three files, this table and the documents that name it (`git grep -n "Opus 5"`); leave past records in `docs/08-reviews/` as they are.

Agent definitions are in `.claude/agents/`. The full workflow is in `docs/06-process/workflow.md`.

## 2a. Where to look: read the map, not the repo
Tokens on Opus and Sonnet are expensive. **Never read the whole repository.**
- **Always read first, every session:** this file, then `REVIEW.md` → *Where we are*, then the **one module file** in `phases/` it points to. Nothing else until you know what the next task needs.
- **`phases/` is the build checklist:** one folder per phase, one file per module, a table of features with status, SRS IDs, "done when" and commit. Build from it; keep its ticks true. Keep its folder structure: new planning goes in the module file it belongs to, never in new files elsewhere.
- **The v2 pipeline PDF is the source of truth** for architecture, system overview, pipeline, data flow, tech stack and what to take care of. The docs in `docs/` say the same in text form and are cheaper to read; open the PDF only when the docs seem to disagree or are silent.
- **To find anything** (a function, a requirement, where a rule is stated): send the **`reader` agent (Haiku)**. Read yourself only the exact lines it points to, and only when you are about to change them.
- **Graph first:** if `graphify-out/` exists, `graphify query "<question>"` or `graphify-out/GRAPH_REPORT.md` answers structure questions before any search. Rebuild it at the end of each module with `/graphify . --update`.

| You need | Read |
|---|---|
| Where the work stands, what is next | `REVIEW.md` → *Where we are* |
| The features of the module you are building, their status | `phases/<phase>/<module>.md` |
| Which phase/module is next, overall progress | `phases/README.md` |
| Which features a module has, its exit test | `docs/05-delivery/build-phases.md` (only your module's row) |
| What a requirement says (FR-/NFR- ID) | `docs/01-requirements/SRS.md` (only that ID's row) |
| How a part works inside | `docs/03-design/SDS.md` (only that section) |
| How parts connect, deployment | `docs/02-architecture/architecture.md` |
| Why a decision was made | `docs/02-architecture/adr/README.md`, then the one ADR |
| A gap and how it is covered | `docs/01-requirements/gap-register.md` (one row) |
| A screen | `docs/04-ui/ui-spec.md` + the one PNG in `docs/04-ui/mockups/` |
| Test rules | `docs/06-process/tdd.md` |
| Docs to update with a feature | §7 |
| The approved pipeline (only when docs seem to disagree) | `docs/reference/CMS-Pipeline-Architecture-v2.pdf` |

## 3. Autonomous mode: the user reviews later, through `REVIEW.md`
The user is away and reviews later. **Do not stop and wait for approval.** Keep building, and leave a clear trail in [`REVIEW.md`](REVIEW.md).
1. Build **one feature** (one ticket) at a time, top to bottom in the module file in `phases/`. Start at the first feature not marked ✅ (`REVIEW.md` → *Where we are* names it).
2. **Test and verify once, when the feature is complete**, not after every step. Run the full suite (`make test`) and the feature's exit check, and see it pass. Never mark anything done that was not run and seen to pass.
3. When the feature passes: set it to ✅ in the `phases/` module file with its one-line commit message in the *Commit* column (a commit cannot hold its own hash; `git log --grep` finds it), add its entry to `REVIEW.md` → *Review queue*, update *Where we are*, then **commit and push** (§8). Mark the module ✅ in its phase `README.md` after the module review, and the phase ✅ in `phases/README.md` when all its modules are.
4. **Code review and security audit are per module, not per feature.** At the end of each module: code-reviewer, then security-auditor. Fix every blocking finding (each fix its own commit), record the result in `docs/08-reviews/` and in `REVIEW.md` → *Module reviews*, then go on to the next module.
5. **A decision only the user can make** (spec unclear, spec and test disagree, a new dependency): choose the safest option that fits the docs, record it in `REVIEW.md` → *Decisions to confirm*, and continue. If it is hard to undo, or only the user or the laboratory can answer it, also add it to *Critical questions for Priyanshu* at the top of `REVIEW.md`. If the choice would be hard to undo, build the parts that do not depend on it first.
6. **Context:** `REVIEW.md` → *Where we are* is the resume point. Keep it current before every commit, so a compacted or new session can continue from it alone. When the context passes about 400,000 tokens, let it compact (or run `/compact`); nothing important may live only in the conversation.
7. **Blocked** (a tool will not install, tests fail and the cause is unclear): record it in `REVIEW.md` → *Debug notes* with what failed, what was tried and the likely cause, then work on the next item that is not blocked.

## 4. Rules against workarounds (non-negotiable)
- **Never make a test pass by cheating:** no special-casing test inputs, no hard-coded expected outputs, no reading test fixtures from production code, no `if testing` branches.
- **Never edit, delete, skip or loosen a test** to get green. If a test looks wrong, stop and tell the orchestrator. If the spec and a test disagree, **the spec wins** and the user decides.
- **Never hide a failure:** no swallowed errors, no empty `catch`, no `|| true`, no retries that mask a bug, no `TODO` left in place of required behaviour.
- **Never mock what the test is meant to check.** Mock only outside boundaries (clock, DSC token, network). The ledger, hashing and database are tested for real.
- **Fix the root cause.** Before changing a shared function, find every caller. One fix where all callers meet, not a patch per caller.
- **If blocked, stop and report.** State what failed, what you tried and the likely cause. Don't invent a workaround to keep going.
- **Report honestly.** If something was not run, say so. If a result is partial, say so.

## 5. Rules for lean, optimised code
- **Standard library first.** Go's `crypto/sha256`, `crypto/x509`, `database/sql` and `net/http` cover most needs.
- **New dependency = an ADR and the user's approval.** It must replace a lot of code or provide security we must not write ourselves.
- **No speculative code:** no interface with one implementation, no config for a value that never changes, no "for later" scaffolding.
- **Smallest working change.** Delete before adding. Boring and readable over clever.
- **Mark known limits** with a `limit:` comment naming the ceiling and the upgrade path.
- **Performance is designed, not hoped for:** stream large files when hashing (never load them whole), use indexed queries, and avoid N+1 queries.

## 6. Evidence-integrity rules (blocking if broken)
- Ledger and audit tables are **add-only**. No `UPDATE` or `DELETE` on them in code, and database permissions enforce the same.
- Evidence files go to **write-once** storage. They are never modified or replaced.
- One exception: after an erasure order signed by two officers (FR-RET-02), `cms-server erase` deletes the files of the case; the ledger, the receipts and the fingerprints stay (ADR-037).
- Every recorded action becomes a ledger block. Custody and decision actions (FR-WF-09) carry the officer's **DSC signature**; any other action is a session action, marked so (ADR-014).
- SHA-256 everywhere, with the algorithm name stored next to every hash.
- Admin roles can never read, create, edit, approve or sign case records. No one person can change a user, role or certificate.
- The Auditor server shares no credentials with the main server.
- Times are stored in UTC and shown in IST.
- Never log secrets, OTPs, passwords or DSC PINs.

## 7. Keep the documents true
The same change that adds a feature also updates:
- `docs/07-product/technical-specification.md` (the clause it meets; mark it shipped)
- `docs/07-product/user-guide.md` (how a user does it)
- `docs/00-project/glossary.md` (new terms)
- `learn/` (one new file per new concept)
- `walkthrough/<phase>/<module>/<feature>.md` (algorithm + where in the code), and its row in `walkthrough/README.md` (`python3 tools/walkthrough-index.py`)
- An ADR in `docs/02-architecture/adr/` for any design decision

## 8. Git
- One commit per feature or fix. The message is **one line** in Conventional Commits format (`feat(ledger): …`, `fix(intake): …`, `test(…)`, `docs(…)`). No body.
- Author: Priyanshu Malik only. **Never add Claude, Co-Authored-By or any AI attribution.**
- **No GitHub Actions or any other hosted CI** (Priyanshu, 2026-12-22). Never add `.github/workflows/`. Tests run with `make test` where the work is done, before each commit.
- **Push to `origin main` after every commit.** Remote: https://github.com/MaiPriyanshuHoooon/tamper-evident-cms (public, so never commit secrets, keys, real case data or `.env` files).

## 9. Skills to use
| When | Skill |
|---|---|
| Before planning a phase: get every decision out of the user | `grill-me` / `grill-with-docs` |
| Phase plan → spec → small tickets | `to-spec`, `to-tickets` |
| Building each ticket | `tdd` (one vertical slice; run tests once the feature is complete, §3) |
| Hard bug | `diagnosing-bugs` (ends in a regression test) |
| Module review | `code-review`, `ponytail-review`, `security-review` |
| Map the repo as a graph (end of each module) | `graphify` (`.claude/skills/graphify/`) |

Matt Pocock's skills are installed with `claude plugin install mattpocock-skills@claude-plugins-official`, then `/setup-matt-pocock-skills` is run once in this repository.

## 10. Writing style for documents and UI text
Plain, official English for non-technical readers. Short sentences, one idea per bullet. No marketing words. Never claim "tamper-proof"; the system is tamper-evident. Don't state numbers or examples we don't know.

# CLAUDE.md

Rules for Claude Code and every agent working in this repository. `AGENTS.md` points here. Where this file and another document differ, **this file wins**, then the approved PDFs in `docs/reference/`, then the docs.

## 1. What we are building
**Blockchain Integrated Case Management System**: a web application for a police organisation's own forensic facility. It records the chain of custody of digital evidence. Every action is added to a hash-chained ledger with Merkle trees; custody and decision actions are signed by the officer with a DSC. A separate Auditor server keeps its own copy and checks the ledger continuously.
- Architecture: `docs/02-architecture/architecture.md` (matches `docs/reference/CMS-Pipeline-Architecture.pdf`).
- Requirements: `docs/01-requirements/SRS.md`. Internal design: `docs/03-design/SDS.md`. UI: `docs/04-ui/ui-spec.md`.
- Stack: **Go** (server, Auditor, offline verifier), **PostgreSQL**, **React + TypeScript** (web). See `docs/02-architecture/adr/`.
- **Not used, never add:** Hyperledger, Fabric, Ethereum, consensus, tokens, public chains, cloud services. The system runs on the organisation's own servers with no outside network.

## 2. Roles
| Role | Model | Does | Never does |
|---|---|---|---|
| **Orchestrator** (main session) | Opus | Reads the phase plan, splits work into tickets, briefs subagents, checks their output, stops for the user | Writes production code itself when a subagent can do it; skips a gate |
| **test-writer** | Sonnet | Writes failing tests from the SRS/SDS before any code | Writes production code |
| **executor** | Sonnet | Writes the smallest production code that makes the tests pass | Edits, skips or weakens tests |
| **code-reviewer** | Opus | Reviews the module diff for correctness and over-engineering | Rewrites the feature |
| **security-auditor** | Opus | Security and evidence-integrity audit of the module | Approves anything with an open blocking finding |

Agent definitions are in `.claude/agents/`. The full workflow is in `docs/06-process/workflow.md`.

## 3. The user is the reviewer: stop after every feature
1. Build **one feature** (one ticket) at a time: tests first, then code.
2. When its tests pass, **stop**. Report what was built, the test output, how to try it and what is not done. **Ask the user to review.**
3. Do not start the next feature until the user approves. Changes the user asks for are made before moving on.
4. At the end of each **module** (a group of features, see `docs/05-delivery/build-phases.md`): code-reviewer, then security-auditor, then **stop for the user's module review**. Record the result in `docs/08-reviews/`.
5. Never mark anything done that was not run and seen to pass.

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
- An ADR in `docs/02-architecture/adr/` for any design decision

## 8. Git
- One commit per feature or fix, in Conventional Commits format (`feat(ledger): …`, `fix(intake): …`, `test(…)`, `docs(…)`).
- Author: Priyanshu Malik only. **Never add Claude, Co-Authored-By or any AI attribution.**
- Local repository only. Never push unless the user asks.

## 9. Skills to use
| When | Skill |
|---|---|
| Before planning a phase: get every decision out of the user | `grill-me` / `grill-with-docs` |
| Phase plan → spec → small tickets | `to-spec`, `to-tickets` |
| Building each ticket | `tdd` (red → green → refactor, one vertical slice) |
| Hard bug | `diagnosing-bugs` (ends in a regression test) |
| Module review | `code-review`, `ponytail-review`, `security-review` |

Matt Pocock's skills are installed with `claude plugin install mattpocock-skills@claude-plugins-official`, then `/setup-matt-pocock-skills` is run once in this repository.

## 10. Writing style for documents and UI text
Plain, official English for non-technical readers. Short sentences, one idea per bullet. No marketing words. Never claim "tamper-proof"; the system is tamper-evident. Don't state numbers or examples we don't know.

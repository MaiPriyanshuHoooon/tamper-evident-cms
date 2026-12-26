# Documentation index

Read in this order. Each document has one job, and none repeats another; they link instead.

| # | Document | Answers | Standard followed |
|---|---|---|---|
| 0 | [00-project/vision-and-scope.md](00-project/vision-and-scope.md) | Why, for whom, what is in and out | — |
| 0 | [00-project/glossary.md](00-project/glossary.md) | What each term means | — |
| 1 | [01-requirements/SRS.md](01-requirements/SRS.md) | **What** the system shall do | IEEE 29148 (SRS) layout |
| 1 | [01-requirements/gap-register.md](01-requirements/gap-register.md) | Why each requirement was added, and what the design does about it. `tools/check_gaps.py` checks it against the SRS and the other documents | — |
| 2 | [02-architecture/architecture.md](02-architecture/architecture.md) | The pipeline: parts, how they connect, deployment | Matches `reference/CMS-Pipeline-Architecture-v2.pdf` |
| 2 | [02-architecture/adr/](02-architecture/adr/) | Why each design decision was made | ADR (context, decision, consequences) |
| 3 | [03-design/SDS.md](03-design/SDS.md) | **How** it works inside: modules, data, ledger, Merkle, APIs | IEEE 1016 (SDS) viewpoints |
| 3 | [03-design/data-flow.md](03-design/data-flow.md) | Where data moves, step by step | DFD levels 0–1 + sequences |
| 4 | [04-ui/ui-spec.md](04-ui/ui-spec.md) | Screens, layout, design tokens, status style | Finalised from mockups |
| 5 | [05-delivery/mvp.md](05-delivery/mvp.md) | The smallest version worth piloting | — |
| 5 | [05-delivery/build-phases.md](05-delivery/build-phases.md) | Order of work, modules, exit tests | — |
| 6 | [06-process/workflow.md](06-process/workflow.md) | Who does what, the gates, when to stop for review | — |
| 6 | [06-process/agent-rules.md](06-process/agent-rules.md) | Why the CLAUDE.md rules exist, with examples | — |
| 6 | [06-process/tdd.md](06-process/tdd.md) | How tests are written first | Red → green → refactor |
| 6 | [06-process/review-and-audit.md](06-process/review-and-audit.md) | End-of-module review and security audit | — |
| 7 | [07-product/technical-specification.md](07-product/technical-specification.md) | Tender-style specification, updated as features ship | Tender format |
| 7 | [07-product/user-guide.md](07-product/user-guide.md) | How each role uses the system | — |
| 7a | [07-product/try-the-demo.md](07-product/try-the-demo.md) | The system on one computer with made-up officers and cases | — |
| 7 | [07-product/installation-guide.md](07-product/installation-guide.md) | How the two servers are installed, and who looks after each | — |
| 8 | [08-reviews/](08-reviews/) | One review and audit record per module | — |
| 9 | [09-mvp-run/](09-mvp-run/README.md) | The MVP run in pictures: one case from start to end, and the tampering test | — |
| — | [../phases/](../phases/README.md) | Build checklist: one folder per phase, one file per module, features with ticks | Matches `05-delivery/build-phases.md` |
| — | [reference/](reference/) | Reference PDFs: `CMS-Pipeline-Architecture-v2.pdf` (the pipeline, with UI screens), `CMS-Gaps-Covered.pdf` (gaps and how each is covered), `CMS-Architecture-Explained.pdf` (plain-English walkthrough) | — |

**Precedence when documents disagree:** `CLAUDE.md` → `reference/` PDFs → ADRs → SRS → SDS → everything else. Fix the losing document in the same change.

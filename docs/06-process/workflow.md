# Workflow: who does what, and the gates

> **Autonomous mode (CLAUDE.md §3) is in force.** Nothing stops for approval: each feature and each module is logged in `REVIEW.md`, and the user reviews later.

```mermaid
flowchart TD
  P[Phase go-ahead from user] --> G[Orchestrator, Opus 5.6:<br/>grill-me, to-spec, to-tickets]
  G --> T[test-writer, Sonnet:<br/>failing tests]
  T --> E[executor, Sonnet:<br/>code until green]
  E --> O{Orchestrator checks:<br/>tests ran? rules kept? docs updated?}
  O -- no --> E
  O -- yes --> C[Log in REVIEW.md,<br/>commit and push]
  C --> M{Last feature<br/>of module?}
  M -- no --> T
  M -- yes --> CR[code-reviewer, Opus 5.6]
  CR -- changes --> T
  CR -- pass --> SA[security-auditor, Opus 5.6]
  SA -- blocked --> T
  SA -- pass --> R2[Record in docs/08-reviews<br/>and REVIEW.md]
  R2 --> N[Next module]
  U([User reviews later]) -. changes become tickets .-> T
```

## Gates
| Gate | Who | Passes when |
|---|---|---|
| Phase go-ahead | User | The user says go for the phase |
| Red | test-writer | New tests fail for the right reason |
| Green | executor | All tests pass; no test file was changed by the executor (`git diff --stat` shows it) |
| Orchestrator check | Opus 5.6 | Test output seen; CLAUDE.md §4–6 kept; docs updated (§7) |
| Feature review | User, later | The user ticks the entry in `REVIEW.md`. Work does not wait for it. |
| Code review | code-reviewer | PASS |
| Security audit | security-auditor | PASS |
| Module review | User, later | The user ticks the module in `REVIEW.md` → *Module reviews* |

## What each `REVIEW.md` entry tells the user
1. What was built (one or two lines) and the SRS IDs it covers.
2. The test command and its output (pass and fail counts).
3. How to try it (a command or a screen).
4. What is not done, not verified or uncertain.
5. What to check first: the one or two things most likely to be wrong.

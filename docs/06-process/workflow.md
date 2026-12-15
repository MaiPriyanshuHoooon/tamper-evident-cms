# Workflow: who does what, and the gates

> **Autonomous mode (CLAUDE.md §3) is in force.** The two STOP boxes below are replaced by an entry in `REVIEW.md`; work continues without waiting. The user reviews later.

```mermaid
flowchart TD
  P[Phase go-ahead from user] --> G[Orchestrator, Opus:<br/>grill-me, to-spec, to-tickets]
  G --> T[test-writer, Sonnet:<br/>failing tests]
  T --> E[executor, Sonnet:<br/>code until green]
  E --> O{Orchestrator checks:<br/>tests ran? rules kept? docs updated?}
  O -- no --> E
  O -- yes --> R1[[STOP: user reviews the feature]]
  R1 -- changes --> T
  R1 -- approved --> C[Commit the feature]
  C --> M{Last feature<br/>of module?}
  M -- no --> T
  M -- yes --> CR[code-reviewer, Opus]
  CR -- changes --> T
  CR -- pass --> SA[security-auditor, Opus]
  SA -- blocked --> T
  SA -- pass --> R2[[STOP: user's module review]]
  R2 -- approved --> N[Next module]
```

## Gates
| Gate | Who | Passes when |
|---|---|---|
| Phase go-ahead | User | The user says go for the phase |
| Red | test-writer | New tests fail for the right reason |
| Green | executor | All tests pass; no test file was changed by the executor (`git diff --stat` shows it) |
| Orchestrator check | Opus | Test output seen; CLAUDE.md §4–6 kept; docs updated (§7) |
| **Feature review** | **User** | The user approves. Nothing continues before this. |
| Code review | code-reviewer | PASS |
| Security audit | security-auditor | PASS |
| **Module review** | **User** | The user approves the module and its review record |

## What the orchestrator tells the user at each stop
1. What was built (one or two lines) and the SRS IDs it covers.
2. The test command and its output (pass and fail counts).
3. How to try it (a command or a screen).
4. What is not done, not verified or uncertain.
5. A question: approve, or what to change.

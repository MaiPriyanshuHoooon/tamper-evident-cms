# Agent rules: why they exist

The rules themselves are in `../../CLAUDE.md` §4–6. This page explains the habits they stop, with an example of each.

| Bad habit | Example | Rule |
|---|---|---|
| Making tests pass instead of making code right | `if caseRef == "311/2026" { return expected }` | Never special-case test inputs |
| Changing the test when the code fails | Loosening `assert code == "a3f9…"` to `assert code != ""` | Executor never edits tests; a test that looks wrong is escalated |
| Hiding errors to keep going | `_ = db.Exec(...)` or `catch {}` | No swallowed errors; every error is returned or reported |
| Mocking the thing under test | A fake ledger in the ledger tests | Mock only the clock, DSC token and network |
| Pulling in a library for a few lines | A Merkle library for about 60 lines of RFC 6962 | Standard library first; a dependency needs an ADR and approval |
| Building for imagined futures | A `LedgerBackend` interface with one implementation | No speculative abstractions |
| Fixing the symptom where the bug showed | Patching one caller of a broken hash helper | Fix where all callers meet; check every caller first |
| Claiming success without running | "Should work now" | Report only what was run, with the output |
| Carrying on when stuck | Inventing a workaround for a failing DSC check | Stop and report: what failed, what was tried, the likely cause |

## Why separate agents
- **Split test-writer and executor:** the agent that writes the code never writes, or edits, the tests it must pass. This removes the easiest way to cheat.
- **Opus 5.6 for review and audit:** a stronger model, with no stake in the code it is checking.
- **The user for every feature:** the final check against agents agreeing with each other.

## Sources
- Anthropic, Claude Code best practices: write tests first, confirm they fail, then implement; use subagents to verify: <https://www.anthropic.com/engineering/claude-code-best-practices>
- Matt Pocock, skills for real engineers (`tdd`, `grill-me`, `to-spec`, `to-tickets`, `code-review`, `diagnosing-bugs`): <https://github.com/mattpocock/skills>
- Research on coding agents special-casing or editing tests to pass (reward hacking), e.g. EvilGenie benchmark: <https://arxiv.org/html/2511.21654v1>

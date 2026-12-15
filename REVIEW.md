# REVIEW.md — what to review, check and debug

Claude builds this project on its own while Priyanshu is away. Every feature, decision and problem is logged here. Priyanshu reads this file to review, learn and debug.

- **Agents:** update this file with every commit (CLAUDE.md §3). Add new entries at the top of each section.
- **Priyanshu:** start with *Where we are*, then work down the *Review queue*. Tick `[x]` when you have reviewed an entry. Overall progress, phase by phase: [`phases/README.md`](phases/README.md).

---

## Where we are (resume point)
> Agents: keep this current before every commit. A new or compacted session must be able to continue from this section alone.

- **Phase / module:** B0 / M0 Foundation — not started
- **Last feature done:** none
- **Next feature:** F0.1 in [`phases/P1-mvp/M0-foundation.md`](phases/P1-mvp/M0-foundation.md) — repository layout, Go module, Vite app
- **Blocked on:** nothing
- **Last updated:** 2026-12-15 (setup, before autonomous build)

---

## Review queue
<!-- One entry per feature, newest first. Template:

### [ ] <module> · <feature> — `<one-line commit message>`
- **Built:** one or two lines. SRS IDs: …
- **Read first:** the 1–3 files that hold the core logic (path:line)
- **Try it:** one command or screen
- **Tests:** command + result (e.g. `make test` → 42 passed, 0 failed)
- **Check this:** the one or two things most likely to be wrong
- **Not done / uncertain:** …
-->

_No features yet._

---

## Decisions to confirm
<!-- Template: ### [ ] D-<n> · <topic> — <date>
- **Question:** …  **Chosen:** …  **Why:** …  **Undo cost:** low / medium / high -->

_None yet._

---

## Module reviews
<!-- Template: ### <module> — code review: PASS/FAIL, security audit: PASS/FAIL
- Findings fixed (commit): …   Findings left open: …   Full record: docs/08-reviews/<file> -->

_None yet._

---

## Debug notes
<!-- Template: ### <date> · <symptom>
- **Failed:** …  **Tried:** …  **Likely cause:** …  **Status:** open / fixed in <commit> -->

_None yet._

---

## Guide: how to review code an AI wrote

⭐ **Your job is no longer typing code. It is knowing what the code does, proving it works, and catching where it is quietly wrong.**

### 1. Review one feature (15–30 minutes)
1. **Read the entry above**, not the code. What was it meant to do? Which SRS IDs?
2. **See the shape of the change:** `git show --stat <hash>`. Many files for a small feature is a warning sign.
3. **Read the tests first.** Tests are the claim. Ask: do they check what the SRS says, or only what the code happens to do? Would they fail if the logic were wrong?
4. **Read the "Read first" files.** For each function, say aloud in one sentence what it does. If you cannot, that is the thing to dig into.
5. **Run it yourself:** the *Try it* command, then `make test`. Never trust a green result you did not see.
6. **Break it on purpose:** change one line in the core logic (for example, a hash input) and run the tests. If they still pass, the tests are weak. Undo with `git checkout .`.

### 2. What AI code gets wrong most often
| Smell | How to spot it |
|---|---|
| Test that cannot fail | It checks that a function returns *something*, not the right thing |
| Swallowed errors | `_ = err`, empty `catch`, `|| true`, a log line with no return |
| Hard-coded answers | A value in the code that equals a value in the test |
| Extra code nobody asked for | Interfaces with one implementation, config for fixed values, "for later" helpers |
| Edited tests | `git log -p -- '*_test.go'` shows a test loosened after it failed |
| Wrong layer | The same check copied into three handlers instead of one shared function |
| Integrity rule broken | Any `UPDATE` or `DELETE` touching ledger or audit tables (`git grep -nE "UPDATE|DELETE" -- server/`) |

### 3. How to debug
1. **Reproduce:** one command that shows the failure every time.
2. **Read the error fully.** The first line is the symptom; the file and line further down is usually the cause.
3. **Narrow it down:** `git bisect` finds the commit that broke it; `go test -run TestName ./pkg/...` runs a single test.
4. **Form one guess, test it, then fix the root cause** — the shared function all callers use, not each caller.
5. **End with a regression test** that fails before the fix and passes after.
6. Ask Claude: *"Explain why this fails, show me the line, don't fix it yet."* Understand first, then let it fix.

### 4. How to understand the code base
- Start at the entry points (`main.go` files), then follow one request end to end: screen → API → ledger block → Auditor.
- Keep the architecture open beside the code: `docs/02-architecture/architecture.md` and `docs/reference/CMS-Pipeline-Architecture-v2.pdf`.
- `learn/` has one short file per concept. Read the one for the module you are reviewing.
- Useful prompts: *"Draw a Mermaid diagram of how <feature> flows through the code."* · *"What would break if I deleted <function>?"* · *"Which test covers <SRS ID>?"*

### 5. Maintaining it
- Leave decisions in *Decisions to confirm* unticked until you agree; if you disagree, ask Claude to change it and log why in an ADR.
- Every `limit:` comment is a known ceiling: `git grep -n "limit:"` lists them all.
- When a module review shows the same mistake twice, add a rule to `CLAUDE.md` §4 or §5 so agents stop making it.

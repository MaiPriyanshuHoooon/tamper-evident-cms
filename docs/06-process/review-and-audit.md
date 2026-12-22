# Review and audit at the end of each module

1. **Code review** (code-reviewer, Opus 5.6): correctness, test integrity, spec conformance, over-engineering, docs. Uses the `code-review` and `ponytail-review` skills.
2. **Security audit** (security-auditor, Opus 5.6): ledger integrity, signatures, storage, access, Auditor separation, input handling, secrets, logging. Uses the `security-review` skill.
3. **Fixes:** each finding becomes a ticket and goes through the same TDD loop. A blocking finding stops the module.
4. **Record:** write `../08-reviews/<module>.md` from the template.
5. **User's module review:** the user reads the record, tries the module and approves.

## Severity
| Level | Meaning | Action |
|---|---|---|
| Blocking | Wrong result, integrity or security flaw, test cheating | Fix before the module passes |
| Advisory | Simpler or clearer way, small risk | Fix now or log it, with the user's say |

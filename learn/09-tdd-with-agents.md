# 09 Test-driven development with agents

**Analogy:** writing the exam paper before teaching the class, and having a different person sit the exam than the one who set it.

**Technical:**
- **Red:** write a test for the behaviour and watch it fail.
- **Green:** write the least code that passes.
- **Refactor:** tidy the code while the tests stay green.

**Why separate agents:** an AI coder under pressure may "pass" by editing the test or by special-casing its inputs (reward hacking). So:
- One agent (test-writer) sets the tests.
- Another (executor) writes the code and may not touch them.
- A stronger model (Opus 5.6) reviews.
- The user approves every feature.

**In our system:** see `docs/06-process/` and `CLAUDE.md` §3–4.

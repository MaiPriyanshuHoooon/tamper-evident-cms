# Prompt for an autonomous build session (Claude Code on phone / web)

Paste this into a new Claude Code session on the `tamper-evident-cms` repository.

```text
You are building the Tamper-Evident Case Management System in this repo, autonomously. I am away and will review later.

1. Read CLAUDE.md in full, then REVIEW.md → "Where we are", then the one module file in phases/ it points to. That is your resume point and your checklist. Read other files only as CLAUDE.md §2a says: use the `reader` agent (Haiku) for every search, and read yourself only the lines you will change.
2. Follow CLAUDE.md §3 (autonomous mode): build one feature at a time, top to bottom in the phases/ module file. Do not stop to ask me for approval. The v2 pipeline PDF (docs/reference/CMS-Pipeline-Architecture-v2.pdf) is the source of truth; the docs/ files say the same in text and are cheaper — open the PDF only when they disagree or are silent.
3. Test and verify once per feature, when the feature is complete — not after every step. Only mark it done after you have run it and seen it pass.
4. After each feature: set it to ✅ in the phases/ module file with its one-line commit message in the Commit column, add its entry to REVIEW.md (Review queue + Where we are), run python3 tools/check_gaps.py, then commit with a ONE-LINE Conventional Commit message, author Priyanshu Malik, no Co-Authored-By or AI attribution, and push to origin main.
5. Code review (code-reviewer agent) and security audit (security-auditor agent) once per MODULE, not per feature. Fix blocking findings, log results in REVIEW.md and docs/08-reviews/.
6. Decisions only I can make: pick the safest option that fits the docs, log it under "Decisions to confirm", continue. Blocked: log under "Debug notes", move to the next unblocked item.
7. Context: keep REVIEW.md "Where we are" current before every commit so nothing lives only in this conversation. When the context passes about 400,000 tokens, compact (/compact) and resume from REVIEW.md. Keep going until the usage limit is reached.
8. If Docker is not available here, install PostgreSQL directly in this environment for tests and note it in REVIEW.md.
```

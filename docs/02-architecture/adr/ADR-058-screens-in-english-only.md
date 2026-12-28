# ADR-058: The screens in English only

**Status:** Accepted 2026-12-28 (Priyanshu). Supersedes [055](ADR-055-screens-in-hindi.md).

## Context
The screens could be shown in English or in Hindi. Priyanshu saw the demo and does not want the Hindi screens.

## Decision
- The switch, the Hindi texts and the tests that asked for them are removed. `web/src/text.tsx` only fills the blanks of a sentence.
- What an officer types may still be in Hindi: a name, a make or a reason is stored and shown as typed. The fonts for it stay in the font list.

## Consequences
- A new text needs no second text, and the pages are smaller.
- If Hindi is wanted again, the texts are in the Git history before this change (`git log --grep "in English only"`).

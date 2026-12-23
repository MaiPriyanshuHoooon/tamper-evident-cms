# 37. Keeping a "no" when the judge cannot be reached

## The problem
The Auditor decides that a case is on hold. The main server must obey.
- If the main server kept the hold in its own database, a person who controls that server could remove it.
- If it asked the Auditor and went on when there was no answer, pulling the network cable would lift the hold.

## The idea
- The hold is kept where the main server cannot write: on the Auditor.
- Each answer of the Auditor lists what is on hold, and is **signed**.
- The main server stores the last list. When no answer comes, the stored list decides.

The main server can lose a stored list. It cannot make one that says "nothing is held", because it has no signing key.

An old list with no holds could be put back. So every release and download also needs the Auditor's receipts, which a held case does not get.

## In this system
See `walkthrough/P1-mvp/M6-auditor/F6.11-hold-on-mismatch.md`.

# Amending a record that cannot be changed

- A released report can be wrong or incomplete. It must be possible to give a better one.
- **The old one stays.** It was used, perhaps in court. Removing it would hide what people relied on.
- **A new block reopens the case.** It names the items and the reason, and the officer signs it.
- **The new report has a version number** and says what changed.
- **The state is worked out, not stored.** Every program reads the same blocks and reaches the same answer: which items are open, and what each was before.
- **The court gets all versions.** The check program reads from the blocks how many there must be, so a version left out is noticed.
- Where: `server/internal/workflow/reopen.go`.

# Figures counted from the record itself

- A management figure is only as good as what it is counted from.
- **Working tables** show the present. They do not keep how long a case stayed somewhere, and a row can be changed by hand.
- **The ledger** keeps every step with the time of saving. So the figures are counted from the blocks.
- **A stay** is the time between the block that moved a case into a state and the block that moved it out.
- **A month is a month of India.** It begins at 18:30 UTC on the last day of the month before.
- **Averages hide things.** A step with one very long case and many short ones has a middling average.
- **Finding a month fast:** an index on the time written inside each block. The database reads only the cases that had a block in the month.
- Where: `server/internal/workflow/figures.go`, `server/internal/api/figures.go`.

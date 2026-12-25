# Finding the times without a check

- A report must say not only what was done, but when **nothing** was done.
- Put the times of the checks in order. Add the start and the end of the period.
- SQL `lag()` gives, for each row, the value of the row before it.
- Where "this time minus the one before" is longer than the limit, there is a gap.
- Adding the start and the end matters: without them, a week with no check at all would show no gap.
- Where: `server/internal/auditor/report.go`.

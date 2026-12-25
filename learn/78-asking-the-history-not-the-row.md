# 78. Asking the history, not the current row

## The problem
- A rule says that whoever examined an item may not review it.
- The database row of the item names only the analyst who has it now.
- After a change of analyst, the earlier one is no longer in the row.

## Everyday analogy
- A visitor book shows everyone who came in.
- The sign on the door shows only who is inside now.

## The idea
- The ledger keeps every receipt, with who signed it.
- The rule is checked against those blocks, not against the row.
- The main server and the Auditor read the same blocks, so they give the same answer.

## In this system
- `checkSelfReview` refuses a review by anyone who signed `items.received` in the case (FR-WF-11).

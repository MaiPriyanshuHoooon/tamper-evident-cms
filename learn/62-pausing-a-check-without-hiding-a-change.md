# Pausing a check without hiding a change

## Everyday analogy
A shop counts its stock every evening. On the day the shelves are rebuilt, the count is stopped, by a note that two people sign. No sale is made that day. When the work ends, the whole stock is counted again. Anything that went missing while the shelves were open shows in that count.

## The technical picture
- A check that compares a copy with the original must pause when the original is rebuilt, for example by a software update.
- A pause is safe only if it cannot hide anything. So it has a planned end, two people agree to it, no normal work goes on inside it, and a full comparison must match before it is closed.
- The pause is decided by the side that does the checking. The side that is checked cannot start it.

## Where it is used in our system
The maintenance window (FR-AUD-10, ADR-041). The Auditor server stops comparing the main server with its copy, keeps every other check running, and runs a full check when the window ends.

# Two-person user changes and rebuilding the users table

## Two people for every change
No one person can add a user, change a role or replace a certificate (FR-ADM-04).
- The Super Admin **proposes** the change. It is saved as a signed `user.proposed` block. Nothing changes yet.
- The Lab Manager **confirms** it with a signed `user.confirmed` block. Only then does the user's record change.
- A change to the Lab Manager's account is confirmed by the Auditor. A change to a Super Admin's record is proposed by the Lab Manager and confirmed by the Auditor.
- If another change to the same user is confirmed in between, the older proposal is refused. It must be proposed again.

## The users table is a copy
The users table holds nothing that is not in the blocks. One function, `project`, reads the user blocks in order and builds the table. If the table is emptied, `Rebuild` fills it again from the ledger and gives the same rows (FR-LED-04).

## Saved together
The check of the rules, the new block and the changed row are saved in one database transaction, under the ledger lock (ADR-018). Either all are saved or none.

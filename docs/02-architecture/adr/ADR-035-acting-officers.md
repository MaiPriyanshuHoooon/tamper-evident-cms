# ADR-035: An acting officer is appointed in the ledger and judged in every block
**Status:** Proposed 2026-12-23

## Context
- A Lab Manager or Team Lead who is away must be able to hand duties to a named officer for fixed dates (FR-AUTH-06).
- Each user holds one role (FR-AUTH-02). Admin roles never act on cases. No one person changes a role.
- The server, a rebuild of the tables, the Auditor and `cms-verify` must judge a block the same way.

## Decision
- **One new action, `acting.proposed`**, confirmed by the existing `user.confirmed`. The Super Admin proposes. The Lab Manager confirms for a Team Lead's post; the Auditor confirms for a Lab Manager's.
- **It holds** the acting officer, the officer acted for, the role, `from` and `until`. An early end is a second `acting.proposed` that names the appointment (`ends`), confirmed in the same way.
- **Who may act:** a Team Lead for the Lab Manager; an Analyst for a Team Lead. Both accounts are active.
- **No overlap:** two appointments that hold at one time never share a person.
- **Times:** `from` counts, `until` does not. Both are in UTC in the block. The pages take days in India. `from` is later than the signing of the proposal, or the start of that day in India, so an absence may start the same day. Rights begin when the confirming block is saved, never earlier; an action signed or saved before that is refused.
- **After the dates** (decided 2026-12-25, Q28 (d)): a Lab Manager in the own role may correct an acceptance that an acting officer signed, once that appointment is no longer in force (over, ended early, or stopped by a change of either person). Same fields, same states, one DSC signature and a reason. A Lab Manager who was IO of the case may not. Server, rebuild, Auditor and `cms-verify` judge it at the time of saving. A court package shows both persons as they were at the correction.
- **Ends by itself.** No job runs. The appointment is judged at the time of each request and at the saving time of each block.
- **What it gives:** the case actions of the role and the reading they need. Not the confirmation of user changes, revocation lists, alerts, holds or court packages.
- **The block of an acting officer** names the role acted in, and the person acted for under `for`. It is signed with the officer's own DSC. `for` is written only when the own role may not take the action.
- **Both sides:** an acting officer does not name himself or herself as analyst, second signer or new officer of an action taken for another. The rules on self-review apply as to anyone (FR-WF-11).
- **The officer who is away keeps all rights.** Nothing is taken from him or her.
- **No new table.** Appointments are read from the user blocks. Before the server gives rights, it checks the two signatures of an appointment and those of every user block before it.

## Consequences
- An appointment written straight into the database gives no rights, also not one signed by users that were written into it first. The server logs it. Only rows that carry the signatures of real officers give rights. That the Auditor reports forged blocks was not tried. The list on the "Acting officers" page may still show it, because that list does not check signatures.
- The check reads and verifies every user block again for each request that uses an appointment, once in the request.
- A change of the role or account of either person stops the appointment for as long as the change holds.
- Once one appointment was ever proposed, a request that may need it reads all user blocks. Until then one query answers.
- The first day is today at the earliest on the pages. The days shown for it begin at midnight; the rights begin only with the confirmation.
- A record signed by an acting officer can be corrected only by that officer, as any record, except the acceptance after the dates (above). A comment is never corrected.
- An acting officer can start a correction that needs two signatures, but cannot be the second signer as acting Lab Manager. This is left open.
- A court package of a case with an acting officer holds the blocks of the appointment, and of its early end if it had one, so `cms-verify` can name both and can tell a later appointment from it. A package without such blocks is as before.

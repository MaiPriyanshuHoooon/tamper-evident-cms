# ADR-041: A maintenance window pauses only the comparison, and the monthly time comparison is a signed record
**Status:** Proposed 2026-12-24

## Context
- A software update or a restore changes the main server in ways that the Auditor would alert and hold (FR-AUD-10, FR-ADM-06).
- A pause of the checks is what a person who wants to change a record would ask for.
- FR-AUD-08 asks for a record of a monthly comparison with Indian Standard Time. The system has no outside connection (NFR-OPS-01).

## Decision
**Maintenance window**
- It is a text made by the Auditor server: what the work is for, who does it, versions or migrations, planned start and end (at most 4 hours). The Auditor signs it, then the Lab Manager, by the same steps as the release of a hold. There is no second way of signing. The first signature is that of the officer named in the text.
- Both texts, `maintenance.opened` and `maintenance.closed`, become ledger blocks, because every recorded action does. They take the path that the hold blocks already take.
- The pause is judged by the Auditor server's own tables and clock. The main server only learns of the window from the Auditor's signed answer, and cannot open one.
- Only the comparison with the main server pauses. Records, receipts, the check of the Auditor's own copy, the audit log check, stored files and the command log go on.
- Inside the window the main server saves no case action. A change made through the program during an update could not be told apart from a change made by hand. Opening a case saves nothing and is allowed.
- Commands of the emergency account from Server 1 itself that are not refused, written from the start on, are shown with the window, not alerted. So that the list cannot hide anything:
  - A command that is not, byte for byte, a migration of this release as `migrate` sends it (the whole file) is marked, listed first, and shown with the tables and accounts it names. A DO block of such a command is marked as one that cannot be read. Only the shape of a command is kept, as before.
  - Such a command is marked as not fully readable when the record does not show all that it does: longer than is kept, cut by the forwarder, not certain to read, or making a function, procedure, trigger, event trigger or rule. A command whose text was cut is alerted also inside the window (finding E1 of the security audit of the whole system).
  - At most 1000 commands of a window are shown. The pages and the report say how many are left out, and passing the limit raises an alert.
  A stopped log and a missing probe are kept as entries. Every other command alerts as before.
- It ends by a second text signed by both, or by itself at the planned end. A full check is asked at once. The window is closed only by a full check that matches, and not by one during which the window opened or ended.
- A window is refused when its start has passed, when it is longer than 4 hours, while a hold stands, and while another window is not closed.
- If the Auditor server's clock is put back inside a window, the window ends and the alert of the clock is raised. It is judged by the latest time the program has seen and the largest time stored.
- If a hold stands when the start comes, the window ends there and nothing pauses. A later hold does not end it.
- A signed text that is not a ledger block after 60 minutes is alerted.

**Monthly time comparison**
- A person reads the time at a source and writes down the source and the time. The page takes the time of the Auditor server at that moment. The system does not name a source.
- The Auditor signs the record with the DSC, by the same steps, and it becomes a `clock.compared` block.
- A difference above 60 seconds raises the alert of the clock.
- A record made from the 1st to the 7th counts for the month before when that month has none. A month before is made up for once.
- A text is not signed more than 60 minutes after its writing.
- From the 8th, a missing month is alerted. One alert names every missing month since the first block that no earlier alert names.

## Consequences
- A record that is changed inside a window is found by the full check at its end, and is then alerted and held as always. A value changed and changed back between the last comparison and the end of the window is not seen. The command log is the control for that.
- If a release changes the structure of a ledger table, the Auditor server is updated before the main server. Otherwise no check matches and the window stays unclosed.
- `bootstrap` runs as the PostgreSQL superuser, so it still raises command alerts inside a window.
- A main server that cannot reach the Auditor server keeps refusing actions until the planned end of the window that it last heard of, also when the window was closed early.

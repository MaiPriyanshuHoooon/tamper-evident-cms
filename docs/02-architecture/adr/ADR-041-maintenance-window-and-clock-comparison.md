# ADR-041: A maintenance window pauses only the comparison, and the monthly time comparison is a signed record
**Status:** Proposed 2026-12-24

## Context
- A software update or a restore changes the main server in ways that the Auditor would alert and hold (FR-AUD-10, FR-ADM-06).
- A pause of the checks is what a person who wants to change a record would ask for.
- FR-AUD-08 asks for a record of a monthly comparison with Indian Standard Time. The system has no outside connection (NFR-OPS-01).

## Decision
**Maintenance window**
- It is a text made by the Auditor server: what the work is for, who does it, versions or migrations, planned start and end (at most 4 hours). The Auditor signs it, then the Lab Manager, by the same steps as the release of a hold. There is no second way of signing.
- Both texts, `maintenance.opened` and `maintenance.closed`, become ledger blocks, because every recorded action does. They take the path that the hold blocks already take.
- The pause is judged by the Auditor server's own tables and clock. The main server only learns of the window from the Auditor's signed answer, and cannot open one.
- Only the comparison with the main server pauses. Records, receipts, the check of the Auditor's own copy, the audit log check, stored files and the command log go on.
- Inside the window the main server saves no case action. A change made through the program during an update could not be told apart from a change made by hand.
- Commands of the emergency account from Server 1 itself that are not refused are kept as entries of the window, not alerted. A stopped log is kept the same way. Every other command alerts as before.
- It ends by a second text signed by both, or by itself at the planned end. A full check is asked at once. The window is closed only by a full check that matches.
- A window is refused when its start has passed, when it is longer than 4 hours, while a hold stands, and while another window is not closed.
- If the Auditor server's clock is put back inside a window, the window ends and the alert of the clock is raised.

**Monthly time comparison**
- A person reads the time at a source and writes down the source and the time. The page takes the time of the Auditor server at that moment. The system does not name a source.
- The Auditor signs the record with the DSC, by the same steps, and it becomes a `clock.compared` block.
- A difference above 60 seconds raises the alert of the clock.
- A record made from the 1st to the 7th counts for the month before when that month has none. From the 8th, a missing month raises one alert.

## Consequences
- A record that is changed inside a window is found by the full check at its end, and is then alerted and held as always. A value changed and changed back between the last comparison and the end of the window is not seen. The command log is the control for that.
- If a release changes the structure of a ledger table, the Auditor server is updated before the main server. Otherwise no check matches and the window stays unclosed.
- `bootstrap` runs as the PostgreSQL superuser, so it still raises command alerts inside a window.
- A main server that cannot reach the Auditor server keeps refusing actions until the planned end of the window that it last heard of, also when the window was closed early.

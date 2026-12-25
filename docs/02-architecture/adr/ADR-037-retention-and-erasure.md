# ADR-037: Files are erased by a separate command, after an order with two signatures
**Status:** Proposed 2026-12-24

## Context
- Each case has a retention period. Files may be erased only after it, or on a court order, with two signatures (FR-RET-02). The ledger record and fingerprints stay.
- The evidence storage is write-once, the ledger is add-only, and the Auditor raises an alert for a missing file.
- An erasure cannot be undone.

## Decision
- **Period:** `case.retention_set`, signed by the Lab Manager: the last day kept (IST) and a reason. Only to a later day. No default period.
- **Order:** `erasure.ordered`, one block signed by the Lab Manager and then a Team Lead. Closed cases only, never on hold or reopened. No acting officer.
- **Self-review (FR-WF-11):** neither signer was the IO or took part in the examination. The Lab Manager also did no technical review. Arrival photographs taken at acceptance do not bar the Lab Manager, as acceptance does not bar a release.
- **The order removes nothing.** The block is saved and receipted first. `cms-server erase`, run by hand on the main server, removes the files.
- **The command removes only** when the Auditor answers, every block of the case has a receipt, there is no hold and the records are unchanged. It can be run again after a stop.
- **The main server alone does not say which files are needed.** Under the ledger lock the command asks the Auditor again, for the whole ledger. It removes nothing unless the main ledger holds the Auditor's newest block, with a good chain up to it, and no receipt on the main server is for a later block. A main server that lacks records, for example after a restore from an older backup, then removes nothing. A block above that number has no receipt yet: the files it names are kept like any other.
- **The Auditor is asked about holds again before each removal.** A hold placed meanwhile stops the removal of every file that the held case names. When the Auditor does not answer, the run stops.
- **A hold heard at that moment** drops its case. A hold of the whole ledger stops the run. This is also what happens after the Auditor was restored and holds the ledger (ADR-034).
- **After the period** the order also counts only when the day of the Auditor's receipt (IST) is after the last day kept. A main server clock that is ahead cannot end the period early. Such an order is also refused before it is signed and again when it is saved: the time in an answer that the Auditor signs at that moment must be after the last day kept. Without an answer there is no order on the ground of the period. Putting records back after a restore (ADR-043) follows the same rule: such an order does not make a missing file an erased one.
- **The second store is checked first.** A file that is due, is in the storage and is not in the second store stops the run: the folder is wrong, or the copy has not run. A file noted by an earlier run is excepted, so that a stopped run can be finished.
- **A broken connection** that held the ledger lock stops the removal.
- **A file that several cases name** goes only when each of them has an order. The file of a court order stays. The case page counts every file of the case that is still stored, so a case is called erased only when none is left. A folder with neither the mark of the store nor the court order of the case is not counted, as that is also how a disk that is not mounted looks.
- **The Auditor excuses a missing file** only by its own copy of receipted orders of every case that names it. The main server cannot tell it to. An order that the command refuses for the day of its receipt excuses nothing: its files are looked for as for any case. The command, `put-back` and the Auditor use one rule (`workflow.OrderCounts`), with the time in the receipt.
- **Under a hold** the Auditor expects each file of the held case that it has read as good since the hold began, erased or not: the command removes nothing of a held case. A file removed between the start of a hold and the first nightly check after it is not told apart.
- **The audit log** gets an entry "started" for a case before the first of its files is removed, and nothing is removed when it cannot be stored. The entry at the end stays. A run that is stopped in between leaves the first one.
- **The list of erased files is checked.** The main server's account may add to `erased_files`, and the nightly copy does not report a listed file as lost. The full check (hourly, and on demand) reports a row that no order in the Auditor's own blocks explains: at the time of an order that counts, every case that then named the file had one, and it was no court order. It holds the cases that need the file; a row of a file that no case names holds the whole ledger. The 30-second comparison does not look, as it would have to read every block.
- **What stays:** the ledger, receipts, rows of files and fingerprints. The court package of an erased case is made without files, and `cms-verify` says so.
- **Media:** the software deletes files and records which method was ordered (NIST SP 800-88: clear, purge, destroy) and by whom. It does not claim to clear or destroy a disk.
- **Downloads** and the court package give no file from the moment of the order.

## Consequences
- This is the one case in which an evidence file is removed. Every other removal is still an alert.
- The command runs as `root`, with its own configuration, so that no service account gets a new right on the stores.
- The nightly copy and the command lock the mark file of the storage, so they do not run at once. This holds on one server only. A second lock, in the database, keeps two runs of the command apart also from two computers.
- The command reads and hashes the whole ledger while it holds the ledger lock. Saving waits, so the command is run outside working hours.
- An order after the period that the Auditor received too early stays refused: the day of its receipt does not change, and an erased case takes no second order. The application saves no such order. One can still be in the ledger when it was written around the application, or saved by an earlier release. Its files are then looked for as for any case, and only a person can decide what happens to them.
- Store-level locks of a write-once device can refuse the removal. The command then reports it.
- Not removed: files that no record names, leftover temporary files, court packages already made, copies that officers saved, and the sealed lock PIN of a device (its table is add-only). The laboratory must decide about the last.
- A court order for a case that is not closed cannot be carried out in the software. The case has to be closed first.

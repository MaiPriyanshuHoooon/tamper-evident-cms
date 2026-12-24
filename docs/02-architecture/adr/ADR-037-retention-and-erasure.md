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
- **A file that several cases name** goes only when each of them has an order. The file of a court order stays.
- **The Auditor excuses a missing file** only by its own copy of receipted orders of every case that names it. The main server cannot tell it to.
- **What stays:** the ledger, receipts, rows of files and fingerprints. The court package of an erased case is made without files, and `cms-verify` says so.
- **Media:** the software deletes files and records which method was ordered (NIST SP 800-88: clear, purge, destroy) and by whom. It does not claim to clear or destroy a disk.
- **Downloads** and the court package give no file from the moment of the order.

## Consequences
- This is the one case in which an evidence file is removed. Every other removal is still an alert.
- The command runs as `root`, with its own configuration, so that no service account gets a new right on the stores.
- The nightly copy and the command lock the mark file of the storage, so they do not run at once. This holds on one server only.
- Store-level locks of a write-once device can refuse the removal. The command then reports it.
- Not removed: files that no record names, leftover temporary files, court packages already made, copies that officers saved, and the sealed lock PIN of a device (its table is add-only). The laboratory must decide about the last.
- A court order for a case that is not closed cannot be carried out in the software. The case has to be closed first.

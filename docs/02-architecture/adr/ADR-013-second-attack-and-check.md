# ADR-013: Faults found by the second attack and the second check of the PDFs

**Status:** Accepted, 2026-12-12. Amends [ADR-012](ADR-012-holes-found-by-attack.md). No. 2 replaced by [ADR-063](ADR-063-files-are-chosen-in-the-browser.md), 2026-12-30.

## Context
Two new independent reviewers checked the design after ADR-012. One attacked it; the other checked both customer PDFs against the outside review. Neither found a way to change a receipted block unseen beyond the stated limits. They did find the faults below.

## Decision
| # | Fault | Decision |
|---|---|---|
| 1 | The list of fields a correction may change was never written; an IMEI could be changed after release with no review | **Before acceptance** the IO corrects by resubmitting. **After acceptance** only free-text fields can be corrected (description, remarks, place, condition notes), by the officer who signed. Identity fields (make, model, serial number, IMEI, UIN, UID, MAC, Cloud ID, "pending before 1 July 2024") need the officer and the Lab Manager both to sign. **After release** nothing is corrected; an amended report (P2, ADR-014) is the only route |
| 2 | The signing program could be given file bytes by the server's page | It opens the file with its own file picker. It refuses content that names a file fingerprint when no file was picked |
| 3 | The signing program's list of signed entries was never compared | It checks the Auditor's signed receipt with the Auditor's key, installed with it. If an entry has no receipt after 5 minutes it warns the officer, who reports it |
| 4 | The permission check did not say how actions with several signers are judged | Each required signer must hold the role, and the set of signers must be exactly the one the action needs (§10.3) |
| 5 | Certificate replacement during a hold (ADR-012 #19) was not in the SDS | Hold exceptions: the three hold actions, and replacing the Auditor's or the Lab Manager's certificate |
| 6 | The lock PIN fingerprint (ADR-012 #20) was not in the SDS | The block holds SHA-256 of the **encrypted** form (random nonce, so it cannot be guessed). The Auditor keeps the encrypted form without the key |
| 7 | The maintenance window had no action | `maintenance.opened` and `maintenance.closed`, signed by the Auditor and the Lab Manager. At most 4 hours. No officer action is saved during it. A full check must match before it closes |
| 8 | The release check runs on the server under attack | At step 10 the signing program fingerprints the report the IO received and signs `report.received` with it. The Auditor compares it with the analyst's signed fingerprint and alerts if they differ |
| 9 | A file that cannot be restored would put its case on hold again every night | Checks skip a file named as not restorable in a signed release. The court package shows it |
| 10 | An item with a fingerprint mismatch had no way out, so the case could never be reviewed | New state **Not examined**, signed by the Lab Manager with the reason. It counts as finished for review |
| 11 | A transferred IO or an absent analyst stranded a case | `case.io_changed`, signed by the Lab Manager and the new IO. The Team Lead may give re-sealing (step 11) to another analyst |
| 12 | Only the Super Admin can propose user changes, so an expired Super Admin certificate had no remedy | The Lab Manager proposes and the Auditor confirms, for the Super Admin's record only |
| 13 | A refused block blocked every block after it | A refusal of checks 1 to 5 places a whole-ledger hold. After the incident, honest blocks queued behind it are saved again from their signed content. A certificate that expired between signing and receipt is "late", not refused |
| 14 | The officer-signed time was never compared | It must be within 11 minutes of `saved_at`, except for a hold release, which may wait |
| 15 | An Auditor restored from backup trusted the main server's list | The whole ledger is held until the Lab Manager and the Auditor sign the block count, compared with the signed checkpoint copied each day to removable media kept by the Lab Manager |
| 16 | The Auditor's self-check failing was undefined | Alert and hold the whole ledger. Nothing is restored from its copy until it passes |
| 17 | The Auditor server's administrator, alone, could delete its log rows or move the clock | Its audit log and alerts are chained; the head is sent every hour to the main server, which keeps it add-only. Moving the clock is stated as a limit. Lifting a hold alone is stated as a limit |
| 18 | Device images are not on the write-once store, so the PDF claim that they are checked nightly was false | Stated plainly: images stay on the laboratory's own storage; their fingerprint is in the ledger, and they are checked when used |
| 19 | "Every handover is recorded" was not true at steps 6 and 12 | Both record who handed over |
| 20 | "Storage does not allow deletion" contradicted planned erasure | Storage refuses deletion until the retention period ends. In P1 nothing is erased |
| 21 | Signature time rules differed (SRS "made", SDS "received"); opening a case in P1 needs the rule | FR-SIG-02 moves to P1 and says "received by the Auditor" |
| 22 | `cms_app` lost the advisory-lock functions with PUBLIC | It is granted them explicitly |
| 23 | Wording claimed more than the design gives | Corrected in both PDFs: "administrator accounts", "shows ... unless", no claim that the checkpoint proves true time, outside timestamps not used by choice |

## Consequences
- The signing program now also opens files, checks receipts and fingerprints the downloaded report. It is decided in B1.
- New limits are stated in the PDF: the Auditor server's administrator alone can move the clock or lift a hold.

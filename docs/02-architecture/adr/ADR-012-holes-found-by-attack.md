# ADR-012: Holes found by an independent attack on the design

**Status:** Accepted, 2026-12-11. Amends [ADR-006](ADR-006-ledger-is-master-copy.md), [ADR-007](ADR-007-admins-no-case-content.md), [ADR-009](ADR-009-incident-and-hold-release.md) and [ADR-011](ADR-011-holes-found-in-design.md). No. 2 replaced by [ADR-063](ADR-063-files-are-chosen-in-the-browser.md), 2026-12-30: the signing program reads no file.

## Context
An independent reviewer attacked the written design as a corrupt administrator, officer and analyst. The first three holes below let a false record pass every check.

## Decision
| # | Hole | Decision |
|---|---|---|
| 1 | A correction could change anything, so it went around the reviews and the two-person rule | Only descriptive fields can be corrected. Never a user, role, certificate, fingerprint, seal number after acceptance, decision or assignment |
| 2 | The server worked out the file fingerprint that the officer signs | The signing program on the officer's computer reads the file, works out the fingerprint itself, and refuses to sign if the two differ |
| 3 | The Auditor checked who signed, but not whether that person may do it | Before storing a block, the Auditor checks the role, the case, the state, the two-person rule and "never the author" |
| 4 | No one was named for the main server or the storage | One named person for each. The main server's master password is sealed in two halves. The storage mode does not let even its administrator delete a file |
| 5 | The 30-second comparison trusted the stored block codes | It recalculates the code of every block |
| 6 | The Database Admin's upkeep rights could lock tables and stall the comparison | That account may only view health figures. Upkeep runs automatically or under the emergency account. No comparison for 60 seconds is an alert |
| 7 | PostgreSQL's own background messages would raise false alerts | The rule applies only to lines from a signed-in account |
| 8 | A hold block cannot be saved while the case is changed | The Auditor's own entry **is** the hold. Its block is added after the restore |
| 9 | A changed or lost evidence file could not be restored | Evidence files are copied every night to a second write-once store. If a file cannot be restored, the release says so and the court package shows it |
| 10 | The Auditor's copy was trusted without a check | Before a hold or restore the Auditor checks its own chain, signatures and checkpoint. After being restored from backup it first fetches the blocks and holds it missed |
| 11 | A block not yet at the Auditor could be removed unseen | The screen says "Signed, awaiting Auditor" until the receipt, and the signing program keeps a list of what was signed |
| 12 | A block could be back-dated so that a withdrawn certificate passes | Signatures are judged by the time the Auditor received the block. A late block is marked and raises an alert |
| 13 | The offline verifier did not say whose key it trusts | The Auditor's key and the verifier's fingerprint are printed and signed on paper at installation. They are never read from the package (P2) |
| 14 | A fingerprint mismatch left no record | It is a signed block, shown in the court package |
| 15 | A software update would look like an attack | A maintenance window, opened and closed by the Auditor and the Lab Manager, with a full check at the end |
| 16 | Any IO could open any case | An IO sees their own cases; an analyst sees their assigned items |
| 17 | The Super Admin and Lab Manager together could become an officer | The officer and the Auditor are told of every change. Named openly as a limit |
| 18 | An alert at night reached nobody | The Auditor server shows and sounds it in a room staffed day and night; the organisation names the room |
| 19 | A whole-ledger hold could lock itself if a certificate expires | The Auditor's and the Lab Manager's certificates can still be replaced during a hold |
| 20 | A lock PIN's stored form could be lost or changed unseen | Its fingerprint (of the encrypted form) is in the block, and the Auditor keeps the encrypted form without the key |

## Consequences
- The signing program does more than sign: it also reads and fingerprints files. This is part of the B1 ADR.
- **What remains** is stated in the customer PDF, under "What the system cannot do".

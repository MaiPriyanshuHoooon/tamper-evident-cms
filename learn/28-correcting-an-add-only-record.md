# 28 Correcting a record that cannot be changed

**Analogy:** in a bound register, a wrong entry is not rubbed out. A new line says which entry was wrong, what is right and why, and the officer signs it.

**Technical:**
- The ledger is add-only, so a correction is a new record that points to the earlier one.
- The value that counts is worked out: take the first record, then apply each correction of it in order.
- Because it is worked out from the records, anyone holding a copy of the ledger gets the same answer.
- The corrected data is read by the same checks as the first data. There is no second set of rules to drift apart.

**In our system:**
- FR-LED-05, SDS §3.5; code in `server/internal/cases/correct.go` and `server/internal/workflow/correct.go`.
- Only listed fields can be corrected. What identifies a device or a case (its legal numbers, sections, court and police station) also needs a Lab Manager's signature.

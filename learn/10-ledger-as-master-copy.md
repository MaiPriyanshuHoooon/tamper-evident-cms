# 10 The ledger as master copy

**Analogy:** the bound register is the truth; the loose index cards on the desk are copies made from it. If a card disagrees with the register, the card is wrong.

**Technical:**
- A block holds every recorded field, the DSC signature and the signer's certificate. The block code covers all of them.
- The case tables (what screens read) are a working copy built from the blocks. One function turns blocks into rows, and it is used when saving, when checking and when rebuilding.
- A check rebuilds the rows and compares them with the tables. A changed seal number is found even though no block changed.
- Secrets such as a lock PIN are the one exception. They never enter the ledger, because a block can never be removed.

**In our system:**
- Dropping the case tables and rebuilding them from the blocks gives identical tables.
- Four layers protect it: no person's account can change the tables; the Auditor compares the tables with its own copy every 30 seconds and is alerted to any other command; a check whenever a case is opened; a full check every hour.
- If a table is changed, the original is rebuilt from the blocks. If blocks are changed, they are restored from the Auditor's copy (ADR-006).

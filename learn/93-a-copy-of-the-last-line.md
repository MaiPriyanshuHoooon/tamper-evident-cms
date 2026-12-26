# Keep a copy of the last line somewhere else

**Everyday picture.** Each page of a register carries the total of the page before. Nobody can change an old page without spoiling the next one. But somebody can tear out the last pages, and what is left still adds up. So every hour a second office notes the last page number and its total.

**The technical picture.** A **hash chain** gives each entry a code made from the entry and the code before. The newest code is the **head**. It stands for everything before it. A head kept on another computer shows later that entries were cut off (the number went down) or written again (the code at that number differs).

**Why signed.** The Auditor server signs what it states. The main server can show later what the Auditor said, and nobody on the way can put other words in its mouth.

**What the system does.** The Auditor's audit log and alerts are chained. Each hour the main server takes the signed heads and keeps them in a table that only takes new rows. A head that no longer fits is an alert.

**Where.** `server/internal/feed/heads.go`, `server/internal/auditor/heads.go`, ADR-057.

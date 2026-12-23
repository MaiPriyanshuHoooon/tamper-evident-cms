# Numbering without gaps

- A list is moved from one machine to another. How does the receiver know that nothing was taken out on the way?
- **Number every entry** 1, 2, 3 and so on. A missing number is then a finding.
- **A database's own counter is not enough.** It gives a number at once, even if the change is then undone. That leaves gaps that mean nothing.
- **Use one counter row instead.** The change that adds an entry also raises the counter. If the change is undone, so is the number.
- The counter row is locked until the change is saved. So entries are saved in the order of their numbers, and a later number never arrives before an earlier one. The price: entries are written one at a time, so each change must be short.
- **The last entry** leaves no gap when removed. So the receiver also keeps the newest code of its chain, and the next number shows the gap later.
- A number only covers what was numbered. A sender in wrong hands can leave something out before it gets a number.
- Where: `server/internal/db/migrations/0025_audit_numbers.sql`, `server/internal/auditor/auditlog.go`.

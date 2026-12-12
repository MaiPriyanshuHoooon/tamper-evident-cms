# 14 Encrypting a single field

**Analogy:** the phone's lock code is written on a slip and put in a small safe. The register only says "a slip is in the safe". The key to the safe is kept in another room.

**Technical:**
- One value, such as a device's lock PIN or pattern, is encrypted before it is stored. The key is held outside the database and its backups.
- A database copy or backup therefore shows only scrambled bytes.
- The value never enters the ledger or the logs. A ledger block can never be removed, so a secret there would stay for ever.

**In our system:**
- Only the analyst assigned to that item can reveal the PIN. Each reveal is DSC-signed (one click) and becomes a block that records who revealed it and when, but not the PIN.
- Everyone else sees "Held, hidden".
- A pattern is entered on a 3 × 3 grid, with a keyboard alternative (ADR-007).
- Limit: someone who controls the whole server could still reach the key. The access gateway and live alert limit and detect this.

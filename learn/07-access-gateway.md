# 07 Access gateway

**Analogy:** the only door to the strong room has a camera, and the film goes straight to the inspector's office, not to the guard.

**Technical:**
- A bastion, or privileged-access tool. Administrators sign in to the gateway, which opens the server or database session for them and records every command.
- The firewall blocks direct logins.
- Recordings are copied to the Auditor server at the same moment, and admins can't turn recording off.

**In our system (P2):** the Super Admin's database account has no read or write on case tables, so an `UPDATE evidence_items …` is refused and raises a live alert. Someone with full control of the server could still make the change; the live alert and the hourly check detect it, and the gateway recording shows who ran it and when.

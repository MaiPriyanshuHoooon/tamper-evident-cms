# 07 Access gateway

**Analogy:** the only door to the strong room has a camera, and the film goes straight to the inspector's office, not to the guard.

**Technical:**
- A bastion, or privileged-access tool. Administrators sign in to the gateway, which opens the server or database session for them and records every command.
- The firewall blocks direct logins.
- Recordings are copied to the Auditor server at the same moment, and admins can't turn recording off.

**In our system:** if the Database Admin runs `UPDATE evidence_items …`, the hourly check catches the change, and the gateway recording shows who ran it and when (Situation 3 in the pipeline PDF).

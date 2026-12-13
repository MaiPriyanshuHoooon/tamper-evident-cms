# 16 Signing sittings and session actions

**Analogy:** a staff member shows a pass once at the gate and works inside for the day. The vault door still needs a signature at every opening.

**Technical:**
- The DSC PIN is typed once, at sign-in, into the signing program on the officer's own computer. The web page never asks for it. After 30 minutes idle the token locks: the officer stays signed in, and the next signature asks for the PIN again. Sign-out or removing the token ends the sign-in too.
- Inside a sitting, a DSC signature is one click on "Sign", after the content has been shown on the officer's own computer.
- Only custody and decision actions need a DSC signature. The only **session actions** are the report download at step 10 and comments. They change no record. A session action is a ledger block that holds the number of the sign-in record instead of a signature, marked "session".
- The Auditor receipts it and checks the role, case, state and time. It refuses a block marked "session" for any action that needs the DSC.

**In our system:**
- FR-AUTH-05, FR-SIG-05 and FR-WF-09 (the list of actions that need a DSC).
- Session actions: report download at step 10, and comments. A lock-PIN reveal and every correction are DSC-signed.
- **Limit:** a token left plugged in leaves a 30-minute window. Officers take the token when they leave the desk.
- **Limit:** a session action rests on the server's record and the Auditor's receipt, so a session action never changes a record, custody or decision (ADR-014).

# 12 Signatures that outlive certificates

**Analogy:** a cheque signed with a pen whose licence ran out last year. It was valid the day it was signed, so you must check it against that day, not today.

**Technical:**
- A DSC expires after about two years. A trial can take longer.
- Checking an old signature against today's date would wrongly fail it.
- So we keep the evidence with the signature: the full certificate chain and the newest revocation list at that moment.
- The Auditor's signed hourly checkpoint proves the block existed by a given time. The check then asks: was the certificate valid at that time?

**In our system:**
- No outside network is used. Revocation lists arrive on removable media each week as a recorded two-person step, and the system warns if the newest is over 7 days old.
- The Auditor server is the clock for all servers; its difference from Indian Standard Time is recorded monthly (ADR-008).
- Keeping the chain and list, and checking as at the time the Auditor received the signature, start in P1. Importing new revocation lists is P2.

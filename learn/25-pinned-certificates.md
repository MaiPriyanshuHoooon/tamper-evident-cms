# Pinned certificates

**The problem.** A web browser trusts any certificate signed by one of many authorities. Two servers that only ever talk to each other do not need that.

**The idea.** Each server writes down the SHA-256 fingerprint of the other's certificate. When they connect, each compares the certificate it is shown with that fingerprint.

- A different certificate is refused, even one with the same name.
- The other side must also prove it holds the private key. TLS does this itself.
- The certificate's validity dates are still checked.

**The cost.** A new certificate means writing down its new fingerprint.

**Here.** The main server and the Auditor server use this for the block feed (ADR-019).

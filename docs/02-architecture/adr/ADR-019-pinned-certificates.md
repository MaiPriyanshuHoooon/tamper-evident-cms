# ADR-019: The two servers pin each other's certificate

**Status:** Accepted, 2026-12-22, under the general approval of that date; to be confirmed (D-32)

## Context
The main server and the Auditor server must each know that they are talking to the other (NFR-SEC-02). There are only two ends, on a network with no outside certificate authority. An authority inside the organisation would be one more key that could be used to make a false server.

## Decision
- TLS 1.3 only, with a certificate on both sides.
- Each server is given the SHA-256 of the other's certificate at installation. It accepts that certificate and no other, and only inside its validity dates.
- No certificate authority and no host name is checked.

## Consequences
- Replacing a certificate means changing the fingerprint on the other server.
- A certificate that expires stops the feed. Blocks wait and are sent after the replacement. Nobody is warned before the date yet.

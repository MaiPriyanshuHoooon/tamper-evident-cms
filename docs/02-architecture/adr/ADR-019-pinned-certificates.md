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

## Added 2026-12-26: the command log has its own certificate
- **Context:** the database log was sent with the main server's certificate. Whoever acted as the web server could post lines first, and the Auditor dropped the real line with the same session and number as already known.
- **Decision:** `cms-dblog` has a certificate of its own. The Auditor server takes `POST /dblog` on an address of its own (`dblog_listen`, `dblog_fingerprint`), as it does for the gateway. The main server's certificate is not accepted there, and the link of the main server has no `/dblog`. A line that arrives again with other content than the one kept raises an alert; the first stays.
- **Consequences:** one more certificate, fingerprint and port at installation. Without the two entries the Auditor takes the log from nobody and alerts that none arrives. An installation of an earlier release must add them at the update.


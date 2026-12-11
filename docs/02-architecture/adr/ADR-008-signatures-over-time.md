# ADR-008: Signatures that can be checked years later, with no outside network

**Status:** Accepted, 2026-12-11.

## Context
A DSC expires after about two years; a trial can take longer. Checking an old signature against today's date would wrongly fail. The usual answers, online timestamping (RFC 3161) and online revocation checks (OCSP), need an outside network. The one-time password by SMS needed one too.

## Decision
- **Keep the evidence with the signature:** the full certificate chain and the newest revocation list held at that moment.
- **Check as at signing time.** The Auditor's signed hourly checkpoint proves the block existed by then, so the check asks whether the certificate was valid at that time.
- **Revocation lists** arrive on removable media, weekly, as a recorded two-person step. The system warns when the newest is more than 7 days old.
- **Clock.** The Auditor server is the clock for all servers. Its difference from Indian Standard Time is compared and recorded monthly.
- **One-time codes** come from an authenticator device (TOTP, RFC 6238), which needs no network. Alerts appear in the application. No SMS.

## Consequences
- This follows the Controller of Certifying Authorities: a signature stays valid if the certificate was valid when signing, provided the certificates and revocation data were kept.
- No outside network is needed at any step.
- Proof of time comes from inside the organisation. If stronger proof is wanted, a checkpoint can be hand-carried each week to a licensed timestamping service. This needs no software change and is left to the organisation.

## Open points for the organisation
- **Clock source.** CERT-In's directions of 28 April 2022 ask government bodies to keep all clocks traceable to the national time servers (NIC or NPL). They do not say how an isolated network should comply. A satellite clock receiver on the Auditor server would meet this without a network link; the organisation decides.
- **Storing times in UTC.** Rules making Indian Standard Time the official reference were reported in August 2026 and may take effect in early 2027. The text was not available to us. Every screen and court document already shows IST; the law officer should confirm that storing UTC internally is acceptable.

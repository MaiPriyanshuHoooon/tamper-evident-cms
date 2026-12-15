# Checking a signature after its certificate has expired

A DSC certificate is valid only for a set period. Evidence may be checked in court years later, when the certificate has long expired.

## The idea
- When a signature is saved, the system keeps the signer's **certificate chain** (signer, issuer, root) and the hash of the **newest revocation list** from the issuer.
- The Auditor gives a **receipt** when it receives the block. The receipt records the time.
- A later check asks: *was this certificate valid, and not withdrawn, at the time of the receipt?* It does not ask whether the certificate is valid today.

## The checks, in order
1. The chain leads to the trusted offline root, at the receipt time.
2. The certificate is the one registered for the officer.
3. A revocation list named in the signature is stored, comes from the signer's issuer, and is signed by that issuer.
4. The certificate is not on that list with a withdrawal time at or before the receipt time.
5. The signature matches the signed content.

## In this system
`auth.CheckSignature` (server/internal/auth/revocation.go). Revocation lists are kept in the add-only table `revocation_lists`, keyed by their SHA-256.

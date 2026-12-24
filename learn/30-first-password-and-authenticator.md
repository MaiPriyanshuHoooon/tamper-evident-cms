# 30 The first password and authenticator

**Analogy:** a new bank card arrives. You choose your PIN alone, and the bank counts it only when you have used it once correctly.

**Technical:**
- A one-time code needs a secret that both the server and the authenticator device hold (TOTP, RFC 6238).
- The server makes the secret and shows it once, as text and as an `otpauth` address.
- It is not saved at once. The officer first types a code. This proves that the device holds the right secret. A mistake then costs nothing.
- The server remembers which code was used, so the same code cannot be used to sign in.
- Before any of this the officer proves who they are with the DSC: nobody has a password yet.
- A second set-up is refused. Otherwise a person with a stolen token could replace the password and the device.

**In our system:**
- FR-AUTH-01; SDS §12; code in `server/internal/api/setup.go`.
- The password is stored as an Argon2id hash, the secret encrypted (NFR-SEC-01).
- A forgotten password or a lost device: two persons reset it, and the officer sets it again (learn/63).

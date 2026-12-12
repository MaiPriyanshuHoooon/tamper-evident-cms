# 15 Sign what you see

**Analogy:** you would not sign a paper held face down by a clerk. You read it, on your own desk, and then sign.

**Technical:**
- The DSC token signs bytes. It does not know what they mean.
- If the screen comes from a server that has been tampered with, the screen could show one thing and send other bytes to the token.
- So the program that talks to the token shows the content **itself**, on the officer's own computer, before the officer signs.

**In our system:**
- The signing program shows what is about to be signed, and the officer clicks "Sign". The PIN is typed once per sitting, into the signing program and never the web page (FR-SIG-04, FR-SIG-05).
- One signature covers one screen. Nothing unseen is signed in a batch (ADR-010).
- An officer can therefore say in court exactly what they signed.

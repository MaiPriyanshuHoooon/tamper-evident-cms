# 02 Digital signatures and DSC

**Analogy:** a signature that only your hand can make, which anyone can check against your known signature card.

**Technical:**
- The officer's private key, which never leaves the USB token, signs the content.
- Anyone with the officer's certificate (public key + identity, issued under India's CCA) can verify the signature.
- If the content changes by one byte, the signature fails.

**In our system:**
- Every workflow action is signed with the acting officer's Class 3 DSC.
- The server shows the exact content to be signed, the officer's PC signs it through a local helper, and the server verifies the signature before writing the block.
- An admin can't produce an officer's signature, so an edited block fails verification.

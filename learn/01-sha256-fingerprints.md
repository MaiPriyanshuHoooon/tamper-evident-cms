# 01 SHA-256 fingerprints

**Analogy:** a fingerprint for a file. Change one character in a 10 GB file, and the fingerprint is completely different.

**Technical:**
- SHA-256 turns any input into 32 bytes (64 hex characters).
- It is infeasible to find two inputs with the same output, or to work back from the output to the input.
- It is calculated in one pass over the data, so a large file is **streamed** in chunks and never loaded whole.

**In our system:**
- Every uploaded file is fingerprinted on receipt, and the file is stored under its fingerprint.
- The analyst's image fingerprint must match the recorded one, or the step stops.
- Block codes and Merkle nodes are also SHA-256.
- We store "SHA-256" next to every value, so the algorithm can be changed later if ever needed.

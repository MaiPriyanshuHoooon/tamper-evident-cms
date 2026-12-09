# 06 Write-once storage

**Analogy:** writing in ink on a page that is then laminated. It can be read forever, but never changed.

**Technical:**
- WORM (write once, read many) storage refuses to modify, overwrite or delete a file until its retention period ends.
- On a NAS this is a locked share or volume setting; in software, files are created once and never opened for writing again.

**In our system:**
- Evidence files are stored under their SHA-256 fingerprint.
- Saving the same file twice is a no-op.
- A changed file would need a new fingerprint and a new signed block, so it can never silently replace the old one.

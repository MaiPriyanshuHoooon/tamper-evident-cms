# A paper that points to the record

**Everyday picture.** A parcel slip has a tracking number. The slip can be forged or changed with a pen. The number lets anybody look up what the courier's book says.

**The technical picture.** A printed receipt carries the number of a ledger block and its code, the SHA-256 of the block. The same code cannot be made for different content. But the paper itself is not signed: somebody could print the right code beside wrong words. So the code only says which record to look at. The words are compared with the record.

**Keep the code small.** A QR code can be read by any phone. It holds only what is needed to find and compare the record. No name, password, lock code or link.

**Where.** `server/internal/api/handover.go`, `web/src/receipt.tsx`.

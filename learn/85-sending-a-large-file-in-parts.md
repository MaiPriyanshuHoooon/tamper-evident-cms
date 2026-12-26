# Sending a large file in parts (FR-ITEM-03)

## The problem
One request for a large file has to succeed from the first byte to the last. If the connection breaks at the end, all of it is sent again.

## The idea
- Cut the file into parts of one size.
- Send one part at a time. The server answers how much it now has.
- After a break, ask the server how much it has, and go on from there.

## Care needed
- **The server decides where to go on.** The sender may believe a part arrived when it did not.
- A part counts only when all of it is on disk. Half a part is cut off again.
- Write the bytes first, then the note that they are there. A crash between the two loses a part, never invents one.
- The pieces are not yet the file. Check the fingerprint of the whole file before it becomes evidence.
- Unfinished files take room. Limit their number and size, and remove old ones.

## In this project
`server/internal/partial/partial.go`, `server/internal/api/uploadparts.go`, `web/src/upload.ts`. Decision: ADR-050.

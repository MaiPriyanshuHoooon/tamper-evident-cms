# A fingerprint in pieces

## The problem
- The browser has SHA-256 built in, but it takes a file only as a whole, in memory. A disk image of 500 GB does not fit.

## The idea
- SHA-256 works through a file in blocks of 64 bytes. After each block it holds only 8 numbers, its *state*.
- So the file can be read piece by piece: read 2 MB, work the state on, forget the 2 MB, read the next.
- A piece may end in the middle of a block. The left-over bytes wait for the next piece.
- At the end a bit "1", zeros and the length of the file are added. The state is the fingerprint.

## How it is checked
- The same bytes must give the same fingerprint as another, trusted program. The test does this for every length from 0 to 200 bytes, cut at different places, and for 528 MB.
- Lengths around 55, 56, 63 and 64 bytes matter most: there the end of the file needs one more block.

## What it does not prove
- Only that the file was read right. Who runs the page can still give another fingerprint (ADR-063).

## Where it is used
- `web/src/sha256.ts`, for files larger than 8 MB.

# The QR code of a key

## Everyday analogy
A long account number can be copied by hand, or a camera can read it from a printed square. The square holds the same characters.

## The technical picture
- An authenticator device and the server share one secret key. Both work out the six digits from the key and the time.
- A QR code is that key, with the rules (6 digits, every 30 seconds), written as black and white squares.
- Extra squares repair a part that the camera cannot read.
- The squares are not a lock. Whoever can see them has the key, so they are shown once, to the officer alone.

## Where it is used
- `web/src/qr.tsx`, at account set-up on both servers. ADR-044.

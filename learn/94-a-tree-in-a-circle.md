# A tree in a circle

**Everyday picture.** A family tree on a wall is wide at the bottom and thin at the top. Draw the oldest person in the middle and each generation on a ring around, and the same tree fits a round table.

**The technical picture.** In a tree where every node has two children, level `n` has `2^n` places. Place `i` of level `n` gets the angle `(i + 0.5) / 2^n` of a full turn, and the ring `n`. A parent then always stands in the middle between its two children, with no search and no table.

**The way to the root.** The parent of place `i` is place `i / 2`, without the rest. From leaf 5: 5, 2, 1, 0. That is also the way a proof goes in a Merkle tree: a few steps up, however many leaves there are. 64 leaves need 6 steps; a million need 20.

**Where.** It was the picture behind the sign-in until F5.33. The real trees of the system are in `server/internal/merkle`.

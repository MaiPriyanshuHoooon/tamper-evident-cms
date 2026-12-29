# Growing a fingerprint

**Everyday picture.** Comb wet hair that lies in every direction. After a few strokes it lies in lines. Where two directions meet, a line ends or splits in two.

**The technical picture.** The page starts with noise: each pixel gets a value by chance. Then each pixel is replaced by a sum of its neighbours: those along the ridge count for it, those half a ridge beside it count against it. After five rounds only lines are left, 8.6 pixels apart. Nobody draws the endings and the forks; they appear where the lines do not fit together.

**Which way does a ridge run?** A real print has *cores*, where ridges turn back, and *deltas*, where three directions meet. The direction at a place is half of the angles to the deltas less those to the cores. Two cores and two deltas give a whorl, one of each a loop.

**Same start, same print.** The chance comes from a fixed start number. So the same print grows each time, and so do its codes. One other start number gives other ridges, and every SHA-256 code is another one. That is what the picture shows: other content, other code.

**Beside the page, not in it.** Growing four prints takes some tenths of a second. It runs in a *web worker*, a second thread of the browser, so that typing never waits.

**Where.** `web/src/print.ts` (`grow`, `direction`), `web/src/print.worker.ts`.

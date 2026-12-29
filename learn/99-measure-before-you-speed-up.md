# Measure before you speed up

**Everyday picture.** A visitor waits long at a counter. You buy a faster printer. The visitor still waits, because the clerk took a slow walk to the counter each time. Time the parts first, then change the slow one.

**What was measured (F5.34).** The pages felt slow. A hidden browser clicked through them and noted three times: when the new data was there, when the page stood still, and how long each picture took to draw.
- Drawing one picture took about 1 millisecond, so drawing was not the cause.
- The data was there after 30 to 120 milliseconds.
- The page stood still only after 600 to 960 milliseconds. The motion itself was the wait.
- An empty page also ran at 30 pictures a second instead of 60. The Mac's battery was at 3 %. On mains power it was 60 again. No code of ours can change that.

**What was done.**
1. **Shorter motion.** A part moves for 0.2 seconds, and the parts follow each other closely.
2. **Do the work once.** The filter of a column reads every cell. It did so at each redraw: 15 milliseconds for 1,000 cases. Now it is kept for as long as the list is the same (`useMemo`).
3. **Stop early.** A panel offers at most twelve words, so a longer list is no longer sorted.
4. **First things first.** The picture behind the sign-in starts after the form stands.

**The rule.** An answer after 0.1 seconds feels immediate. After about one second the officer notices the wait. Motion may use the time between, not add to it.

**Where.** `web/src/ui.tsx` (`Table`), `web/src/colfilter.tsx` (`filterable`), `web/src/styles.css` (`.arriving`), `web/src/backdrop.tsx` (`AFTER_MS`).

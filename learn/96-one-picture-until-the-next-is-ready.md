# One picture until the next is ready

**Everyday picture.** In a theatre the curtain falls, the stage is changed, and the curtain rises. Nobody sees the empty stage. A page that shows grey boxes for a blink between two full pages is a stage changed with the curtain up.

**The technical picture.** `document.startViewTransition(callback)` keeps a picture of the old page on the screen while the callback works. The new page is drawn in the callback and its data is read. When the callback is done, the browser fades from the old picture to the new page.

**The rule that keeps it honest.** The curtain may not stay down for long: after 0.4 seconds the new page is shown as it is, with its grey boxes. The page counts its open requests. It is ready when the count is zero twice in a row, because one answer can start the next request.

**Where.** It was in `web/src/motion.tsx` for one day. The fade drew two pages over each other, so it was taken out (ADR-061). Read `97-what-an-animation-leaves-behind.md` next.

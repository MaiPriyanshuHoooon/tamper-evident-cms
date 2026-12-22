# Motion without slowing the page

**Everyday picture.** Sliding a printed sheet across a desk is quick. Writing the sheet again in a new place, sixty times a second, is not.

**How a browser draws.** It works out where everything goes (*layout*), colours it in (*paint*) and puts the layers together (*compositing*). A screen is redrawn many times a second, so each frame has very little time.

**Cheap and costly changes.**
- `transform` (move, scale) and `opacity` usually need only the last step. The sheet is slid or faded.
- Changing width, height or place (`top`, `left`) makes the browser do layout again, for that element and often for its neighbours.

So move and fade; set sizes once.

**Long tasks.** One thread runs the page's script and also layout. A piece of work that holds it for more than 50 milliseconds is called a long task. Meanwhile the page does not answer clicks, and animations that need that thread stop. Drawing hundreds of rows at once is such work. Drawing fewer rows first helps more than removing the motion.

**View Transitions.** The browser takes a picture of the old page, the page is changed, and the picture fades into the new one. The screen is held still while the change is made, so a large change shows as a pause.

**Less motion.** Some people are unwell when things move. Their computer has a setting for it, and a page can read it (`prefers-reduced-motion`).

**Here.** The web screens (ui-spec §6, walkthrough F5.8). No animation library is used.

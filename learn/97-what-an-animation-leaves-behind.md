# What an animation leaves behind

**Everyday picture.** A lamp is turned down slowly. When the hand lets go of the knob, a good lamp stays dark. A bad one springs back to full light. For a blink the whole room is bright.

**The technical picture.** A CSS animation changes a value only while it runs. After its last frame the element has its own value again, unless `animation-fill-mode` says "keep the last one" (`forwards` or `both`).

**The fault it made here.** The browser fades the old page out with `fill-mode: both`. That value is inherited from the group around it. Our rule `::view-transition-group(page) { animation: none }` was meant to stop the group from moving. But `animation` is a short form: it sets every part, also the fill mode, back to its first value. So the old page faded to nothing and then stood there in full for one frame, before the browser took it away. That was the flicker.

**How it was found.** Not by reading, but by recording: every frame of a change of page was saved and compared with the one before. One frame differed twice as much as any other.

**Remember.** A short form resets what you do not name. And a flicker is one frame: record it.

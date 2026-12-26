# A chart that does not need colour

**The problem.** A chart is quick to compare. But some readers do not tell colours apart, some use a screen reader, and some read it printed in black and white.

**The rule used here.**
- The name and the number of each bar are written as text. The bar only helps the eye, and is hidden from screen readers.
- One colour, one series: no key to match.
- The table with the same numbers stays.
- The bar's width is a share of the line, not a picture scaled as a whole. The text keeps its size on a narrow screen.

**Where.** `web/src/charts.tsx`, `web/src/figures.tsx`.

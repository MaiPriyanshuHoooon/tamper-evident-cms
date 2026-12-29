import { renderToString } from "react-dom/server";
import { expect, it } from "vitest";
import { codeAt } from "./backdrop";
import { PasswordInput } from "./password";
import { grow, POINTS, pointsOf, SPOTS, squareAt } from "./print";
import { Marked } from "./search";

it("a password is hidden until the officer asks", () => {
  const html = renderToString(<PasswordInput aria-label="Password" name="password" autoComplete="current-password" />);
  expect(html).toContain('type="password"');
  expect(html).toContain('aria-pressed="false"');
});

it("marks what was looked for, also when it holds signs of a pattern", () => {
  const html = (text: string, words: string) => renderToString(<Marked text={text} words={words} />).replaceAll("<!-- -->", "");
  expect(html("FIR 142/2026 (North)", "142 (nor")).toBe("FIR <mark>142</mark>/2026 <mark>(Nor</mark>th)");
  expect(html("FIR 142/2026", " ")).toBe("FIR 142/2026");
});

it("a grown print is the same each time, and another print has other ridges at every place that shows a code", () => {
  const whorl = grow("whorl"), loop = grow("loop");
  expect(grow("whorl")).toEqual(whorl);
  for (const spot of SPOTS) expect(squareAt(loop, spot)).not.toEqual(squareAt(whorl, spot));
  const points = pointsOf(whorl);
  expect(points).toHaveLength(POINTS * 3);
  expect(points.every((v) => Math.abs(v) < 1)).toBe(true);
});

it("a place shows its old code until the wave comes, none in the wave, and then the new one", () => {
  const left = SPOTS[0]![0], right = SPOTS[1]![0];
  expect(codeAt(5, left, false)).toEqual({ shown: 1, next: false });
  expect(codeAt(10.5, left, false).shown).toBe(0);
  expect(codeAt(13, left, false).next).toBe(true);
  expect(codeAt(13, right, false).next).toBe(false);
  for (const [x] of SPOTS) expect(codeAt(19.99, x, false)).toEqual({ shown: 1, next: true });
});

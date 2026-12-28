import { renderToString } from "react-dom/server";
import { expect, it } from "vitest";
import { pathToRoot } from "./backdrop";
import { PasswordInput } from "./password";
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

it("the way of a leaf ends at the root", () => {
  expect(pathToRoot(5)).toEqual([[6, 5], [5, 2], [4, 1], [3, 0], [2, 0], [1, 0], [0, 0]]);
});

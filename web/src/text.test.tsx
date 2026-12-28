import { renderToString } from "react-dom/server";
import { expect, it } from "vitest";
import { t, tx } from "./text";

it("fills the blanks of a text, also with parts of the page", () => {
  expect(t("{n} items of {ref}", { n: 2 })).toBe("2 items of {ref}");
  expect(renderToString(<p>{tx("Case {ref} is open", { ref: <b>318/2026</b> })}</p>).replaceAll("<!-- -->", "")).toBe("<p>Case <b>318/2026</b> is open</p>");
});

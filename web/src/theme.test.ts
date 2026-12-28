import { describe, expect, it } from "vitest";
import auditorPage from "../auditor/index.html?raw";
import page from "../index.html?raw";
import css from "./styles.css?raw";
import { themeOf } from "./theme";

const tokens = (from: string) => {
  const block = css.slice(css.indexOf(from)).split("}")[0]!;
  return Object.fromEntries([...block.matchAll(/--([\w-]+): (#[0-9a-f]{6});/g)].map((m) => [m[1]!, m[2]!]));
};
const light = (hex: string) => {
  const [r, g, b] = [1, 3, 5].map((i) => parseInt(hex.slice(i, i + 2), 16) / 255).map((c) => (c <= 0.04045 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4));
  return 0.2126 * r! + 0.7152 * g! + 0.0722 * b!;
};
const contrast = (a: string, b: string) => {
  const [x, y] = [light(a), light(b)].sort((p, q) => q - p);
  return (x! + 0.05) / (y! + 0.05);
};

describe("the two themes", () => {
  it.each([[":root {"], [':root[data-theme="dark"] {']])("%s words can be read on every surface", (from) => {
    const c = tokens(from);
    for (const words of ["text", "text-2", "accent"]) {
      for (const on of ["page", "panel", "card", "head", "input"]) expect(contrast(c[words]!, c[on]!), `${words} on ${on}`).toBeGreaterThanOrEqual(4.5);
    }
    expect(contrast(c["accent-ink"]!, c.accent!)).toBeGreaterThanOrEqual(4.5);
    expect(contrast(c["on-red"]!, c.red!)).toBeGreaterThanOrEqual(4.5);
  });

  it("are not recoloured by the browser or by Dark Reader", () => {
    for (const html of [page, auditorPage]) expect(html).toContain('<meta name="darkreader-lock" />');
    expect(css.match(/color-scheme: .+;/g)).toEqual(["color-scheme: only light;", "color-scheme: only dark;"]);
  });

  it("starts light, and takes nothing but dark from the browser's memory", () => {
    expect([null, "", "purple", "light", "dark"].map((kept) => themeOf(kept))).toEqual(["light", "light", "light", "light", "dark"]);
  });

  it("is not used on paper", () => {
    expect(css.lastIndexOf("@media", css.indexOf('[data-theme="dark"]'))).toBe(css.indexOf("@media screen"));
  });
});

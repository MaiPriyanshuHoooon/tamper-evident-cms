import { renderToString } from "react-dom/server";
import { describe, expect, it } from "vitest";
import { App } from "./App";

describe("App", () => {
  it("shows the system name, and never claims to be tamper-proof", () => {
    const html = renderToString(<App />);
    expect(html).toContain("Tamper-Evident Case Management System");
    expect(html.toLowerCase()).not.toContain("tamper-proof");
  });
});

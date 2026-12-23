// Finding M1 of the code review of M6: the bell says "0" only when there is nothing, not when the number is not known.
import { renderToString } from "react-dom/server";
import { describe, expect, it } from "vitest";
import type { Me } from "./api";
import { TopBar } from "./ui";

const bell = (role: Me["role"], alerts?: number) =>
  renderToString(<TopBar me={{ user_id: "u", role, name: "N", csrf_token: "t", alerts }} />).replaceAll("<!-- -->", "");

describe("the bell", () => {
  it("shows the number it was given", () => {
    expect(bell("lab_manager", 0)).toContain('aria-label="Alerts: 0"');
    expect(bell("auditor", 3)).toContain('aria-label="Alerts: 3"');
  });

  it("says that the number is not known to those who are given one", () => {
    for (const role of ["lab_manager", "auditor"] as const) {
      expect(bell(role)).toContain('aria-label="Alerts: number not known"');
    }
  });

  it("claims no number for the roles that are given none", () => {
    expect(bell("io")).toContain('aria-label="Alerts"');
  });
});

// A list of cancelled certificates need not have a number (ADR-033). The page says so and makes none up.
import { renderToString } from "react-dom/server";
import { describe, expect, it } from "vitest";
import { RevocationListsView } from "./revocation";

const data = {
  lists: [{ issuer: "CN=Test CA", number: "", this_update: "2026-12-09T06:17:12Z", next_update: "2026-12-16T06:17:12Z", sha256: "ab".repeat(32) }],
  waiting: [{ id: "w1", content: btoa(JSON.stringify({ data: { issuer: "CN=Test CA" } })), started_by: "admin1", expires_at: "2026-12-10T06:17:12Z" }],
};

describe("a list without a number", () => {
  it.each(["lab_manager", "super_admin"] as const)("is said to have none (%s)", (role) => {
    const html = renderToString(<RevocationListsView role={role} data={data} />).replaceAll("<!-- -->", "");
    expect(html).toContain("CN=Test CA · no number");
    expect(html).toContain(role === "lab_manager" ? "The list has no number" : "A list without a number · brought by admin1");
  });
});

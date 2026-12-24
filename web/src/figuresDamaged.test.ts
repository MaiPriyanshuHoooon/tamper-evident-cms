// M10 review C6 (FR-DASH-04): the figures page says why it has no figures when a record is damaged.
import { describe, expect, it } from "vitest";
import { errorFor } from "./api";

describe("a damaged record", () => {
  it("is named in plain words", () => {
    expect(errorFor(409, "", null, "record_damaged").message).toBe(
      "A stored record of a case cannot be read, so the figures cannot be worked out; tell the Auditor.");
  });
});

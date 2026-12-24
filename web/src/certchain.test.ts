// The refusal of a certificate file that leads to no installed root names what the file lacks (FR-ADM-04).
import { expect, test } from "vitest";
import { errorFor } from "./api";

test("a certificate file without its issuing authority is named as such", () => {
  expect(errorFor(422, "", null, "certificate_chain").message).toMatch(/certificate of the authority that issued it/);
});

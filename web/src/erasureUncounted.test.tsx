// F11.2 (FR-RET-02, M11 audit S6): the server sends no number when it cannot count the files.

import { renderToString } from "react-dom/server";
import { describe, expect, it } from "vitest";
import { Erased } from "./erasure";

describe("an erased case whose files cannot be counted", () => {
  it("says so, and does not call the files erased", () => {
    const shown = renderToString(<Erased erasure={{ block: 44, ground: "period_over", method: "clear", media_by: "R. Singh", reason: "Over." }} />);
    expect(shown).toContain("cannot be counted now");
    expect(shown).toContain("The files of this case are ordered to be erased");
    expect(shown).not.toContain("The files of this case are erased");
    expect(shown).not.toContain("No file of the case is left");
    expect(shown).not.toContain("still in the storage");
  });
});

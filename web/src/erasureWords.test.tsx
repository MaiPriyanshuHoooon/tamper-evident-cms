// F11.2 (FR-RET-02): what the page of an erased case says about the files that are still stored.

import { renderToString } from "react-dom/server";
import { describe, expect, it } from "vitest";
import { Erased } from "./erasure";

const shown = (files_remaining: number) =>
  renderToString(<Erased erasure={{ block: 44, ground: "period_over", method: "clear", media_by: "R. Singh", reason: "Over.", files_remaining }} />)
    .replaceAll("<!-- -->", "");

describe("an erased case", () => {
  it("says that a file which another case names stays", () => {
    expect(shown(1)).toContain("1 file is still in the storage");
    expect(shown(3)).toContain("3 files are still in the storage");
    expect(shown(3)).toContain("A file that another case names stays until that case is erased too");
    expect(shown(3)).not.toContain("The files of this case are erased");
  });

  it("is called erased only when no file is left", () => {
    expect(shown(0)).toContain("The files of this case are erased");
    expect(shown(0)).toContain("No file of the case is left in the storage");
  });
});

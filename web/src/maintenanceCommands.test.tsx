// W7 of the review of F6.17: the Auditor's page shows the commands of the emergency account with each window.
import { renderToString } from "react-dom/server";
import { expect, it } from "vitest";
import { MaintenancePageView } from "./maintenance";

it("shows the commands of the emergency account with the window", () => {
  const html = renderToString(
    <MaintenancePageView
      window={null}
      windows={[
        {
          what: "Update", workers: "R. Nair", versions: "", from: "2026-12-15T09:10:00Z", until: "2026-12-15T10:10:00Z",
          ended: "2026-12-15T10:10:00Z", ended_by: "time", matched: null, signers: ["u-au", "u-lm"], entries: [],
          commands: [{ time: "2026-12-15T09:11:00Z", command: "ALTER TABLE cases ADD COLUMN extra_note text" }],
        },
      ]}
    />,
  );
  expect(html).toContain("ALTER TABLE cases ADD COLUMN extra_note text");
});

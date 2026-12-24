// Each waiting change of a user has its own row, and only a change of certificate marks the certificate (M5 C21).
import { renderToString } from "react-dom/server";
import { expect, it } from "vitest";
import { UsersView } from "./admin";
import type { UsersPage } from "./api";

it("describes every waiting change and marks only the certificate that changes", () => {
  const user = (user_id: string, name: string) => ({ user_id, name, role: "analyst" as const, certificate: "change_proposed" as const, active: true });
  const change = (user_id: string, name: string, what: string, new_certificate: boolean) => ({
    user_id, name, role: "analyst" as const, change: what, new_certificate, proposed_by: "Super Admin Sen", confirmer: "Lab Manager",
  });
  const data: UsersPage = {
    users: [user("u-a", "Analyst Das"), user("u-b", "Analyst Bose")],
    waiting: [change("u-a", "Analyst Das", "Deactivate the account", false), change("u-b", "Analyst Bose", "New certificate", true)],
  };
  const out = renderToString(<UsersView data={data} />).replaceAll("<!-- -->", "");
  const rows = out.match(/<tr[ >].*?<\/tr>/g)!.filter((r) => r.includes("<td"));
  expect(rows[0]).toContain("Registered");
  expect(rows[0]).not.toContain("Change proposed");
  expect(rows[0]).toContain("Awaiting confirmation");
  expect(rows[1]).toContain("Change proposed");
  expect(out).toContain("Deactivate the account");
  expect(out.match(/<dd>Analyst (Das|Bose)/g)).toHaveLength(2);
});

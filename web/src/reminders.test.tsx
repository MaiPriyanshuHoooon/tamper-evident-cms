// F5.16: the reminders on an officer's first page.
//
// UNDER TEST
//   RemindersView({ data, now })  in reminders.tsx; data is the answer of GET /api/reminders
//   WaitingView                   also lists the release of a hold and a new list of cancelled certificates
import { renderToString } from "react-dom/server";
import { describe, expect, it } from "vitest";
import { RemindersView } from "./reminders";
import { userChangesOnly, WaitingView } from "./waiting";

const html = (el: React.ReactElement) => renderToString(el).replaceAll("<!-- -->", "");
const now = new Date("2026-12-26T10:00:00Z");
const none = { due: [], seals: [], certificates: [] };

describe("the reminders", () => {
  it("say which cases are overdue or due, with the step and a link to it", () => {
    const page = html(<RemindersView now={now} data={{ ...none, due: [
      { case_ref: "318/2026", due_date: "2026-12-20", overdue: true, step: "accept" },
      { case_ref: "319/2026", due_date: "2026-12-30", overdue: false, step: "receive" },
    ] }} />);
    for (const part of ["Reminders", "318/2026", "Overdue", "20 Dec 2026", "Accept or reject", "#/incoming/318%2F2026", "319/2026", "Due soon", "Receive your items", "#/receive/319%2F2026"]) {
      expect(page).toContain(part);
    }
  });

  it("tell of a broken seal and of certificates that end", () => {
    const page = html(<RemindersView now={now} data={{ ...none,
      seals: [{ case_ref: "318/2026", mark: "M-1", description: "Mobile phone" }],
      certificates: [
        { name: "Manager Meera", until: "2027-01-10T06:00:00Z", own: true },
        { name: "Analyst Rao", until: "2026-12-01T06:00:00Z", own: false },
      ] }} />);
    for (const part of ["Item M-1", "broken seal", "#/case-items/318%2F2026", "Your DSC certificate ends on 10 Jan 2027", "DSC certificate of Analyst Rao ended on 01 Dec 2026"]) {
      expect(page).toContain(part);
    }
  });

  it("fold many certificates of others into one line, and keep the own one open", () => {
    const until = "2027-01-10T06:00:00Z";
    const page = html(<RemindersView now={now} data={{ ...none, certificates: [
      { name: "Own", until, own: true }, ...["A", "B", "C"].map((name) => ({ name, until, own: false })),
    ] }} />);
    expect(page).toContain("DSC certificates of 3 officers have ended or end within 30 days");
    expect(page.indexOf("Your DSC certificate ends")).toBeLessThan(page.indexOf("<details"));
    expect(page.indexOf("DSC certificate of A ends")).toBeGreaterThan(page.indexOf("<details"));
  });

  it("show nothing when there is nothing to tell", () => {
    expect(html(<RemindersView now={now} data={none} />)).toBe("");
  });
});

describe("the second signatures of a Lab Manager", () => {
  const data = { to_sign: [], mine: [], user_changes: [],
    lists: [{ id: "l1", content: "", started_by: "Super Admin Sen", expires_at: "2026-12-27T06:00:00Z" }],
    releases: [{ alert: 1, case_ref: "318/2026" }, { alert: 2, case_ref: "" }] };

  it("are in the one list of what waits", () => {
    const page = html(<WaitingView data={data} />);
    for (const part of ["Release of a hold", "318/2026", "whole ledger", "#/alerts", "New list of cancelled certificates", "Super Admin Sen", "#/revocation-lists"]) {
      expect(page).toContain(part);
    }
    expect(page).not.toContain("Nothing is waiting");
  });

  it("are not on the page of user changes", () => {
    const page = html(<WaitingView data={userChangesOnly(data)} />);
    expect(page).not.toContain("Release of a hold");
    expect(page).not.toContain("cancelled certificates");
  });

  it("never says that nothing waits when the holds cannot be asked", () => {
    const page = html(<WaitingView data={{ to_sign: [], mine: [], user_changes: [], releases_unknown: true }} />);
    expect(page).toContain("cannot be asked");
    expect(page).not.toContain("Nothing is waiting");
  });
});

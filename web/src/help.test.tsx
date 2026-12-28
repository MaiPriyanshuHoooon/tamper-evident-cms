// F5.11: a Help page for each role, from the top bar and the menu.
import { renderToString } from "react-dom/server";
import { describe, expect, it } from "vitest";
import type { Me, Role } from "./api";
import { AUDITOR_SCREENS } from "./auditor/screens";
import { shotsOf } from "./help";
import PICTURES from "./help/pictures.json";
import { ROLE_NAMES } from "./nav";
import { resolve, type Screen } from "./pages";
import { SCREENS } from "./screens";
import { Layout } from "./ui";

const me = (role: Role): Me => ({ user_id: "u", name: "N", role });
const open = (role: Role, screens: Partial<Record<string, Screen>> = SCREENS) =>
  renderToString(<>{resolve(me(role), "#/help", screens).body}</>).replaceAll("<!-- -->", "");

// A heading that only this role's page has.
const OWN: Record<Role, string> = {
  io: "Register a case",
  lab_manager: "Accept or reject a case",
  team_lead: "Assign an analyst",
  analyst: "Receive an item",
  auditor: "Release a hold",
  super_admin: "Propose a change of a user",
};
const roles = Object.keys(OWN) as Role[];

describe("Help", () => {
  it.each(roles)("shows %s the steps of that role and of no other", (role) => {
    const page = open(role);
    expect(page).toContain(ROLE_NAMES[role]);
    for (const other of roles) expect(page.includes(OWN[other]), other).toBe(other === role);
  });

  it.each(roles)("shows %s a picture for the tasks of the role, and puts it under a step that is there, with an arrow", (role) => {
    const topics = open(role).split('class="topic"').slice(1);
    expect(topics.filter((topic) => topic.includes("<img")).length).toBeGreaterThan(3);
    for (const topic of topics) {
      for (const [i, step] of topic.split("<li>").slice(1).entries()) {
        const named = [...step.matchAll(/Enlarge the picture of step (\d+)/g)].map(([, n]) => Number(n));
        expect(named.every((n) => n === i + 1)).toBe(true);
        expect(step.match(/class="points/g)?.length ?? 0).toBe(named.length);
      }
      expect(topic).not.toMatch(/<img(?! src=)/);
    }
  });

  it("shows no picture that was taken on the page of another role", () => {
    for (const role of roles) for (const { file } of shotsOf(role)) {
      const of = roles.find((r) => file.endsWith(`-${r}`));
      if (of) expect(of, file).toBe(role);
    }
  });

  it("puts no mark on a step that is not there", () => {
    const shown = new Set(roles.flatMap((r) => shotsOf(r).map((s) => `${s.file} ${s.mark[0]}`)));
    for (const [file, { marks }] of Object.entries(PICTURES)) for (const [n] of marks) expect(shown, file).toContain(`${file} ${n}`);
  });

  // D-77: a broken seal with the right number is recorded at receipt, not left unreceived.
  it("tells the analyst to record a broken seal and then to wait", () => {
    const page = open("analyst");
    expect(page).toContain("choose Not intact, write what you see, attach photographs and sign. Then wait for the Lab Manager.");
    expect(page).not.toContain("do not receive the item");
  });

  it("is on the Auditor server for the Auditor", () => {
    expect(open("auditor", AUDITOR_SCREENS)).toContain(OWN.auditor);
  });

  it.each(roles)("is in the menu of %s, and marked when open", (role) => {
    const menu = renderToString(<Layout me={me(role)} active={resolve(me(role), "#/help", SCREENS).active}><p /></Layout>);
    expect(menu).toMatch(/<nav[^]*<a href="#\/help" class="on" aria-current="page">[^]*Help<\/a>[^]*<\/nav>/);
  });
});

// Parts of requirements that no other web test showed (task E.1, docs/08-reviews/traceability.md).
import type { ReactElement, ReactNode } from "react";
import { renderToString } from "react-dom/server";
import { describe, expect, it } from "vitest";
import { AcceptView, emptyAccept } from "./accept";
import type { AnalystDashboard, LabManagerDashboard } from "./api";
import { AnalystDashboardView, LabManagerDashboardView, PriorityQueueView } from "./dashboards";
import { ItemEditor, LockField, type Lock } from "./intake";
import { newItem } from "./intakeData";
import { submitted } from "./testRecord";

const noop = () => {};
const html = (el: ReactElement) => renderToString(el).replaceAll("<!-- -->", "");
const now = new Date("2026-12-09T05:00:00Z");

describe("the legal due date on the queues (FR-CASE-05)", () => {
  it("is on the Lab Manager's dashboard and priority queue", () => {
    const data: LabManagerDashboard = {
      awaiting_acceptance: 1, awaiting_final_review: 0, on_hold: 0, awaiting_return: 0, analysts: [],
      cases: [{ case_ref: "318/2026", title: "Threats", requested: "critical", analysts: [], status: "submitted", on_hold: false, due_date: "2027-02-05" }],
    };
    expect(html(<LabManagerDashboardView data={data} now={now} />)).toContain("05 Feb 2027");
    expect(html(<PriorityQueueView data={data} />)).toContain("05 Feb 2027");
  });

  it("is on the analyst's queue", () => {
    const data: AnalystDashboard = {
      items_with_me: 1, critical: 0, on_hold: 0, returned: 0,
      items: [{ case_ref: "318/2026", mark: "A", description: "Mobile phone", priority: "urgent", due_date: "2027-02-05", status: "received", on_hold: false }],
    };
    expect(html(<AnalystDashboardView data={data} now={now} />)).toContain("05 Feb 2027");
  });
});

// The elements a component returns, so that a button can be pressed without a browser.
function buttons(node: ReactNode): ReactElement<{ "aria-label"?: string; "aria-pressed"?: boolean; type?: string; onClick: (e: unknown) => void }>[] {
  if (Array.isArray(node)) return node.flatMap(buttons);
  if (!node || typeof node !== "object" || !("props" in node)) return [];
  const el = node as ReactElement<{ children?: ReactNode; "aria-label"?: string; onClick: (e: unknown) => void }>;
  return el.type === "button" ? [el] : buttons(el.props.children);
}

describe("the pattern lock (FR-ITEM-05)", () => {
  const draw = (lock: Lock, set: (l: Lock) => void) =>
    buttons(LockField({ held: false, lock, set })).filter((b) => /^Dot /.test(b.props["aria-label"] ?? ""));

  it("is a 3 by 3 grid of nine real buttons, each with its own name, so the keyboard reaches and presses each", () => {
    const dots = draw({ kind: "pattern", value: "15" }, noop);
    expect(dots.map((d) => d.props["aria-label"])).toEqual([1, 2, 3, 4, 5, 6, 7, 8, 9].map((n) => `Dot ${n}`));
    expect(dots.every((d) => d.props.type === "button")).toBe(true);
    expect(dots.filter((d) => d.props["aria-pressed"]).map((d) => d.props["aria-label"])).toEqual(["Dot 1", "Dot 5"]);
  });

  it("adds the pressed dot to the pattern in order, and each dot once", () => {
    let lock: Lock = { kind: "pattern", value: "" };
    // The page marks the form as typed in; a button outside a search box is such a form.
    const press = (n: number) => draw(lock, (l) => { lock = l; })[n - 1]!.props.onClick({ currentTarget: { closest: () => null } });
    for (const n of [7, 5, 3, 5]) press(n);
    expect(lock.value).toBe("753");
  });

  it("does not print the pattern as text", () => {
    const page = html(<LockField held={false} lock={{ kind: "pattern", value: "7415963" }} set={noop} />);
    expect(page).not.toContain("7415963");
    expect(page).toContain("7 dots entered");
  });
});

describe("Part A from the source of uploaded files (FR-CRT-03)", () => {
  it("is asked for on the form of an item of digital files", () => {
    const page = html(
      <ItemEditor item={newItem("digital_files", "B")} lock={{ kind: "pin", value: "" }} partA={[]} set={noop} setLock={noop}
        addPartA={noop} addUpload={noop} onSave={noop} problems={[]} />,
    );
    expect(page).toContain("Part A certificate from the source");
    expect(page).toContain("Attach Part A certificate</button>");
  });
});

describe("the law of the certificate at acceptance (FR-CRT-02, FR-CASE-04)", () => {
  it("shows the Lab Manager the recorded answer, which the signature of the acceptance covers", () => {
    const page = html(<AcceptView data={submitted} form={emptyAccept("Meera")} set={noop} shown={false} onShow={noop} />);
    expect(page).toMatch(/<dt>Pending before 1 July 2024<\/dt><dd>No<\/dd>/);
  });
});

import { renderToString } from "react-dom/server";
import { afterEach, describe, expect, it, vi } from "vitest";
import { ActionButtonView, Count, endTransition, runAction, Skeleton, withTransition, type Phase } from "./motion";
import { SignButton } from "./sign";
import css from "./styles.css?raw";
import { Kpis, Table } from "./ui";

const preference = (reduce: boolean) => vi.stubGlobal("window", { matchMedia: () => ({ matches: reduce }) });
afterEach(() => vi.unstubAllGlobals());

const visible = (html: string) => /<span aria-hidden="true">(\d+)<\/span>/.exec(html)?.[1];

describe("count up", () => {
  it("gives screen readers the true value while the visible number starts from nothing", () => {
    preference(false);
    const html = renderToString(<Count to={42} />);
    expect(visible(html)).toBe("0");
    expect(html).toContain('<span class="sr-only">42</span>');
  });

  it("shows the final number at once when less motion is asked for", () => {
    preference(true);
    expect(visible(renderToString(<Count to={42} />))).toBe("42");
  });

  it("does not count a number of holds", () => {
    preference(false);
    expect(renderToString(<Kpis items={[["On hold", 3, true]]} />)).toContain("<dd>3</dd>");
  });
});

describe("page change", () => {
  const run = (reduce: boolean, rows = 0) => {
    preference(reduce);
    const start = vi.fn((update: () => void) => {
      update();
      return { ready: Promise.resolve() };
    });
    vi.stubGlobal("document", { startViewTransition: start, querySelectorAll: () => ({ length: rows }) });
    const update = vi.fn();
    withTransition(update);
    return { start, update };
  };

  it("uses a view transition only when motion is welcome", () => {
    expect(run(false).start).toHaveBeenCalledOnce();
    const still = run(true);
    expect(still.start).not.toHaveBeenCalled();
    expect(still.update).toHaveBeenCalledOnce();
  });

  it("ends a running cross-fade when a long table arrives", () => {
    preference(false);
    const skipTransition = vi.fn();
    vi.stubGlobal("document", { querySelectorAll: () => [], startViewTransition: () => ({ ready: Promise.resolve(), skipTransition }) });
    withTransition(() => {});
    endTransition();
    endTransition();
    expect(skipTransition).toHaveBeenCalledOnce();
  });

  it("changes a long table at once", () => {
    const long = run(false, 200);
    expect(long.start).not.toHaveBeenCalled();
    expect(long.update).toHaveBeenCalledOnce();
  });

  it("changes at once where the browser has no view transitions", () => {
    preference(false);
    vi.stubGlobal("document", {});
    const update = vi.fn();
    withTransition(update);
    expect(update).toHaveBeenCalledOnce();
  });
});

describe("the tick", () => {
  const tick = 'class="draw"';
  const button = (phase: Phase) => renderToString(<ActionButtonView phase={phase} message="">Save</ActionButtonView>);

  it("is not there before or while the server is asked", () => {
    expect(button("idle")).not.toContain(tick);
    expect(button("busy")).not.toContain(tick);
    expect(button("busy")).toContain("spinner");
    expect(button("done")).toContain(tick);
  });

  it("comes only after a confirmed answer", async () => {
    const seen: Phase[] = [];
    let answer: (ok: boolean) => void = () => {};
    const waiting = runAction(() => new Promise((r) => (answer = (ok) => r({ ok, message: "" }))), (p) => seen.push(p));
    expect(seen).toEqual(["busy"]);
    answer(true);
    await waiting;
    expect(seen).toEqual(["busy", "done"]);

    seen.length = 0;
    await runAction(async () => ({ ok: false, message: "Nothing was saved." }), (p) => seen.push(p));
    expect(seen).toEqual(["busy", "idle"]);
  });

  it("is never drawn on a Sign button before signing", () => {
    expect(renderToString(<SignButton actions={[]} />)).not.toContain(tick);
  });
});

describe("alerts and holds", () => {
  it("appear at once: their rows take no reveal", () => {
    const rows = [{ id: "a", held: true }, { id: "b", held: false }];
    const html = renderToString(<Table label="t" empty="" rows={rows} rowKey={(r) => r.id} alert={(r) => r.held} columns={[{ head: "h", cell: (r) => r.id }]} />);
    expect(html.match(/class="alert-row"/g)).toHaveLength(1);
    expect(css).toContain(":not(.alert-row, .at-once)");
    expect(css).not.toContain(":has(");
  });
});

describe("the custody line", () => {
  it("joins the steps and draws itself, but not on a long page", () => {
    expect(css).toContain("animation: draw-line 200ms");
    expect(css).toContain(".long-page .custody td::after { animation: none !important; }");
  });
});

describe("a long table", () => {
  const rows = Array.from({ length: 200 }, (_, i) => ({ id: `r${i}`, held: i === 180, bad: i === 190 }));
  const draw = (n: number) =>
    renderToString(<Table label="t" empty="" rows={rows.slice(0, n)} rowKey={(r) => r.id} alert={(r) => r.held} problem={(r) => r.bad} columns={[{ head: "h", cell: (r) => r.id }]} />).replace(/<!-- -->/g, "");
  const drawn = (html: string) => html.match(/<td>/g)?.length;

  it("is drawn in parts, and a row on hold or with a problem is never left out", () => {
    const html = draw(200);
    expect(drawn(html)).toBe(52);
    expect(html).toContain("<td>r180</td>");
    expect(html).toContain("<td>r190</td>");
    expect(html).not.toContain("<td>r50</td>");
    expect(html).toContain("Showing 52 of 200, with every row that has a problem.");
    expect(html).toContain("Show all");
  });

  it("of 50 rows or fewer is drawn whole, with no buttons", () => {
    expect(drawn(draw(50))).toBe(50);
    expect(draw(50)).not.toContain("Show more");
  });
});

describe("limits", () => {

  it("moves only transform, opacity and stroke-dashoffset", () => {
    const frames = [...css.matchAll(/@keyframes [\w-]+ \{((?:[^{}]*\{[^{}]*\})*)\s*\}/g)].map((m) => m[1] ?? "");
    expect(frames.length).toBeGreaterThan(0);
    const moved = frames.flatMap((f) => [...f.matchAll(/([a-z-]+)\s*:/g)].map((m) => m[1]));
    expect(moved.filter((p) => !["transform", "opacity", "stroke-dashoffset"].includes(p!))).toEqual([]);
    const transitioned = [...css.matchAll(/transition:([^;}]*)/g)].map((m) => m[1]).join(",");
    expect(transitioned).not.toMatch(/\b(width|height|top|left|all|box-shadow|filter|block-size)\b/);
  });

  it("switches motion off when the officer asks", () => {
    expect(css).toContain("@media (prefers-reduced-motion: reduce)");
  });

  it("keeps the loading words for screen readers", () => {
    expect(renderToString(<Skeleton />)).toContain("Loading");
  });
});

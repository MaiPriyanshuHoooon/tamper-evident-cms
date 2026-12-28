// Blocks of a page do not touch. There is no browser here, so the rules of the stylesheet are read; how the pages
// look is seen in the pictures of tools/demo-walk.js.
import { describe, expect, it } from "vitest";
import css from "./styles.css?raw";

/** The declarations of the rule whose selectors include this one. */
const rule = (selector: string) =>
  [...css.replaceAll(/\/\*[\s\S]*?\*\//g, "").matchAll(/([^{}]+)\{([^{}]*)\}/g)]
    .filter(([, selectors]) => selectors!.split(",").some((s) => s.trim() === selector))
    .map(([, , body]) => body!.trim())
    .join(" ");

describe("space between the blocks of a page", () => {
  it.each([
    // Cards that stand alone in the page: Users, the Auditor's Alerts.
    ["main:not(.sign-in-page) > .card:not(:last-child)", /margin-bottom: 18px/],
    // The choice of the receipt, above its card, and the card's own heading.
    [".no-print > .actions", /margin-bottom: 18px/],
    [".card.handover > h2", /padding-block: 15px 12px/],
    // The line of an attached file, above the button that attaches another.
    [".pick-field > ul:not(:empty)", /margin-bottom: 8px/],
    // What is said under a button.
    [".pad > .action + .sub", /margin-top: 8px/],
    [".action > .btn + .sub", /margin-top: 8px/],
    // The answer to a signature, kept in the card after the page was read again, is not at the card's edge.
    [".card > .action-message", /padding: 0 18px/],
    // The top bar and the menu stay in place while the page moves.
    [".top", /position: sticky; top: 0/],
    [".menu", /position: sticky; top: 58px/],
  ])("%s", (selector, wanted) => {
    expect(rule(selector)).toMatch(wanted);
  });
});

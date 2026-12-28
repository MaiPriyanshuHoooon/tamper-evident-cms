// The words of the pages: a text with blanks, as {n}, and what fills them.
import { Fragment, type ReactNode } from "react";

export type Values = Record<string, string | number>;

const BLANK = /\{(\w+)\}/g;

/** The text with its blanks filled. */
export const t = (text: string, values: Values = {}) => text.replace(BLANK, (blank, name: string) => String(values[name] ?? blank));

/** As `t`, for blanks that are filled with parts of the page. */
export function tx(text: string, values: Record<string, ReactNode>): ReactNode {
  // Split at the blanks: every second piece is the name of one.
  return text.split(BLANK).map((piece, i) => <Fragment key={i}>{i % 2 ? values[piece] : piece}</Fragment>);
}

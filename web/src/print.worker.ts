// Grows the prints beside the page, so that typing on the sign-in page never waits for them.
import { grow, KINDS, pointsOf, SPOTS, squareAt } from "./print";

export interface Print {
  points: Float32Array<ArrayBuffer>;
  /** The SHA-256 of the ridges at each of the SPOTS. */
  codes: string[];
}

const hex = (bytes: ArrayBuffer) => [...new Uint8Array(bytes)].map((b) => b.toString(16).padStart(2, "0")).join("");
const page = self as unknown as { postMessage(message: Print, move: Transferable[]): void };

async function growAll() {
  for (const kind of KINDS) {
    const ridges = grow(kind), points = pointsOf(ridges);
    const codes = await Promise.all(SPOTS.map(async (spot) => hex(await crypto.subtle.digest("SHA-256", squareAt(ridges, spot)))));
    page.postMessage({ points, codes }, [points.buffer]);
  }
}
void growAll();
